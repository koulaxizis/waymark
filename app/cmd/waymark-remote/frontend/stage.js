// The presenter's helpers on the Controller (Waymark 0.1.2, Proposal 15 Β1-Β2),
// shared by the desktop app and the browser Controller (remote/):
//
//   - a talk timer that counts down, turns amber in the last minutes and red
//     when the time is over, and vibrates the phone at 5 min, 1 min and 0;
//   - the slide now and the next one as small pictures, with the speaker
//     notes of this slide, when the Agent's application can give them
//     (PowerPoint: pictures and notes; the built-in PDF viewer: pictures).
//
// The timer runs on this Controller only: nothing about it goes to the Agent.
import { T } from "./i18n.js";

const $ = (id) => document.getElementById(id);
const store = {
  get(k) { try { return localStorage.getItem("wm." + k); } catch { return null; } },
  set(k, v) { try { localStorage.setItem("wm." + k, v); } catch {} },
};
const buzz = (p) => { try { navigator.vibrate && navigator.vibrate(p); } catch {} };

// ---- Talk timer ----

let minutes = 20, endAt = 0, left = 0, running = false, tick = null, warned = 0;

function fmt(ms) {
  const over = ms < 0;
  const s = Math.floor(Math.abs(ms) / 1000) + (over ? 0 : (Math.abs(ms) % 1000 ? 1 : 0));
  const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), r = s % 60;
  const t = (h ? h + ":" + String(m).padStart(2, "0") : m) + ":" + String(r).padStart(2, "0");
  return (over ? "+" : "") + t;
}

function remaining() { return running ? endAt - Date.now() : left; }

function drawTimer() {
  const ms = remaining();
  const el = $("tClock");
  el.textContent = fmt(ms);
  const warn = ms > 0 && ms <= 5 * 60000;
  const over = ms <= 0;
  el.classList.toggle("warn", warn);
  el.classList.toggle("over", over);
  // The colour never says it alone: a word goes with it.
  $("tNote").textContent = over ? T("tOver") : warn ? T("tSoon") : "";
  $("tStart").textContent = T(running ? "tPause" : left === minutes * 60000 ? "tStart" : "tResume");
  // Warn once at each mark, on the way down only.
  for (const [mark, pattern] of [[5 * 60000, [200]], [60000, [200, 100, 200]], [0, [500, 200, 500, 200, 500]]]) {
    if (running && ms <= mark && warned > mark) {
      warned = mark;
      buzz(pattern);
      $("tClock").animate?.([{ opacity: 0.2 }, { opacity: 1 }], { duration: 300, iterations: 3 });
    }
  }
}

function setMinutes(n) {
  minutes = Math.max(1, Math.min(600, n | 0 || 20));
  store.set("talkMin", String(minutes));
  if (!running) { left = minutes * 60000; warned = left; }
  drawTimer();
}

function startPause() {
  if (running) {
    left = endAt - Date.now();
    running = false;
    clearInterval(tick);
  } else {
    endAt = Date.now() + left;
    running = true;
    tick = setInterval(drawTimer, 250);
  }
  drawTimer();
}

function reset() {
  running = false;
  clearInterval(tick);
  left = minutes * 60000;
  warned = left;
  drawTimer();
}

export function initTimer() {
  minutes = parseInt(store.get("talkMin"), 10) || 20;
  $("tMin").value = minutes;
  left = minutes * 60000;
  warned = left;
  $("tMin").addEventListener("change", () => setMinutes(parseInt($("tMin").value, 10)));
  $("tStart").onclick = startPause;
  $("tReset").onclick = reset;
  drawTimer();
}

// The language changed: redraw the words.
export function redrawTimer() { drawTimer(); }

// ---- Slide previews ----

let fetchFn = null;   // (slide) => Promise<{image, mime, notes} | {code}>
let fileKey = "";     // the open file, so a new file starts a new cache
let cache = new Map(); // slide -> preview, or a Promise while it is asked
let unsupported = false;
let want = { now: 0, next: 0 };

export function initPreview(fetch) {
  fetchFn = fetch;
}

function get(n) {
  if (!n) return Promise.resolve(null);
  if (cache.has(n)) return Promise.resolve(cache.get(n));
  const key = fileKey;
  const p = fetchFn(n).then((r) => {
    if (key !== fileKey) return null;
    if (!r || r.code) {
      cache.delete(n);
      if (r && r.code === "UNSUPPORTED") unsupported = true;
      return null;
    }
    cache.set(n, r);
    return r;
  });
  cache.set(n, p);
  return p;
}

