// Waymark Remote window. Plain JS, no framework. Talks to Go through the
// Wails bindings (window.go.main.App) and events (window.runtime).
import { T, setLang, lang, applyI18n, errText } from "./i18n.js";
import * as viewer from "./viewer.js";
import { initLive, liveState, liveEvent, liveShown, liveActive } from "./live.js";
import { initTimer, redrawTimer, initPreview, updatePreview, initScreen, showScreen, initCheck, runCheck, redrawCheck, OPENABLE, LITE_OPENABLE, initMedia, updateMedia, fmtTime, initLaser, updateLaser, initMessages, messageEvent, clearMessages, initProg, loadProg, progEvent, clearProg, updateProg, readyText, checkTag } from "./stage.js";

const go = () => window.go.main.App;
const on = (name, fn) => window.runtime.EventsOn(name, fn);
const $ = (id) => document.getElementById(id);
const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

let info = null;

// ---------- start ----------
async function boot() {
  info = await go().GetInfo();
  setLang(info.config.lang || "el");
  setTheme(info.config.theme || "dark");
  applyI18n();
  wireCommon();
  if (!info.config.updateAsked) {
    // First start: the update check goes to GitHub, so it waits for a yes.
    const yes = await ask(T("updateAsk"), undefined, T("yes"), T("no"));
    try { await go().AnswerUpdateQuestion(yes === true); } catch {}
    info = await go().GetInfo();
  }
  const mode = info.running || info.config.mode;
  if (info.running) {
    showMode(info.running);
  } else if (mode === "agent" || (mode === "controller" && info.config.role)) {
    try {
      await go().Start(mode, info.config.role || "", info.config.name);
      showMode(mode);
    } catch (e) {
      showSetup(String(e));
    }
  } else {
    showSetup();
  }
}

function setTheme(t) {
  document.documentElement.dataset.theme = t === "light" ? "light" : "dark";
}

function showSetup(err) {
  $("setup").hidden = false;
  $("setupName").value = info.config.name || "";
  const sync = () => { $("roleBox").hidden = document.querySelector("input[name=mode]:checked").value !== "controller"; };
  document.querySelectorAll("input[name=mode]").forEach((r) => r.addEventListener("change", sync));
  sync();
  if (err) { $("setupErr").textContent = err; $("setupErr").hidden = false; }
  $("btnStart").onclick = async () => {
    const mode = document.querySelector("input[name=mode]:checked").value;
    const role = mode === "controller" ? document.querySelector("input[name=role]:checked").value : "";
    try {
      await go().Start(mode, role, $("setupName").value);
      info = await go().GetInfo();
      $("setup").hidden = true;
      showMode(mode);
    } catch (e) {
      $("setupErr").textContent = String(e);
      $("setupErr").hidden = false;
    }
  };
}

function showMode(mode) {
  $("setup").hidden = true;
  if (mode === "agent") initAgent();
  else initController();
}

// ---------- common: settings, updates, log ----------
function wireCommon() {
  $("btnSettings").onclick = openSettings;
  $("btnSaveSettings").onclick = async () => {
    const c = { ...info.config, lang: $("sLang").value, theme: $("sTheme").value, name: $("sName").value, updateCheck: $("sUpdate").checked,
      relayUrl: $("sRelayUrl").value.trim(), relayKey: $("sRelayKey").value.trim() };
    try { await go().SaveSettings(c); } catch (e) { $("checkMsg").textContent = String(e?.message || e); return; }
    info = await go().GetInfo();
    setLang(c.lang); setTheme(c.theme); applyI18n(); refreshLabels();
    $("settingsDlg").close();
  };
  $("btnResetMode").onclick = async () => {
    await go().ResetMode();
    $("checkMsg").textContent = T("resetDone");
  };
  $("btnCheckNow").onclick = async () => {
    $("checkMsg").textContent = "…";
    try {
      const u = await go().CheckUpdateNow();
      if (u) { showUpdate(u); $("checkMsg").textContent = ""; }
      else $("checkMsg").textContent = T("upToDate");
    } catch { $("checkMsg").textContent = T("noInternet"); }
  };
  on("update", showUpdate);
  on("log", (line) => {
    for (const id of ["aLog", "cLog"]) {
      const el = $(id);
      el.textContent += line + "\n";
      el.scrollTop = el.scrollHeight;
    }
  });
}

function openSettings() {
  $("sLang").value = lang();
  $("sTheme").value = document.documentElement.dataset.theme;
  $("sName").value = info.config.name || "";
  $("sUpdate").checked = !!info.config.updateCheck;
  $("sRelayUrl").value = info.config.relayUrl || "";
  $("sRelayKey").value = info.config.relayKey || "";
  // Only a Controller offers a relay; an Agent learns it from its Controller.
  $("sRelayBox").hidden = info.running === "agent" || info.config.mode === "agent";
  $("sVersion").textContent = info.version;
  $("checkMsg").textContent = "";
  $("settingsDlg").showModal();
}