function img(el, p) {
  if (p && p.image) {
    el.src = `data:${p.mime || "image/jpeg"};base64,${p.image}`;
    el.hidden = false;
  } else {
    el.removeAttribute("src");
    el.hidden = true;
  }
}

// updatePreview follows the Agent's state; visible is false for a role
// that does not drive slides.
export async function updatePreview(s, visible) {
  const box = $("pvBox");
  const key = s && s.file ? s.file + "|" + (s.fileSha || "") : "";
  if (key !== fileKey) {
    fileKey = key;
    cache = new Map();
    unsupported = false;
  }
  if (!visible || !key || unsupported || !fetchFn || s.kind === "video") { box.hidden = true; return; }
  const now = s.slide || 1;
  const next = s.slides ? (now < s.slides ? now + 1 : 0) : now + 1;
  if (want.now === now && want.next === next && !box.hidden) return;
  want = { now, next };
  const [a, b] = await Promise.all([get(now), get(next)]);
  if (want.now !== now || want.next !== next || key !== fileKey) return; // moved on meanwhile
  if (unsupported || (!a && !b)) { box.hidden = true; return; }
  box.hidden = false;
  $("pvNowNo").textContent = String(now);
  img($("pvNow"), a);
  $("pvNextNo").textContent = next ? String(next) : "";
  img($("pvNext"), b);
  $("pvEnd").hidden = !!next;
  const notes = (a && a.notes) || "";
  $("pvNotes").textContent = notes || T("noNotes");
  $("pvNotes").classList.toggle("muted", !notes);
  // Draw the one after next ahead of time, so Next shows it at once.
  if (next && (!s.slides || next < s.slides)) get(next + 1);
}

// ---- Laser pointer (Β3, 0.3b) ----
//
// With Laser on, a finger or the mouse held on the slide preview puts a red
// dot on the same place of the projected slide; letting go hides it. Only in
// Waymark's own viewer. Moves are sent at most every 50 ms, the last one wins.

let laserFn = null;      // ({x, y, on}) => Promise<{code} | {}>
let laserOn = false, laserBusy = false, laserNext = null, laserUsable = false;

export function initLaser(send) {
  laserFn = send;
  const b = $("pvLaser"), im = $("pvNow"), dot = $("pvDot");
  b.onclick = () => {
    laserOn = !laserOn;
    b.setAttribute("aria-pressed", String(laserOn));
    im.classList.toggle("laser-on", laserOn);
    if (!laserOn) laserSend({ x: 0, y: 0, on: false });
  };
  const at = (e) => {
    const r = im.getBoundingClientRect();
    return { x: Math.min(1, Math.max(0, (e.clientX - r.left) / Math.max(1, r.width))), y: Math.min(1, Math.max(0, (e.clientY - r.top) / Math.max(1, r.height))) };
  };
  let down = false;
  const show = (p) => {
    dot.hidden = !p.on;
    if (p.on) { dot.style.left = (p.x * 100) + "%"; dot.style.top = (p.y * 100) + "%"; }
  };
  im.addEventListener("pointerdown", (e) => {
    if (!laserOn || !laserUsable) return;
    e.preventDefault();
    down = true;
    im.setPointerCapture?.(e.pointerId);
    const p = { ...at(e), on: true };
    show(p); laserSend(p);
  });
  im.addEventListener("pointermove", (e) => {
    if (!down) return;
    e.preventDefault();
    const p = { ...at(e), on: true };
    show(p); laserSend(p);
  });
  const up = () => {
    if (!down) return;
    down = false;
    show({ on: false });
    laserSend({ x: 0, y: 0, on: false });
  };
  im.addEventListener("pointerup", up);
  im.addEventListener("pointercancel", up);
  im.addEventListener("dragstart", (e) => e.preventDefault());
}

async function laserSend(p) {
  if (!laserFn) return;
  if (laserBusy) { laserNext = p; return; }
  laserBusy = true;
  const t0 = performance.now();
  const r = await laserFn(p);
  if (r && r.code && r.code !== "WAIT") $("pvLaserMsg").textContent = errFn(r), $("pvLaserMsg").hidden = false;
  else $("pvLaserMsg").hidden = true;
  await new Promise((res) => setTimeout(res, Math.max(0, 50 - (performance.now() - t0))));
  laserBusy = false;
  // A release always goes out, even if a move was waiting.
  if (laserNext) { const n = laserNext; laserNext = null; laserSend(n); }
}