// ---------- diagnostics (Proposal 16, point 2) ----------
const DIAG_LV = { fail: "bad", warn: "warn", ok: "ok", info: "info" };
const DIAG_ICON = { bad: "✕", warn: "⚠", info: "ℹ", ok: "✓" };
let diagText = "", diagLast = null;
function escD(s) { return String(s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c])); }
function drawDiag() {
  const r = diagLast;
  if (!r) return;
  const bad = r.lines.filter((l) => l.status === "fail").length;
  const warn = r.lines.filter((l) => l.status === "warn").length;
  $("diagSum").textContent = bad || warn ? T("diagSum", bad, warn) : T("diagClean");
  $("diagList").innerHTML = r.lines.map((l) => {
    const lv = DIAG_LV[l.status] || "info";
    return `<li class="lv-${lv}"><span class="lv"><span aria-hidden="true">${DIAG_ICON[lv]}</span> ${escD(T("lv_" + lv))}</span>
      <span class="what"><strong>${escD(T("diag_" + l.id))}</strong> · ${escD(l.detail)}</span></li>`;
  }).join("");
}
async function runDiag(selfTest) {
  $("diagMsg").textContent = selfTest === true ? T("diagRemoteNote") : "";
  $("diagSum").textContent = T("diagRunning");
  $("diagList").innerHTML = "";
  $("btnDiagCopy").disabled = true;
  try {
    const r = selfTest === true ? await go().RunRemoteSelfTest() : await go().RunDiagnostics();
    diagLast = r.report; diagText = r.text;
    drawDiag();
    $("btnDiagCopy").disabled = false;
  } catch (e) { $("diagSum").textContent = String(e?.message || e); }
}
$("btnDiag").onclick = () => { $("diagDlg").showModal(); runDiag(false); };
$("btnDiagAgain").onclick = () => runDiag(false);
$("btnDiagRemote").onclick = () => runDiag(true);
$("btnDiagClose").onclick = () => $("diagDlg").close();
$("btnDiagCopy").onclick = async () => {
  if (diagText && (await window.runtime.ClipboardSetText(diagText))) $("diagMsg").textContent = T("diagCopied");
};

let pendingUpdate = null;
function showUpdate(u) {
  // Never interrupt a running show on the Agent.
  if (!viewer.isShowing()) {
    pendingUpdate = u;
    $("updateText").textContent = T("updateAvail", u.version);
    $("updateBanner").hidden = false;
  }
}
$("btnUpdate").onclick = () => pendingUpdate && go().OpenURL(pendingUpdate.url);
$("lnkPrivacy").onclick = (e) => {
  e.preventDefault();
  go().OpenURL("https://waymarked.site/privacy/" + (lang() === "el" ? "?lang=el" : ""));
};
$("btnUpdateLater").onclick = () => { $("updateBanner").hidden = true; };

let refreshLabels = () => {};

// ---------- Agent ----------
let aState = null;

function initAgent() {
  $("agentView").hidden = false;
  $("btnDisconnectAll").hidden = false;
  refreshLabels = () => { $("modeLabel").textContent = T("modeAgent") + " · " + (info.config.name || ""); renderAgentState(); };
  refreshLabels();
  const code = $("codeInput");
  code.addEventListener("input", () => {
    const raw = code.value.toUpperCase().replace(/[^0-9A-Z]/g, "").slice(0, 16);
    code.value = raw.match(/.{1,4}/g)?.join("-") ?? "";
  });
  code.addEventListener("keydown", (e) => { if (e.key === "Enter") connect(); });
  $("btnPairMore").onclick = () => { pairOpen = true; $("pairCard").hidden = false; $("pairMore").hidden = true; $("codeInput").focus(); };
  $("btnConnect").onclick = connect;
  $("btnDisconnectAll").onclick = () => go().AgentDisconnectAll();
  $("btnOpenFolder").onclick = () => go().AgentOpenFolder();
  $("btnChangeFolder").onclick = async () => {
    const d = await go().AgentChooseFolder();
    if (d) agentMsg(T("folderNext"), "info");
  };
  $("btnSamples").onclick = async () => {
    try {
      const n = await go().AgentAddSamples();
      agentMsg(n ? T("samplesDone", n) : T("samplesThere"), "info");
    } catch (e) { agentMsg(String(e?.message || e), "err"); }
  };
  $("btnInvite").onclick = showInvite;
  $("btnInviteClose").onclick = closeInvite;
  // For a laptop browser without a camera: send the link another way.
  $("btnCopyLink").onclick = async () => {
    if (await window.runtime.ClipboardSetText($("phoneQR").alt)) phoneMsg(T("phoneCopied"), "ok");
  };
  $("btnAcceptPhone").onclick = acceptPhone;
  $("btnResume").onclick = resumePhone;
  $("resumeInput").addEventListener("keydown", (e) => { if (e.key === "Enter") resumePhone(); });
  $("returnInput").addEventListener("keydown", (e) => { if (e.key === "Enter") acceptPhone(); });
  on("agent:prompt", showPrompt);
  on("agent:prompt-done", () => $("promptDlg").open && $("promptDlg").close());
  on("agent:state", (s) => { aState = s; renderAgentState(); });
  go().AgentScreenAllowed().then((on) => ($("allowScreen").checked = on));
  $("allowScreen").onchange = () => go().AgentAllowScreen($("allowScreen").checked);
  $("btnWatchStop").onclick = () => { $("allowScreen").checked = false; go().AgentAllowScreen(false); };
  // Full control (0.3): off until the presenter turns it on.
  go().AgentRemoteAllowed().then((on) => ($("allowRemote").checked = on));
  $("allowRemote").onchange = () => go().AgentAllowRemote($("allowRemote").checked);
  // Shared clipboard (idea 22): off until the presenter turns it on too.
  go().AgentClipAllowed().then((on) => ($("allowClip").checked = on));
  $("allowClip").onchange = () => go().AgentAllowClip($("allowClip").checked);
  $("btnRemoteStop").onclick = () => go().AgentEndRemote();
  on("agent:remote-ask", (p) => {
    $("remoteAskWho").textContent = T("remoteAskWho", p.name, T("role_" + p.role));
    $("remoteAskHint").textContent = T("remoteAskHint", p.secs);
    if (!$("remoteDlg").open) $("remoteDlg").showModal();
  });
  on("agent:remote-ask-done", () => $("remoteDlg").open && $("remoteDlg").close());
  const remoteAnswer = (m) => { $("remoteDlg").close(); go().AgentRemoteAnswer(m); };
  $("btnRemoteAllow").onclick = () => remoteAnswer("full");
  $("btnRemoteView").onclick = () => remoteAnswer("view");
  $("btnRemoteNo").onclick = () => remoteAnswer("");
  $("remoteDlg").addEventListener("cancel", () => go().AgentRemoteAnswer(""));
  on("agent:event", (e) => { if (e.kind === "file.new") loadAgentFiles(); });
  $("btnAccept").onclick = () => { go().AgentAnswer(true, $("promptRole").value); $("promptDlg").close(); };
  $("btnReject").onclick = () => { go().AgentAnswer(false, ""); $("promptDlg").close(); };
  $("promptDlg").addEventListener("cancel", () => go().AgentAnswer(false, ""));
  viewer.init({
    report: (n, total) => go().ViewerReport(n, total),
    localEnd: () => go().ViewerLocalEnd(),
    media: (pos, dur, playing, vol, muted) => go().ViewerMedia(pos, dur, playing, vol, muted),
  });
  on("viewer:open", (m) => viewer.open(m.src || "/viewer/file?t=" + m.t, { kind: m.kind === "slides" ? "pdf" : m.kind, slides: m.slides, slide: m.slide }));
  on("viewer:cmd", (m) => viewer.command(m.cmd, m.slide));
  on("viewer:media", (a) => viewer.media(a));
  on("viewer:pointer", (a) => viewer.pointer(a.x, a.y, a.on));
  on("viewer:thumb", async (m) => go().ViewerThumb(m.id, await viewer.thumb(m.slide, m.width)));
  go().AgentState().then((s) => { aState = s; renderAgentState(); });
  loadAgentFiles();
  setInterval(loadAgentFiles, 5000);
}

function agentMsg(text, kind = "err") {
  const m = $("connectMsg");
  m.className = "msg " + kind;
  m.textContent = text;
  m.hidden = !text;
}

async function connect() {
  const code = $("codeInput").value.trim();
  if (!code) return;
  $("btnConnect").disabled = true;
  agentMsg(T("connecting"), "info");
  try {
    await go().AgentConnect(code);
    agentMsg(T("connectedOk"), "ok");
    $("codeInput").value = "";
  } catch (e) {
    agentMsg(friendlyPairError(String(e)));
  } finally {
    $("btnConnect").disabled = false;
  }
}

let inviteTimer = null;

function phoneMsg(text, kind = "err") {
  const m = $("phoneMsg");
  m.className = "msg " + kind;
  m.textContent = text;
  m.hidden = !text;
}

async function showInvite() {
  phoneMsg("");
  try {
    const inv = await go().AgentInvite();
    $("phoneQR").src = inv.qr;
    $("phoneQR").alt = inv.url;
    $("phoneBox").hidden = false;
    $("phoneStart").hidden = true;
    $("returnInput").value = "";
    $("returnInput").focus();
    clearInterval(inviteTimer);
    const tick = () => {
      const left = Math.round((inv.expires - Date.now()) / 60000);
      if (left <= 0) { closeInvite(); phoneMsg(T("phoneExpired"), "info"); return; }
      $("phoneExpires").textContent = T("phoneValid", left);
    };
    tick();
    inviteTimer = setInterval(tick, 15000);
  } catch (e) {
    phoneMsg(String(e));
  }
}

function closeInvite() {
  clearInterval(inviteTimer);
  go().AgentCloseInvite();
  $("phoneBox").hidden = true;
  $("phoneStart").hidden = false;
}

function pathLabel(k) {
  return T("pathNote", T("path_" + (["wired", "wifi", "cell", "relay", "bluetooth"].includes(k) ? k : "other")));
}

async function resumePhone() {
  const code = $("resumeInput").value.trim();
  if (!code) return;
  try {
    await go().AgentAcceptPhone(code);
    $("resumeInput").value = "";
    phoneMsg(T("w_back"), "info");
  } catch (e) {
    phoneMsg(friendlyPhoneError(String(e)));
  }
}

async function acceptPhone() {
  const code = $("returnInput").value.trim();
  if (!code) return;
  $("btnAcceptPhone").disabled = true;
  phoneMsg(T("phoneWaiting"), "info");
  try {
    await go().AgentAcceptPhone(code);
    clearInterval(inviteTimer);
    $("phoneBox").hidden = true;
    $("phoneStart").hidden = false;
    phoneMsg(T("connectedOk"), "ok");
  } catch (e) {
    phoneMsg(friendlyPhoneError(String(e)));
  } finally {
    $("btnAcceptPhone").disabled = false;
  }
}