// updateLaser: the laser works for the key holder while Waymark's viewer
// shows the slides.
export function updateLaser(s, holder) {
  laserUsable = !!(holder && s && s.app === "viewer" && (s.status === "showing") && s.kind !== "video");
  const b = $("pvLaser");
  b.hidden = !(s && s.app === "viewer" && s.kind !== "video");
  b.disabled = !laserUsable;
  if (!laserUsable && laserOn) { laserOn = false; b.setAttribute("aria-pressed", "false"); $("pvNow").classList.remove("laser-on"); $("pvDot").hidden = true; }
}

// ---- Screen view (0.2) ----
//
// The Controller asks for one picture, shows it, waits for the rest of the
// frame time and asks again, only while the Screen tab is open and the page
// is visible. The Agent names who is watching and can turn it off.

let shotFn = null;       // ({display, width}) => Promise<screen | {code, err}>
let errFn = (r) => r.code;
let screenOn = false, screenLoop = 0, display = 0;

export function initScreen(shot, errText) {
  shotFn = shot;
  if (errText) errFn = errText;
  $("scrFps").value = store.get("scrFps") || "3";
  $("scrFps").onchange = () => store.set("scrFps", $("scrFps").value);
  $("scrDisplay").onchange = () => (display = parseInt($("scrDisplay").value, 10) || 0);
  document.addEventListener("visibilitychange", () => screenOn && !document.hidden && startScreen());
}

// The Screen tab opened (true) or closed (false), or the Agent changed.
export function showScreen(on) {
  screenOn = on;
  if (on) startScreen();
  else screenLoop++;
}

async function startScreen() {
  const me = ++screenLoop;
  const img = $("scrImg");
  while (screenOn && me === screenLoop && !document.hidden) {
    const t0 = performance.now();
    const width = Math.min(1600, Math.round((img.parentElement.clientWidth || 800) * (window.devicePixelRatio || 1)));
    const r = await shotFn({ display, width });
    if (me !== screenLoop) return;
    if (r && r.code === "BUSY") { await new Promise((res) => setTimeout(res, 300)); continue; }
    if (!r || r.code) {
      $("scrMsg").textContent = r && r.code === "UNSUPPORTED" ? T("screenUnsupported") : errFn(r || { code: "LINK" });
      $("scrMsg").hidden = false;
      if (r && (r.code === "SCREEN_OFF" || r.code === "UNSUPPORTED" || r.code === "NOT_ALLOWED")) {
        await new Promise((res) => setTimeout(res, 3000));
      } else {
        await new Promise((res) => setTimeout(res, 1000));
      }
      continue;
    }
    $("scrMsg").hidden = true;
    img.src = `data:${r.mime || "image/jpeg"};base64,${r.image}`;
    img.hidden = false;
    $("scrInfo").textContent = `${r.w}×${r.h}`;
    const sel = $("scrDisplay");
    if (r.displays > 1 && sel.options.length !== r.displays) {
      sel.innerHTML = Array.from({ length: r.displays }, (_, i) => `<option value="${i}">${T("display", i + 1)}</option>`).join("");
      sel.value = String(r.display);
    }
    sel.hidden = !(r.displays > 1);
    const gap = 1000 / (parseInt($("scrFps").value, 10) || 3);
    const wait = Math.max(200, gap - (performance.now() - t0));
    await new Promise((res) => setTimeout(res, wait));
  }
}

// ---- Presentation check (0.2) ----
//
// The Agent checks the file on the laptop that will show it: fonts, videos,
// hidden slides, newer PowerPoint features, the slide shape against the
// displays. Each finding says its level in words, not only in colour; a fix
// works on a copy or installs a font for this user only.

let checkFn = null;      // (cmd, args) => Promise<{data} | {code, err}>
let checkCanFix = () => false;
let checkOpen = null;    // (path) => open the copy
let checkErr = (r) => r.code;
let lastCheck = null, lastErr = null, checkBusy = false;

const escH = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);
const LV = { bad: "✕", warn: "⚠", info: "ℹ", ok: "✓" };

export function initCheck(run, canFix, open, errText) {
  checkFn = run;
  if (canFix) checkCanFix = canFix;
  checkOpen = open;
  if (errText) checkErr = errText;
  $("chkClose").onclick = () => { $("checkBox").hidden = true; lastCheck = lastErr = null; };
  $("chkList").addEventListener("click", (e) => {
    const b = e.target.closest("button[data-fix]");
    if (b && lastCheck) runCheck(lastCheck.path, b.dataset.fix);
  });
  $("chkFixed").addEventListener("click", (e) => {
    if (e.target.closest("button[data-open]") && lastCheck && checkOpen) checkOpen(lastCheck.path);
  });
}