function friendlyPhoneError(e) {
  if (/return code|check|invalid character|expected/.test(e)) return T("errReturnCode");
  if (/nothing arrived/.test(e)) return T("errPhoneReach");
  if (/does not hold|certificate/.test(e)) return T("errPhoneQR");
  if (/expired|was used/.test(e)) return T("phoneExpired");
  if (/did not accept/.test(e)) return T("errRejected");
  if (/page protocol/.test(e)) return T("errVersion");
  return e;
}

function friendlyPairError(e) {
  if (/expected 12 or 16|invalid character/.test(e)) return T("errCodeFormat");
  if (/cannot reach/.test(e)) return T("errReach");
  if (/wrong code|key confirmation|no answer/.test(e)) return T("errWrongCode");
  if (/did not accept/.test(e)) return T("errRejected");
  if (/same version/.test(e)) return T("errVersion");
  return e;
}

function showPrompt(p) {
  $("promptWho").textContent = T("promptWho", p.name, T("role_" + p.role));
  $("promptSas").textContent = p.sas;
  const sel = $("promptRole");
  const order = ["secretariat", "operator", "supervisor"];
  sel.innerHTML = order.slice(0, order.indexOf(p.role) + 1).map((r) => `<option value="${r}">${esc(T("role_" + r))}</option>`).join("");
  sel.value = p.role;
  if (!$("promptDlg").open) $("promptDlg").showModal();
}

let pairOpen = false;
// The folder last checked for a cloud sync (OneDrive, iCloud Drive…).
let cloudFor = null;

function renderAgentState() {
  const s = aState;
  if (!s) return;
  const peers = s.peers || [];
  $("topStatus").innerHTML = peers.length
    ? `<span class="status ok">${esc(T("statusConnected", peers.length))}</span>`
    : `<span class="status off">${esc(T("statusWaiting"))}</span>`;
  const waiting = s.waiting || [];
  const hasKey = (p) => s.holder && s.holder.id === p.id ? ` · <span class="status ok">${esc(T("hasControl"))}</span>` : "";
  $("peerList").innerHTML = peers.length || waiting.length
    ? peers.map((p) => `<div class="row" style="justify-content:space-between">
        <span><b>${esc(p.name)}</b> · ${esc(T("role_" + p.role))}${p.path ? ` · ${esc(pathLabel(p.path))}` : ""}${hasKey(p)}</span>
        <button class="btn small" data-drop="${esc(p.id)}">${esc(T("disconnect"))}</button></div>`).join("") +
      waiting.map((p) => `<div class="row" style="justify-content:space-between">
        <span><b>${esc(p.name)}</b> · <span class="status wait">${esc(T("w_back"))}</span>${hasKey(p)}</span>
        <button class="btn small" data-drop="${esc(p.id)}">${esc(T("disconnect"))}</button></div>`).join("")
    : `<span class="muted">${esc(T("nobody"))}</span>`;
  $("peerList").querySelectorAll("[data-drop]").forEach((b) => (b.onclick = () => go().AgentDisconnect(b.dataset.drop)));
  // A phone that cannot get back through this laptop's firewall shows a
  // code: it goes in this box.
  $("resumeBox").hidden = !waiting.some((p) => p.browser);
  // Once someone is connected, typing a code is rare: the card folds into
  // one button (Proposal 15, Δ3).
  if (!pairOpen) { $("pairCard").hidden = peers.length > 0; $("pairMore").hidden = peers.length === 0; }
  $("folderPath").textContent = s.folder;
  if (s.folder !== cloudFor) {
    cloudFor = s.folder;
    go().AgentFolderCloud().then((svc) => {
      $("folderCloud").textContent = svc ? "⚠ " + T("folderCloud", svc, svc) : "";
      $("folderCloud").hidden = !svc;
    });
  }
  $("aFile").textContent = s.file || T("noFile");
  $("aApp").textContent = appName(s);
  $("aSlide").textContent = s.file && s.kind === "video" && s.media
    ? (s.media.dur ? `${fmtTime(s.media.pos)} / ${fmtTime(s.media.dur)}` : s.media.playing ? "▶" : "⏸")
    : slideText(s);
  $("aStatus").innerHTML = statusBadge(s.status);
  // Whoever looks at this screen is named here, with a way to stop it (0.2).
  const rm = s.remote;
  $("remoteBanner").hidden = !rm;
  if (rm) {
    $("remoteTitle").textContent = T(rm.mode === "view" ? "remoteViewTitle" : "remoteTitle");
    $("remoteWho").textContent = rm.by.name;
  }
  const watching = s.watching || [];
  $("watchBanner").hidden = !watching.length;
  $("watchWho").textContent = watching.map((p) => p.name).join(", ");
}

// appName names what shows the open file: the application, or the kind
// and the built-in viewer for pictures and videos. appText is it for HTML.
function appName(s) {
  if (!s.app) return "";
  if ((s.kind === "images" || s.kind === "video") && s.app === "viewer") return `${T("kind_" + s.kind)} · ${T("app_viewer_media")}`;
  if (s.kind === "video") return `${T("kind_video")} · ${T("app_" + s.app)}`;
  return T("app_" + s.app);
}
function appText(s) { return s.app ? " · " + esc(appName(s)) : ""; }

function slideText(s) {
  if (!s || !s.file) return "–";
  if (!s.slide) return s.slides ? `? / ${s.slides}` : "?";
  return `${s.slide} / ${s.slides || "?"}`;
}

function statusBadge(st) {
  const cls = { idle: "off", open: "wait", showing: "ok", black: "wait" }[st] || "off";
  return `<span class="status ${cls}">${esc(T("st_" + (st || "idle")))}</span>`;
}

async function loadAgentFiles() {
  try {
    const l = await go().AgentFiles();
    $("aFiles").innerHTML = (l || []).map((e) => fileRow(e, false)).join("") || `<tr><td class="muted">${esc(T("emptyFolder"))}</td></tr>`;
  } catch {}
}

const ICON_DIR = `<svg class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg>`;
const ICON_FILE = `<svg class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M14 3H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9z"/><path d="M14 3v6h6"/></svg>`;

function fmtSize(n) {
  if (n == null) return "";
  if (n < 1024) return n + " B";
  if (n < 1048576) return (n / 1024).toFixed(0) + " KB";
  if (n < 1073741824) return (n / 1048576).toFixed(1) + " MB";
  return (n / 1073741824).toFixed(2) + " GB";
}

function fileRow(e, actions) {
  const depth = e.path.split("/").length - 1;
  const name = e.path.split("/").pop();
  // Agent Lite (a browser) shows PDFs, pictures and mp4/webm; it cannot check them.
  const lite = agentById(selected)?.state?.os === "browser";
  const openable = lite ? LITE_OPENABLE.test(name) : OPENABLE.test(name);
  const acts = !actions ? "" : `<td class="act">
      ${!e.dir && openable ? `<button class="btn ghost small" data-act="open" title="${esc(T("openPres"))}">${esc(T("openPres"))}</button>` : ""}
      ${e.dir ? `<button class="btn ghost small" data-act="open" title="${esc(T("openShow"))}">${esc(T("openShow"))}</button>` : ""}
      ${!lite && (e.dir || openable) ? `<button class="btn ghost small" data-act="check" title="${esc(T("checkTitle"))}">${esc(T("checkBtn"))}</button>` : ""}
      <button class="btn ghost small" data-act="get" title="${esc(T("download"))}">↓</button>
      <button class="btn ghost small" data-act="ren" title="${esc(T("rename"))}">✎</button>
      <button class="btn ghost small" data-act="del" title="${esc(T("delete"))}">🗑</button></td>`;
  return `<tr data-path="${esc(e.path)}" data-dir="${e.dir ? 1 : 0}"${e.newer ? ' class="older"' : ""}>
    <td><span class="fname" style="padding-left:${depth * 18}px">${e.dir ? ICON_DIR : ICON_FILE}<span>${esc(name)}</span>${checkTag(e)}${e.open ? `<span class="open-tag">${esc(T("inUse"))}</span>` : ""}${e.latest ? `<span class="ver new">${esc(T("verNew"))}</span>` : ""}${e.newer ? `<span class="ver old">${esc(T("verOld"))}</span>` : ""}</span></td>
    <td class="small muted num">${e.dir ? "" : fmtSize(e.size)}</td>
    <td class="small muted num">${new Date(e.mtime * 1000).toLocaleString(lang() === "el" ? "el-GR" : "en-GB", { hour12: false, dateStyle: "short", timeStyle: "short" })}</td>
    ${acts}</tr>`;
}

// ---------- Controller ----------
let agents = [];
let selected = null;
let files = [];