// runCheck checks path, or applies the fix of one item and checks again.
export async function runCheck(path, item) {
  if (!checkFn || checkBusy) return;
  checkBusy = true;
  lastErr = null;
  $("checkBox").hidden = false;
  $("chkFile").textContent = path.split("/").pop();
  $("chkSum").textContent = T(item ? "fixing" : "checking");
  $("chkList").querySelectorAll("button").forEach((b) => (b.disabled = true));
  if (!item) { $("chkList").innerHTML = ""; $("chkFixed").hidden = true; }
  const r = await checkFn(item ? "file.fix" : "file.check", item ? { path, item } : { path });
  checkBusy = false;
  if (!r || r.code) { lastErr = r || { code: "LINK" }; if (!item) lastCheck = null; drawCheck(); return; }
  lastCheck = r.data;
  drawCheck();
  $("checkBox").scrollIntoView?.({ block: "nearest", behavior: "smooth" });
}

function itemText(it) {
  const a = it.args || [];
  let s = it.code === "PAGES" && !a[1] ? T("chk_PAGES_N", a[0]) : T("chk_" + it.code, ...a);
  if (it.code === "FONT_MISSING" && a[1]) s += " " + T("chk_FONT_FILE", a[1]);
  if (it.code === "VIDEO_MISSING") s += " " + T(a[2] ? "chk_VIDEO_FOUND" : "chk_VIDEO_SEND");
  return s;
}

function drawCheck() {
  const c = lastCheck;
  if (lastErr) {
    $("chkSum").textContent = checkErr(lastErr) || lastErr.code;
    if (!c) return;
  }
  if (!c) return;
  $("chkFile").textContent = c.path.split("/").pop();
  const bad = c.items.filter((i) => i.level === "bad").length;
  const warn = c.items.filter((i) => i.level === "warn").length;
  if (!lastErr) $("chkSum").textContent = bad || warn ? T("chkSummary", bad, warn) : T("chkClean");
  const fix = checkCanFix();
  $("chkList").innerHTML = c.items.map((it) => `<li class="lv-${it.level}">
      <span class="lv"><span aria-hidden="true">${LV[it.level] || ""}</span> ${escH(T("lv_" + it.level))}</span>
      <span class="what">${escH(itemText(it))}</span>
      ${it.fix && fix ? `<button class="btn small" type="button" data-fix="${escH(it.id)}">${escH(T("fix_" + it.fix))}</button>` : ""}
    </li>`).join("");
  const f = $("chkFixed");
  f.hidden = !c.fixed;
  if (c.fixed) {
    f.innerHTML = /\.(pptx|ppt|odp|pdf|key)$/i.test(c.fixed)
      ? `${escH(T("fixedCopy", c.fixed))} ${checkOpen && fix ? `<button class="btn small primary" type="button" data-open="1">${escH(T("openPres"))}</button>` : ""}`
      : escH(T("fixedFont", c.fixed));
  }
}

// The language changed: redraw the words.
export function redrawCheck() { if (lastCheck || lastErr) drawCheck(); }

// ---- Pictures and video (Proposal 17, 0.2.3) ----
//
// The Agent opens presentations, PDF, pictures, videos and folders of
// pictures. A video gets its own bar: play/pause, 10 seconds back and on,
// from the start, volume. The system's player (.mov .mkv .avi .wmv) takes
// only play and pause.

export const OPENABLE = /\.(pptx|ppt|key|odp|pdf|jpe?g|png|webp|gif|mp4|m4v|webm|mov|mkv|avi|wmv)$/i;

let mediaFn = null;  // (args) => Promise of the reply
let mediaNow = null; // the video's state as the Agent last told it

export function initMedia(call) {
  mediaFn = call;
  // For a video the play button comes first, above Start and End.
  const pad = document.querySelector("#panePres .pad");
  if (pad) pad.parentNode.insertBefore($("mediaBar"), pad);
  const go = (a) => () => mediaFn && mediaFn(a);
  $("mPlay").onclick = go({ act: "toggle" });
  $("mBack").onclick = go({ act: "skip", sec: -10 });
  $("mFwd").onclick = go({ act: "skip", sec: 10 });
  $("mFromStart").onclick = go({ act: "seek", sec: 0 });
  $("mVolDown").onclick = () => mediaFn && mediaFn({ act: "volume", vol: Math.max(0, Math.round(((mediaNow?.vol ?? 1) - 0.1) * 10) / 10) });
  $("mVolUp").onclick = () => mediaFn && mediaFn({ act: "volume", vol: Math.min(1, Math.round(((mediaNow?.vol ?? 1) + 0.1) * 10) / 10) });
  $("mMute").onclick = () => mediaFn && mediaFn({ act: "mute", mute: !mediaNow?.muted });
}

export function fmtTime(sec) {
  sec = Math.max(0, Math.floor(sec || 0));
  const h = Math.floor(sec / 3600), m = Math.floor((sec % 3600) / 60), x = String(sec % 60).padStart(2, "0");
  return h ? `${h}:${String(m).padStart(2, "0")}:${x}` : `${m}:${x}`;
}

// updateMedia follows the Agent's state; enabled is false while this
// Controller does not hold the control or the link is down. It returns the
// text for the big counter (the video's time), or "" when no video is open.
export function updateMedia(s, enabled) {
  const bar = $("mediaBar");
  const video = !!(s && s.file && s.kind === "video");
  bar.hidden = !video;
  $("panePres").classList.toggle("isvideo", video); // no slide buttons for a video
  if (!video) { mediaNow = null; return ""; }
  const m = s.media || {};
  mediaNow = m;
  $("mPlay").textContent = m.playing ? "⏸ " + T("mPause") : "▶ " + T("mPlay");
  $("mMute").textContent = m.muted ? T("mUnmute") : T("mMute");
  const full = !!m.full;
  ["mBack", "mFwd", "mFromStart", "mVolDown", "mVolUp", "mMute"].forEach((id) => ($(id).hidden = !full));
  $("mNote").hidden = full;
  bar.querySelectorAll("button").forEach((b) => (b.disabled = !enabled));
  $("mInfo").textContent = full ? T("mVolume", Math.round((m.muted ? 0 : m.vol ?? 1) * 100)) : "";
  if (!full) return m.playing ? "▶" : "⏸";
  return m.dur ? `${fmtTime(m.pos)} / ${fmtTime(m.dur)}` : fmtTime(m.pos);
}

// ---- Short messages (Β6, 0.3b) ----
//
// The operator, the secretariat and the supervisor of one Agent write to
// each other. The Agent passes each message on and keeps nothing; this page
// keeps the last ones in memory only, until it closes.

let msgFn = null;           // (text) => Promise<{code} | {}>
let msgs = [], msgMine = [], msgUnread = 0;
const MSG_KEEP = 100;

export function initMessages(send) {
  msgFn = send;
  const box = $("msgBox");
  box.addEventListener("toggle", () => { if (box.open) { msgUnread = 0; drawMessages(); $("msgText").focus({ preventScroll: true }); } });
  $("msgText").addEventListener("keydown", (e) => e.stopPropagation());
  $("msgForm").onsubmit = async (e) => {
    e.preventDefault();
    const inp = $("msgText"), text = inp.value.trim();
    if (!text || !msgFn) return;
    $("msgSend").disabled = true;
    msgMine.push(text);
    const r = await msgFn(text);
    $("msgSend").disabled = false;
    if (r && r.code) {
      msgMine.splice(msgMine.indexOf(text), 1);
      $("msgErr").textContent = errFn(r);
      $("msgErr").hidden = false;
      return;
    }
    $("msgErr").hidden = true;
    inp.value = "";
  };
}

// messageEvent takes an event from the Agent; true when it was a message.
export function messageEvent(ev) {
  if (!ev || ev.kind !== "msg" || typeof ev.text !== "string") return false;
  const i = msgMine.indexOf(ev.text);
  const mine = i >= 0;
  if (mine) msgMine.splice(i, 1);
  msgs.push({ who: ev.by?.name || "", role: ev.by?.role || "", text: ev.text, at: ev.at || Date.now(), mine });
  if (msgs.length > MSG_KEEP) msgs.shift();
  if (!mine && !$("msgBox").open) {
    msgUnread++;
    try { navigator.vibrate?.(60); } catch {}
  }
  drawMessages();
  return true;
}

// clearMessages forgets them, when the page leaves this Agent.
export function clearMessages() { msgs = []; msgMine = []; msgUnread = 0; drawMessages(); }

function drawMessages() {
  const n = $("msgNew");
  n.hidden = !msgUnread;
  n.textContent = msgUnread ? T("msgNew", msgUnread) : "";
  const hh = (t) => { const d = new Date(t); return String(d.getHours()).padStart(2, "0") + ":" + String(d.getMinutes()).padStart(2, "0"); };
  $("msgList").innerHTML = msgs.length
    ? msgs.map((m) => `<li class="${m.mine ? "mine" : ""}"><span class="who">${escH(m.mine ? T("msgMe") : m.who)}${m.role ? " · " + escH(T("role_" + m.role)) : ""} · <span class="num">${hh(m.at)}</span></span><span class="text">${escH(m.text)}</span></li>`).join("")
    : `<li class="muted small">${escH(T("msgNone"))}</li>`;
  const l = $("msgList");
  l.scrollTop = l.scrollHeight;
}