function initController() {
  $("ctrlView").hidden = false;
  refreshLabels = () => {
    $("modeLabel").textContent = T("role_" + info.config.role) + " · " + (info.config.name || "");
    renderAgents();
    redrawTimer();
    redrawCheck();
  };
  initTimer();
  initPreview(async (n) => {
    if (!selected) return { code: "LINK" };
    const r = await go().CtrlCall(selected, "slide.preview", { slide: n });
    return r && r.code ? { code: r.code } : r.data;
  });
  refreshLabels();
  go().CtrlCodes().then(renderCodes);
  renderLite();
  on("ctrl:codes", (c) => { renderCodes(c); renderLite(); $("sasBox").hidden = true; });
  on("ctrl:sas", (m) => {
    $("sasNum").textContent = m.sas;
    $("sasBox").hidden = false;
    setTimeout(() => ($("sasBox").hidden = true), 120000);
  });
  on("ctrl:agents", (l) => {
    agents = l || [];
    if (agents.some((a) => a.online)) $("sasBox").hidden = true;
    renderAgents();
  });
  on("ctrl:event", ({ agent, event }) => {
    if (event.kind === "file.new" && agent === selected) loadFiles();
    if (event.kind === "control.taken") cmdMsg(T("takenBySupervisor", event.by?.name || ""));
    if (agent === selected) { liveEvent(event); messageEvent(event); progEvent(event); }
    if (event.kind === "file.checked" && agent === selected && !$("paneFiles").hidden) loadFiles();
  });
  on("ctrl:progress", renderProgress);
  on("ctrl:refresh", (id) => id === selected && loadFiles());
  on("ctrl:drop", (paths) => selected && go().CtrlUploadPaths(selected, paths, curDir));
  $("btnNewCode").onclick = () => go().CtrlNewCode();
  $("btnNewLite").onclick = () => go().CtrlNewLiteCode();
  $("btnTake").onclick = async () => { const r = await go().CtrlCall(selected, "control.take", null); handle(r); };
  $("btnRelease").onclick = async () => { const r = await go().CtrlCall(selected, "control.release", null); handle(r); };
  $("tabPres").onclick = () => tab("pres");
  $("tabFiles").onclick = () => { tab("files"); loadFiles(); };
  $("tabScreen").onclick = () => tab("screen");
  $("tabProg").onclick = () => { tab("prog"); loadProg(); };
  initProg(async (c, args) => {
    if (!selected) return { code: "LINK" };
    const r = await go().CtrlCall(selected, c, args);
    return r && r.code ? { code: r.code, err: r.err } : { data: r.data };
  }, (r) => errText(r.code, r.err));
  // Full control (0.3): the live picture with mouse and keyboard.
  const liveCall = async (c, args) => {
    if (!selected) return { code: "LINK" };
    const r = await go().CtrlCall(selected, c, args ?? null);
    return r && r.code ? { code: r.code, err: r.err } : { data: r.data };
  };
  initLive({
    call: liveCall,
    errText: (r) => errText(r.code, r.err),
    mayAsk: () => { const a = agentById(selected); return !!a && a.online && a.role !== "secretariat"; },
    holder: () => !!agentById(selected)?.holder,
    take: () => liveCall("control.take", null),
  });
  initScreen(async (a) => {
    if (!selected) return { code: "LINK" };
    const r = await go().CtrlCall(selected, "screen.shot", a);
    return r && r.code ? { code: r.code, err: r.err } : r.data;
  }, (r) => errText(r.code, r.err));
  const cmd = (c, args) => async () => handle(await go().CtrlCall(selected, c, args ?? null));
  initCheck(async (c, args) => {
    if (!selected) return { code: "LINK" };
    const r = await go().CtrlCall(selected, c, args);
    return r && r.code ? { code: r.code, err: r.err } : { data: r.data };
  }, () => agentById(selected)?.role !== "secretariat", (path) => openPres(path), (r) => errText(r.code, r.err));
  $("bCheck").onclick = () => { const s = agentById(selected)?.state; if (s?.file) runCheck(s.file); };
  $("bOpenNewer").onclick = async () => {
    const s = agentById(selected)?.state;
    if (s?.fileNewer) handle(await go().CtrlCall(selected, "pres.open", { path: s.fileNewer }));
  };
  initMedia((a) => cmd("pres.media", a)());
  initMessages(async (text) => {
    if (!selected) return { code: "LINK" };
    const r = await go().CtrlCall(selected, "msg.send", { text });
    return r && r.code ? { code: r.code, err: r.err } : {};
  });
  initLaser(async (p) => {
    if (!selected) return { code: "LINK" };
    const r = await go().CtrlCall(selected, "pres.pointer", p);
    return r && r.code ? { code: r.code, err: r.err } : {};
  });
  $("bPrev").onclick = cmd("pres.prev");
  $("bNext").onclick = cmd("pres.next");
  $("bStart").onclick = cmd("pres.start");
  $("bEnd").onclick = cmd("pres.end");
  $("bClose").onclick = cmd("pres.close");
  $("bBlack").onclick = async () => {
    const st = agentById(selected)?.state?.status;
    handle(await go().CtrlCall(selected, "pres.black", { on: st !== "black" }));
  };
  $("bGoto").onclick = async () => {
    const n = parseInt($("gotoNum").value, 10);
    if (n > 0) handle(await go().CtrlCall(selected, "pres.goto", { slide: n }));
  };
  $("gotoNum").addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); $("bGoto").click(); } });
  // Clicker keys: arrows, PageUp/PageDown, B, Esc, F5.
  document.addEventListener("keydown", (e) => {
    if (!selected || liveActive() && !$("paneScreen").hidden || $("paneFiles").hidden === false || e.target.matches("input,select,textarea") || document.querySelector("dialog[open]")) return;
    const map = { ArrowRight: "pres.next", PageDown: "pres.next", " ": "pres.next", ArrowLeft: "pres.prev", PageUp: "pres.prev", Escape: "pres.end", F5: "pres.start" };
    if (e.key === " " && agentById(selected)?.state?.kind === "video") { e.preventDefault(); cmd("pres.media", { act: "toggle" })(); }
    else if (map[e.key]) { e.preventDefault(); cmd(map[e.key])(); }
    else if (e.key === "b" || e.key === "B" || e.key === ".") { e.preventDefault(); $("bBlack").click(); }
  });
  $("fUpload").onclick = () => go().CtrlUploadPick(selected, curDir);
  $("fUploadDir").onclick = () => go().CtrlUploadFolderPick(selected, curDir);
  $("fRefresh").onclick = loadFiles;
  $("fOpFolder").onclick = () => { const a = agentById(selected); a && go().CtrlOpenOperatorFolder(a.name); };
  $("fMkdir").onclick = async () => {
    const n = await ask(T("mkdirName"), "");
    if (n) { fileResult(await go().CtrlCall(selected, "file.mkdir", { path: join(curDir, n) })); loadFiles(); }
  };
  const dz = $("dropZone");
  dz.addEventListener("dragover", (e) => { e.preventDefault(); dz.classList.add("over"); });
  dz.addEventListener("dragleave", () => dz.classList.remove("over"));
  dz.addEventListener("drop", (e) => { e.preventDefault(); dz.classList.remove("over"); });
  $("cFiles").addEventListener("click", onFileAction);
  $("cFiles").addEventListener("dblclick", (e) => {
    const tr = e.target.closest("tr[data-path]");
    if (!tr) return;
    if (tr.dataset.dir === "1") { curDir = tr.dataset.path; renderFiles(); }
    else openPres(tr.dataset.path);
  });
}

// ask shows a question; with a value it also shows a text field. yes and no
// replace the button labels (OK, Cancel) when given.
function ask(text, value, yes, no) {
  return new Promise((resolve) => {
    const d = $("askDlg"), inp = $("askInput");
    $("askText").textContent = text;
    $("askYes").textContent = yes || T("ok");
    $("askNo").textContent = no || T("cancel");
    inp.hidden = value === undefined;
    inp.value = value ?? "";
    const done = (v) => { d.close(); resolve(v); };
    $("askYes").onclick = () => done(value === undefined ? true : inp.value.trim());
    $("askNo").onclick = () => done(null);
    d.oncancel = () => resolve(null);
    inp.onkeydown = (e) => { if (e.key === "Enter") $("askYes").click(); };
    d.showModal();
    if (!inp.hidden) inp.select();
  });
}

let curDir = "";
const join = (a, b) => (a ? a + "/" + b : b);
const agentById = (id) => agents.find((a) => a.id === id);

function renderCodes(codes) {
  if (!codes || !codes.length) { $("bigCode").textContent = T("noNetwork"); return; }
  // Prefer a private LAN address for the main code.
  const pick = codes.find((c) => /^(192\.168|10\.|172\.(1[6-9]|2\d|3[01]))/.test(c.ip)) || codes[0];
  $("bigCode").textContent = pick.short;
  $("codeIface").textContent = `${pick.iface} · ${pick.ip}`;
  $("codesAlt").innerHTML = codes.map((c) => `<div><b>${esc(c.iface)}</b> ${esc(c.ip)}<br><span class="num">${esc(c.short)}</span> · <span class="num muted">${esc(c.long)}</span></div>`).join("");
}

// Agent Lite: the code a browser-only laptop types at waymarked.site/remote/lite/.
async function renderLite() {
  const code = await go().CtrlLiteCode();
  $("liteCode").textContent = code || "";
  $("liteNone").hidden = !!code;
  $("btnNewLite").hidden = !code;
}

function renderAgents() {
  $("noAgents").hidden = agents.length > 0;
  $("agentList").innerHTML = agents.map((a) => {
    const s = a.state;
    const st = !a.online ? `<span class="status wait">${esc(T("w_back"))}</span>` : statusBadge(s?.status);
    return `<button class="agent ${a.id === selected ? "sel" : ""}" data-id="${esc(a.id)}">
      <span class="name">${esc(a.name)}</span>
      <span class="small muted">${esc(T("role_" + a.role))}${a.online ? ` · ${a.latencyMs < 1 ? "<1" : a.latencyMs} ms${a.path ? ` · ${esc(pathLabel(a.path))}` : ""}` : ""}</span>
      <span class="small">${st} ${s && s.file ? `· ${esc(s.file.split("/").pop())} · <span class="num">${slideText(s)}</span>` : ""}</span>
      ${s && s.ready ? `<span class="small">${esc(T("tabProg"))}: ${esc(readyText(s.ready))}</span>` : ""}
    </button>`;
  }).join("");
  $("agentList").querySelectorAll(".agent").forEach((b) => (b.onclick = () => select(b.dataset.id)));
  if (!selected && agents.length === 1) select(agents[0].id);
  renderPanel();
}

function select(id) {
  if (selected !== id) { curDir = ""; files = []; $("checkBox").hidden = true; clearMessages(); clearProg(); }
  selected = id;
  $("agentPanel").hidden = false;
  renderAgents();
  if (!$("paneFiles").hidden) loadFiles();
}

function renderPanel() {
  const a = agentById(selected);
  if (!a) { $("agentPanel").hidden = true; selected = null; liveState("", null); return; }
  const s = a.state || {};
  $("pName").textContent = a.name;
  $("pInfo").innerHTML = `${esc(T("role_" + a.role))} · ${a.online ? `<span class="status ok">${esc(T("online"))}</span>` : `<span class="status err">${esc(T("offline"))}</span>`}` +
    (s.holder ? ` · ${esc(T("controlBy", s.holder.name))}` : "");
  const canPres = a.role !== "secretariat";
  $("btnTake").hidden = !canPres || a.holder;
  $("btnRelease").hidden = !canPres || !a.holder;
  $("tabPres").hidden = !canPres;
  $("tabScreen").hidden = !canPres;
  if (!canPres && (!$("panePres").hidden || !$("paneScreen").hidden)) tab("files");
  $("cFile").textContent = s.file ? s.file : T("noFile");
  $("cStatus").innerHTML = statusBadge(s.status) + appText(s);
  $("cSlide").textContent = updateMedia(s, a.online && a.holder) || slideText(s);
  $("bCheck").hidden = !s.file || !a.online;
  $("cNewer").hidden = !s.fileNewer;
  $("cNewerName").textContent = s.fileNewer ? s.fileNewer.split("/").pop() : "";
  $("bOpenNewer").disabled = !a.online || !a.holder;
  document.querySelectorAll("#panePres .pad button").forEach((b) => (b.disabled = !a.online || !a.holder));
  $("bBlack").textContent = s.status === "black" ? T("unblack") : T("black");
  updatePreview({ ...s, file: s.file ? a.id + "/" + s.file : "" }, canPres && a.online);
  liveState(a.id, a.online ? s : null);
  updateLaser(s, a.online && a.holder);
  updateProg(s, a.role, a.online && a.holder);
}

function tab(which) {
  $("tabPres").setAttribute("aria-selected", which === "pres");
  $("tabFiles").setAttribute("aria-selected", which === "files");
  $("tabScreen").setAttribute("aria-selected", which === "screen");
  $("tabProg").setAttribute("aria-selected", which === "prog");
  $("panePres").hidden = which !== "pres";
  $("paneFiles").hidden = which !== "files";
  $("paneScreen").hidden = which !== "screen";
  $("paneProg").hidden = which !== "prog";
  showScreen(which === "screen" && !liveShown(which === "screen"));
}

function cmdMsg(text) {
  $("cmdMsg").textContent = text;
  $("cmdMsg").hidden = !text;
  if (text) setTimeout(() => ($("cmdMsg").hidden = true), 8000);
}

function handle(r) {
  if (r && r.code) cmdMsg(errText(r.code, r.err));
  else cmdMsg("");
  return r;
}

function fileResult(r) {
  const m = $("fileMsg");
  if (r && r.code) { m.textContent = errText(r.code, r.err); m.hidden = false; setTimeout(() => (m.hidden = true), 8000); }
  return r;
}

async function loadFiles() {
  if (!selected) return;
  const r = await go().CtrlCall(selected, "file.list", null);
  if (r.code) { fileResult(r); return; }
  files = r.data || [];
  renderFiles();
}

function renderFiles() {
  const inDir = files.filter((e) => {
    const parent = e.path.includes("/") ? e.path.slice(0, e.path.lastIndexOf("/")) : "";
    return parent === curDir;
  }).map((e) => ({ ...e, path: e.path }));
  const up = curDir ? `<tr data-up="1"><td colspan="4"><button class="btn ghost small" id="dirUp">↑ ${esc(T("up"))}</button></td></tr>` : "";
  $("curDir").textContent = "/" + curDir;
  $("cFiles").innerHTML = up + (inDir.map((e) => fileRow({ ...e, path: e.path }, true).replace(/padding-left:\d+px/, "padding-left:0")).join("") || `<tr><td class="muted">${esc(T("emptyFolder"))}</td></tr>`);
  const b = $("dirUp");
  if (b) b.onclick = () => { curDir = curDir.includes("/") ? curDir.slice(0, curDir.lastIndexOf("/")) : ""; renderFiles(); };
}

async function openPres(path) {
  const a = agentById(selected);
  if (!a?.holder) { const r = await go().CtrlCall(selected, "control.take", null); if (r.code) return fileResult(r); }
  const r = await go().CtrlCall(selected, "pres.open", { path });
  if (!fileResult(r).code) tab("pres");
}

async function onFileAction(e) {
  const btn = e.target.closest("button[data-act]");
  if (!btn) return;
  const tr = btn.closest("tr");
  const path = tr.dataset.path;
  const isDir = tr.dataset.dir === "1";
  switch (btn.dataset.act) {
    case "open": return openPres(path);
    case "check": return runCheck(path);
    case "get": return go().CtrlDownload(selected, path, isDir);
    case "ren": {
      const old = path.split("/").pop();
      const n = await ask(T("renameTo"), old);
      if (n && n !== old) { fileResult(await go().CtrlCall(selected, "file.rename", { from: path, to: join(curDir, n) })); loadFiles(); }
      return;
    }
    case "del":
      if (await ask(T("deleteConfirm", path.split("/").pop()))) { fileResult(await go().CtrlCall(selected, "file.delete", { path })); loadFiles(); }
  }
}

const transfers = new Map();
function renderProgress(p) {
  const key = (p.up ? "u:" : "d:") + p.agent + ":" + p.path;
  transfers.set(key, p);
  if (p.state !== "running") setTimeout(() => { transfers.delete(key); drawProgress(); }, p.state === "ok" ? 4000 : 15000);
  drawProgress();
}
function drawProgress() {
  $("progress").innerHTML = [...transfers.values()].map((p) => {
    const pct = p.total ? Math.floor((p.done / p.total) * 100) : 100;
    const st = p.state === "ok" ? `<span class="status ok">${esc(T("hashOk"))}</span>` : p.state === "error" ? `<span class="status err">${esc(p.err || "")}</span>` : `<span class="num">${pct}%</span>`;
    return `<div class="small"><div class="row" style="justify-content:space-between"><span>${p.up ? "↑" : "↓"} ${esc(p.path)}</span>${st}</div><div class="bar"><i style="width:${pct}%"></i></div></div>`;
  }).join("");
}

boot();
