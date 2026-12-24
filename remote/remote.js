// Waymark Remote, browser Controller (flow B of the Doc).
//
// The page loads once from waymarked.site and then talks only to the Agent on
// the local network, over a WebRTC data channel (DTLS). The QR carries the
// Agent's addresses, its DTLS fingerprint and a one-time token. The page
// shows a return code with its own address; the presenter types it on the
// Agent, the Agent opens its firewall path and the page connects.
//
// After pairing the page keeps a resume key, so a lost link (Wi-Fi gone, a
// reload, a new address) comes back without a new QR (Proposal 13).
import { T, setLang, lang, applyI18n, errText } from "./i18n.js";
import { Sha256 } from "./sha256.js";
import { initLive, liveState, liveEvent, liveShown, liveActive } from "./live.js";
import { initTimer, redrawTimer, initPreview, updatePreview, initScreen, showScreen, initCheck, runCheck, redrawCheck, OPENABLE, LITE_OPENABLE, initMedia, updateMedia, initLaser, updateLaser, initMessages, messageEvent, clearMessages, initProg, loadProg, progEvent, clearProg, updateProg, readyText, checkTag } from "./stage.js";

const $ = (id) => document.getElementById(id);
const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
const enc = new TextEncoder();
const VERSION = 1;
const CHUNK = 64 << 10;
const CROCK = "0123456789ABCDEFGHJKMNPQRSTVWXYZ";

// ---------- small helpers ----------
const store = {
  get(k, d) { try { return localStorage.getItem("wm." + k) ?? d; } catch { return d; } },
  set(k, v) { try { localStorage.setItem("wm." + k, v); } catch {} },
};
const b64u = (u8) => b64(u8).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
const unb64u = (s) => unb64(s.replace(/-/g, "+").replace(/_/g, "/"));
function b64(u8) {
  let s = "";
  for (let i = 0; i < u8.length; i += 0x8000) s += String.fromCharCode.apply(null, u8.subarray(i, i + 0x8000));
  return btoa(s);
}
function unb64(s) {
  const bin = atob(s + "===".slice((s.length + 3) % 4));
  const o = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) o[i] = bin.charCodeAt(i);
  return o;
}
const cat = (...a) => { const o = new Uint8Array(a.reduce((x, y) => x + y.length, 0)); let i = 0; for (const x of a) { o.set(x, i); i += x.length; } return o; };
const hexFp = (u8) => Array.from(u8, (b) => b.toString(16).padStart(2, "0").toUpperCase()).join(":");
const fpBytes = (s) => Uint8Array.from(s.split(":"), (h) => parseInt(h, 16));
const eq = (a, b) => a.length === b.length && a.every((x, i) => x === b[i]);
const rid = () => Array.from(crypto.getRandomValues(new Uint8Array(6)), (b) => b.toString(16).padStart(2, "0")).join("");

async function hmac(key, ...parts) {
  const k = await crypto.subtle.importKey("raw", key, { name: "HMAC", hash: "SHA-256" }, false, ["sign"]);
  return new Uint8Array(await crypto.subtle.sign("HMAC", k, cat(...parts)));
}
function crockford(v, n) {
  let s = "";
  for (let i = 0; i < n; i++) { s = CROCK[Number(v & 31n)] + s; v >>= 5n; }
  return s;
}

function show(id) {
  for (const s of ["sStart", "sSetup", "sCode", "sSas", "sLive", "sEnd", "sClicker"]) $(s).hidden = s !== id;
}
function msg(id, text, kind = "err") {
  const m = $(id);
  m.className = "msg " + kind;
  m.textContent = text || "";
  m.hidden = !text;
}

// ---------- language and theme ----------
function setTheme(t) {
  document.documentElement.dataset.theme = t === "light" ? "light" : "dark";
  store.set("theme", t);
}
function initChrome() {
  setLang(store.get("lang", (navigator.language || "el").startsWith("el") ? "el" : "en"));
  setTheme(store.get("theme", "dark"));
  const relabel = () => {
    applyI18n();
    $("btnLang").textContent = lang() === "el" ? "EN" : "EL";
    if (agent) renderLive();
    if (wired) { redrawTimer(); redrawCheck(); }
  };
  relabel();
  $("btnLang").onclick = () => { setLang(lang() === "el" ? "en" : "el"); store.set("lang", lang()); relabel(); };
  $("btnTheme").onclick = () => setTheme(document.documentElement.dataset.theme === "dark" ? "light" : "dark");
}

// ---------- 1. the QR ----------
let A = null; // { ips, port, fp, token }

function parsePayload(s) {
  s = decodeURIComponent(String(s).trim());
  const i = s.indexOf("WM1.");
  if (i < 0) throw new Error(T("w_badQR"));
  // WM1.<ip,ip>.<port>.<fp>.<token>: IPs contain dots, so split from the right.
  const p = s.slice(i).split(/[\s#&?]/)[0].split(".");
  const token = unb64u(p.pop()), fp = unb64u(p.pop()), port = parseInt(p.pop(), 10);
  const ips = p.slice(1).join(".").split(",").filter((x) => /^\d+\.\d+\.\d+\.\d+$/.test(x));
  if (token.length !== 16 || fp.length !== 32 || !(port > 0 && port < 65536) || !ips.length) throw new Error(T("w_badQR"));
  return { ips, port, fp, token };
}

function takeQR(text) {
  try {
    A = parsePayload(text);
  } catch (e) {
    show("sStart");
    msg("startMsg", e.message);
    return;
  }
  // Keep the one-time token out of the address bar and of shared links.
  history.replaceState(null, "", location.pathname);
  $("nameInput").value = store.get("name", defaultName());
  const rl = relayCfg();
  $("relayUrlIn").value = rl?.url || "";
  $("relayKeyIn").value = rl?.key || "";
  const r = store.get("role", "operator");
  document.querySelectorAll('input[name=role]').forEach((x) => (x.checked = x.value === r));
  show("sSetup");
}

function defaultName() {
  const ua = navigator.userAgent;
  if (/Android/.test(ua)) return "Android";
  if (/iPhone|iPad/.test(ua)) return "iPhone";
  return "Browser";
}

// The page keeps its own files for a reload without the internet (0.3b).
// Only in a secure page, and never in the Android app, which carries them.
if ("serviceWorker" in navigator && window.isSecureContext && !window.WaymarkAndroid) {
  navigator.serviceWorker.register("sw.js", { scope: "./" }).catch(() => {});
}

let scanStream = null;
// Scanning uses the built-in BarcodeDetector where there is one (Chrome on
// Android) and the bundled jsQR elsewhere (Safari, Firefox, the Android app).
function loadJsQR() {
  if (window.jsQR) return Promise.resolve(window.jsQR);
  return new Promise((res, rej) => {
    const sc = document.createElement("script");
    sc.src = "vendor/jsQR.js";
    sc.onload = () => res(window.jsQR);
    sc.onerror = () => rej(new Error(T("w_noScan")));
    document.head.append(sc);
  });
}

async function scan() {
  msg("startMsg", "");
  if (!navigator.mediaDevices?.getUserMedia) { msg("startMsg", T("w_noScan"), "info"); return; }
  let detect;
  if ("BarcodeDetector" in window) {
    const det = new BarcodeDetector({ formats: ["qr_code"] });
    detect = async (v) => (await det.detect(v).catch(() => [])).map((x) => x.rawValue);
  } else {
    const jsQR = await loadJsQR();
    const cv = document.createElement("canvas"), cx = cv.getContext("2d", { willReadFrequently: true });
    detect = async (v) => {
      const w = Math.min(v.videoWidth, 800), h = Math.round((v.videoHeight * w) / (v.videoWidth || 1));
      if (!w || !h) return [];
      cv.width = w; cv.height = h;
      cx.drawImage(v, 0, 0, w, h);
      const r = jsQR(cx.getImageData(0, 0, w, h).data, w, h, { inversionAttempts: "dontInvert" });
      return r ? [r.data] : [];
    };
  }
  const v = $("video");
  scanStream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: "environment" } });
  v.srcObject = scanStream;
  v.hidden = false;
  await v.play();
  const tick = async () => {
    if (!scanStream) return;
    const hit = (await detect(v)).find((x) => x.includes("WM1."));
    if (hit) { stopScan(); takeQR(hit); return; }
    setTimeout(tick, 120);
  };
  tick();
}
function stopScan() {
  if (scanStream) scanStream.getTracks().forEach((t) => t.stop());
  scanStream = null;
  $("video").hidden = true;
}

// ---------- 2-3. offer, return code ----------
let pc = null, dc = null, myFp = null, myIP = null, myPort = 0, myName = "", myRole = "operator";

async function prepare() {
  myName = $("nameInput").value.trim() || defaultName();
  myRole = document.querySelector("input[name=role]:checked")?.value || "operator";
  store.set("name", myName);
  store.set("role", myRole);
  setRelay($("relayUrlIn").value, $("relayKeyIn").value);
  if (!window.RTCPeerConnection) { msg("setupMsg", T("w_noWebRTC")); return; }
  $("btnSetup").disabled = true;
  show("sCode");
  $("retCode").textContent = "…";
  // Camera permission makes Chrome show real local IPs instead of .local
  // names. The stream is never displayed or recorded and stops at once.
  let st = null;
  try { st = await navigator.mediaDevices.getUserMedia({ video: true }); } catch {}
  try { await makeOffer(); } finally { if (st) st.getTracks().forEach((t) => t.stop()); $("btnSetup").disabled = false; }
}

// newPC builds the page's side of the Agent's offer, rebuilt from what the
// page knows: ICE credentials from secret and the Agent's DTLS fingerprint.
// It returns the page's fingerprint and host candidates.
async function newPC(secret, agentFp) {
  const ufrag = b64u(await hmac(secret, enc.encode("ice-ufrag"))).slice(0, 8);
  const pwd = b64u(await hmac(secret, enc.encode("ice-pwd"))).slice(0, 24);
  const p = new RTCPeerConnection({ iceServers: [] });
  const d = p.createDataChannel("waymark", { negotiated: true, id: 0 });
  // The Agent is an ICE-lite offerer.
  const offer = [
    "v=0", "o=- 1 1 IN IP4 127.0.0.1", "s=-", "t=0 0", "a=group:BUNDLE 0", "a=ice-lite",
    "m=application 9 UDP/DTLS/SCTP webrtc-datachannel", "c=IN IP4 0.0.0.0",
    "a=ice-ufrag:" + ufrag, "a=ice-pwd:" + pwd, "a=fingerprint:sha-256 " + hexFp(agentFp),
    "a=setup:actpass", "a=mid:0", "a=sctp-port:5000", "a=max-message-size:262144", "",
  ].join("\r\n");
  await p.setRemoteDescription({ type: "offer", sdp: offer });
  const answer = await p.createAnswer();
  const gathered = new Promise((res) => {
    p.onicegatheringstatechange = () => p.iceGatheringState === "complete" && res();
    setTimeout(res, 3000);
  });
  await p.setLocalDescription(answer);
  await gathered;
  const sdp = p.localDescription.sdp;
  const fp = fpBytes(/a=fingerprint:sha-256 ([0-9A-F:]+)/i.exec(sdp)[1]);
  const cands = [...sdp.matchAll(/a=candidate:\S+ 1 udp \d+ (\S+) (\d+) typ host/gi)].map((m) => ({ ip: m[1], port: +m[2] }));
  return { pc: p, dc: d, fp, cands };
}

const isV4 = (ip) => /^\d+\.\d+\.\d+\.\d+$/.test(ip);

// pickV4 orders the page's IPv4 candidates, those on the Agent's subnet first.
function pickV4(cands, agentIPs) {
  const score = (ip) => Math.max(...agentIPs.map((a) => { const x = a.split("."), y = ip.split("."); let n = 0; while (n < 4 && x[n] === y[n]) n++; return n; }));
  return cands.filter((c) => isV4(c.ip)).sort((a, b) => score(b.ip) - score(a.ip));
}

// wire hands a connected channel to onMsg, in order: the hello-ack check is
// async and the confirm may already be behind it. backlog holds messages
// that came before.
function wire(p, d, backlog = []) {
  let q = Promise.resolve();
  const take = (raw) => { q = q.then(() => onMsg(JSON.parse(raw))).catch((e) => console.error(e)); };
  backlog.forEach(take);
  d.onmessage = (ev) => d === dc && take(ev.data);
  d.onclose = () => d === dc && lost();
  p.onconnectionstatechange = () => p === pc && p.connectionState === "failed" && lost();
}

// lost ends a pairing; a live link comes back through relink.
function lost() {
  if (phase === "pair") ended("w_ended");
  else if (phase === "live") relink();
}

function closePC() {
  const p = pc, d = dc;
  pc = dc = null;
  try { p && p.close(); } catch {}
  try { d?.relay && d.close(); } catch {}
}

async function makeOffer() {
  const n = await newPC(A.token, A.fp);
  pc = n.pc;
  dc = n.dc;
  myFp = n.fp;
  dc.onopen = onOpen;
  wire(pc, dc);
  const v4 = pickV4(n.cands, A.ips);
  if (v4.length) {
    myIP = v4[0].ip;
    myPort = v4[0].port;
    await showCode();
  } else if (n.cands.length) {
    myPort = n.cands[0].port;
    $("manualIP").hidden = false;
  } else {
    msg("codeMsg", T("w_noWebRTC"));
  }
}

// returnCode is the code the presenter types on the Agent: this page's
// address and port with a check made with key.
async function returnCode(key, ipStr, port) {
  const ip = ipStr.split(".").map(Number);
  if (ip.length !== 4 || ip.some((x) => !(x >= 0 && x <= 255))) return "";
  const s = await hmac(key, enc.encode("wm-return"), Uint8Array.from(ip), Uint8Array.of(port >> 8, port & 255));
  const chk = ((s[0] << 8) | s[1]) >> 4;
  let v = (BigInt(((ip[0] << 24) >>> 0) + (ip[1] << 16) + (ip[2] << 8) + ip[3]) << 16n) | BigInt(port);
  v = (v << 12n) | BigInt(chk);
  const c = crockford(v, 12);
  return c.slice(0, 4) + "-" + c.slice(4, 8) + "-" + c.slice(8);
}

async function showCode() {
  const c = await returnCode(A.token, myIP, myPort);
  if (!c) return;
  $("retCode").textContent = c;
  $("manualIP").hidden = true;
  $("btnConnect").disabled = false;
}

let openTimer = null;
async function connect() {
  $("btnConnect").disabled = true;
  msg("codeMsg", T("connecting"), "info");
  for (const ip of A.ips) {
    try {
      await pc.addIceCandidate({ candidate: `candidate:1 1 udp 2130706431 ${ip} ${A.port} typ host`, sdpMid: "0", sdpMLineIndex: 0 });
    } catch {}
  }
  clearTimeout(openTimer);
  openTimer = setTimeout(() => {
    if (dc.readyState !== "open") { msg("codeMsg", T("w_notOpen")); $("btnConnect").disabled = false; }
  }, 20000);
}

// ---------- 4. hello and the check number ----------
let phase = "pair"; // pair, live, ended
let acked = false;  // the Agent proved it holds the token
async function onOpen() {
  clearTimeout(openTimer);
  const mac = await hmac(A.token, enc.encode("wm-b-hello"), myFp, A.fp);
  send({ t: "hello", v: VERSION, fp: b64u(myFp), mac: b64u(mac), name: myName, role: myRole });
}

async function onAck(m) {
  const want = await hmac(A.token, enc.encode("wm-b-ack"), myFp, A.fp);
  if (!m.mac || !eq(unb64u(m.mac), want)) { ended("w_badAgent"); return; }
  acked = true;
  const s = await hmac(A.token, enc.encode("sas"), myFp, A.fp);
  $("sasNum").textContent = String((((s[0] << 24) >>> 0) + (s[1] << 16) + (s[2] << 8) + s[3]) % 10000).padStart(4, "0");
  show("sSas");
}

async function onMsg(m) {
  lastSeen = Date.now();
  if (phase === "pair") {
    if (m.t === "hello-ack") await onAck(m);
    else if (m.t === "confirm" && acked) goLive(m);
    else if (m.t === "reject") ended("w_rejected");
    else if (m.t === "err") ended(m.code === "VERSION" ? "errVersion" : null, m.err);
    return;
  }
  switch (m.t) {
    case "ok":
    case "error": {
      const p = pending.get(m.id);
      if (!p) return;
      if (m.t === "error" || !p.stream) { pending.delete(m.id); clearTimeout(p.timer); }
      // An error during a download ends that download.
      if (m.t === "error" && p.started) p.stream({ error: m });
      else p.resolve(m);
      if (m.t === "ok" && p.stream) p.started = true;
      return;
    }
    case "file.data": {
      const p = pending.get(m.id);
      if (p && p.stream) p.stream(m.data);
      return;
    }
    case "state":
      agent.state = m.data;
      renderLive();
      return;
    case "addrs": {
      // Every address the Agent has, best first, and the port it comes back on.
      const d = m.data || {};
      const list = Array.isArray(d.addrs) ? d.addrs.filter((a) => a && isV4(a.ip)) : [];
      if (R && d.port > 0 && list.length) {
        R.ips = list.map((a) => a.ip);
        R.kinds = Object.fromEntries(list.map((a) => [a.ip, a.kind]));
        R.port = d.port;
        R.bt = typeof d.bt === "string" && /^[0-9A-F:]{17}\/\d{1,2}$/i.test(d.bt) ? d.bt : "";
        saveR();
        findPath();
      }
      return;
    }
    case "event":
      if (m.data?.kind === "file.new") loadFiles();
      if (m.data?.kind === "control.taken") cmdMsg(T("takenBySupervisor", m.data.by?.name || ""));
      liveEvent(m.data);
      messageEvent(m.data);
      progEvent(m.data);
      if (m.data?.kind === "file.checked" && !$("paneFiles").hidden) loadFiles();
      return;
    case "bye":
      forgetR();
      ended("w_ended");
  }
}

function send(o) { dc.send(JSON.stringify(o)); }

// ---------- 5. live ----------
let agent = null; // { id, role, state }
let lastSeen = 0, latency = 0, seq = 0, wakeLock = null, pinger = null;
const pending = new Map();

function goLive(m) {
  phase = "live";
  agent = { id: m.id, role: m.role, state: null };
  forgetR();
  if (m.rk) {
    // The Agent keeps the key for 24 h; the page a little less.
    R = { ips: A.ips, kinds: {}, port: A.port, fp: b64u(A.fp), rk: m.rk, id: m.id, role: m.role, name: myName, until: Date.now() + 23.5 * 3600e3 };
    saveR();
  }
  enterLive();
  linkUp();
}

function enterLive() {
  show("sLive");
  wireLive();
  clearInterval(pinger);
  let n = 0;
  // A heartbeat every second: the top bar turns to "lost" after 3 s of
  // silence, and after 20 s the page stops waiting and reconnects.
  pinger = setInterval(async () => {
    if (phase !== "live" || linking || !dc || dc.readyState !== "open") return;
    if (Date.now() - lastSeen > 20000) { relink(); return; }
    if (++n % 5 === 0) findPath();
    const t0 = performance.now();
    const r = await call("ping", { t0: Date.now() }, 3000);
    if (r.t === "ok") latency = Math.round(performance.now() - t0);
    renderTop();
  }, 1000);
  keepAwake();
}

function linkUp() {
  linking = false;
  lastSeen = Date.now();
  tellRelay();
  $("backBox").hidden = true;
  call("state.get").then((r) => { if (r.t === "ok") { agent.state = r.data; renderLive(); } });
  if (!$("paneFiles").hidden) loadFiles();
  findPath();
  renderTop();
}

// findPath reads which of the Agent's addresses the link runs over, for
// the "over Wi-Fi" note at the top.
async function findPath() {
  const p = pc;
  if (dc?.relay) { path = dc.kind || "relay"; renderTop(); return; }
  if (!p) return;
  try {
    const st = await p.getStats();
    let pair = null;
    st.forEach((x) => { if (x.type === "transport" && x.selectedCandidatePairId) pair = st.get(x.selectedCandidatePairId); });
    if (!pair) st.forEach((x) => { if (x.type === "candidate-pair" && x.nominated && x.state === "succeeded") pair = x; });
    const rc = pair && st.get(pair.remoteCandidateId);
    const ip = rc && (rc.address || rc.ip);
    if (ip && p === pc) path = R?.kinds?.[ip] || "";
  } catch {}
  renderTop();
}

// ---------- 5b. coming back ----------
// R is what the page keeps to come back without a new QR: the Agent's
// addresses and port, its fingerprint and the resume key from pairing.
let R = null, linking = false, kick = null, path = "";
const RKEY = "resume";
function saveR() { if (R) store.set(RKEY, JSON.stringify(R)); }
function forgetR() { R = null; try { localStorage.removeItem("wm." + RKEY); } catch {} }
function loadR() {
  try {
    const r = JSON.parse(store.get(RKEY, "null"));
    if (r && r.until > Date.now() && r.rk && r.fp && r.id && r.port && r.ips?.length) return r;
  } catch {}
  forgetR();
  return null;
}
const sleep = (ms) => new Promise((res) => setTimeout(res, ms));

function failPending() {
  for (const [, p] of pending) {
    clearTimeout(p.timer);
    if (p.started && p.stream) p.stream({ error: { t: "error", code: "LINK" } });
    else p.resolve({ t: "error", code: "LINK" });
  }
  pending.clear();
}

// relink brings a live link back: a try every second or so, on every
// address the Agent gave, until the resume key runs out or the presenter
// scans a new QR.
async function relink() {
  if (linking || phase !== "live") return;
  if (!R) { ended("w_ended"); return; }
  linking = true;
  failPending();
  $("backBox").hidden = false;
  $("backCodeBox").hidden = true;
  renderTop();
  relayLoop();
  btLoop();
  for (let tries = 1; phase === "live" && linking; tries++) {
    if (!R || Date.now() > R.until) { forgetR(); ended("w_ended"); return; }
    let ok = false;
    try { ok = await attempt(tries); } catch (e) { console.error(e); }
    if (ok) { linkUp(); return; }
    if (phase !== "live") return;
    await sleep(1000);
  }
}

// attempt is one try on a fresh connection. From the third try on it is
// probably this laptop's firewall (a Windows "Public" network), so the page
// shows a return code first; typed on the Agent it opens the way, and the
// checks start on Connect, as at pairing, or after a minute by themselves.
async function attempt(tries) {
  closePC();
  const key = unb64u(R.rk), afp = unb64u(R.fp);
  const n = await newPC(key, afp);
  if (phase !== "live" || !linking) { n.pc.close(); return false; }
  pc = n.pc;
  dc = n.dc;
  myFp = n.fp;
  const p = pc, d = dc;
  const opened = new Promise((res) => {
    d.onopen = () => res(true);
    d.onclose = () => res(false);
    p.onconnectionstatechange = () => p.connectionState === "failed" && res(false);
  });
  if (tries >= 3) {
    const v4 = pickV4(n.cands, R.ips);
    $("backCode").textContent = (v4.length && (await returnCode(key, v4[0].ip, v4[0].port))) || "–";
    $("backCodeBox").hidden = false;
    await new Promise((res) => { kick = res; setTimeout(res, 60000); });
    kick = null;
    if (p !== pc || phase !== "live") return false;
  }
  for (const ip of R.ips) {
    try {
      await p.addIceCandidate({ candidate: `candidate:1 1 udp 2130706431 ${ip} ${R.port} typ host`, sdpMid: "0", sdpMLineIndex: 0 });
    } catch {}
  }
  if (!(await Promise.race([opened, sleep(15000).then(() => false)])) || p !== pc) return false;
  // The page proves it holds the key; the Agent proves it back.
  const buf = [];
  let wake = () => {};
  d.onmessage = (ev) => { buf.push(ev.data); wake(); };
  d.onclose = () => wake();
  const mac = await hmac(key, enc.encode("wm-b-resume"), myFp, afp);
  try { d.send(JSON.stringify({ t: "resume", v: VERSION, id: R.id, fp: b64u(myFp), mac: b64u(mac) })); } catch { return false; }
  await Promise.race([new Promise((res) => { wake = res; if (buf.length) res(); }), sleep(10000)]);
  if (!buf.length || p !== pc || d.readyState !== "open") return false;
  let m = null;
  try { m = JSON.parse(buf[0]); } catch {}
  if (m?.t === "err") { forgetR(); ended(m.code === "VERSION" ? "errVersion" : null, m.err); return false; }
  const want = await hmac(key, enc.encode("wm-b-resumed"), myFp, afp);
  if (m?.t !== "resumed" || !m.mac || !eq(unb64u(m.mac), want)) return false;
  wire(p, d, buf.slice(1));
  return true;
}

// ---------- 5c. over the relay (0.1.2) ----------
// When the phone and the Agent share no network, the page joins the Agent's
// room on the relay the person set (the Agent waits there while the page is
// away) and the two run a channel of their own over it: AES-256-GCM with
// keys from the resume key and fresh nonces from both sides. The relay sees
// only ciphertext. Package rtc (relaylink.go) is the Agent end.
const RELAY = "relay";
function relayCfg() {
  try { const c = JSON.parse(store.get(RELAY, "null")); return c && c.url ? c : null; } catch { return null; }
}
function setRelay(url, key) {
  url = String(url || "").trim();
  if (!url) { try { localStorage.removeItem("wm." + RELAY); } catch {} return; }
  if (!/^[a-z]+:\/\//i.test(url)) url = "wss://" + url;
  url = url.replace(/^https:/i, "wss:").replace(/^http:/i, "ws:").replace(/\/+$/, "");
  store.set(RELAY, JSON.stringify({ url, key: String(key || "") }));
}
function tellRelay() {
  const c = relayCfg();
  if (!c || !dc || dc.readyState !== "open") return;
  try { send({ v: VERSION, t: "addrs", data: { relay: { url: c.url, key: c.key } } }); } catch {}
}
const hex = (u8) => Array.from(u8, (b) => b.toString(16).padStart(2, "0")).join("");
const ctrNonce = (n) => { const b = new Uint8Array(12); new DataView(b.buffer).setBigUint64(4, BigInt(n)); return b; };
async function aesKey(raw, use) { return crypto.subtle.importKey("raw", raw, "AES-GCM", false, [use]); }

// relayLink joins the room and runs the handshake over it.
async function relayLink() {
  const c = relayCfg();
  if (!c || !R) return null;
  const key = unb64u(R.rk);
  const room = hex((await hmac(key, enc.encode("wm-b-room"))).slice(0, 16));
  const protos = ["waymark"];
  if (c.key) protos.push("k." + hex(enc.encode(c.key)));
  let ws;
  try { ws = new WebSocket(`${c.url}/r/${room}?s=a`, protos); } catch { return null; }
  ws.binaryType = "arraybuffer";
  const port = msgPort();
  ws.onmessage = (ev) => { if (typeof ev.data !== "string") port.take(new Uint8Array(ev.data)); };
  ws.onclose = () => port.end();
  port.out = (b) => { if (ws.readyState === 1) ws.send(b); };
  port.shut = () => { try { ws.close(); } catch {} };
  const opened = await Promise.race([new Promise((res) => { ws.onopen = () => res(true); ws.onerror = () => res(false); }), sleep(10000).then(() => false)]);
  if (!opened || ws.readyState !== 1) { port.shut(); return null; }
  const d = await boxLink(port, "relay");
  // The relay closes a quiet socket: a ping now and then (answered by it).
  if (d) { const keep = setInterval(() => { if (ws.readyState === 1 && d.readyState === "open") ws.send("ping"); else clearInterval(keep); }, 25000); }
  return d;
}

// msgPort is a socket that carries whole messages, as boxLink wants it:
// take() and end() feed it, out() and shut() are set by its owner.
function msgPort() {
  const inbox = [];
  let wake = () => {}, ended = false, onmsg = null, onend = null;
  return {
    out: () => {},
    shut: () => {},
    take(b) { if (onmsg) onmsg(b); else { inbox.push(b); wake(); } },
    end() { if (ended) return; ended = true; wake(); onend?.(); },
    async next(ms) {
      if (!inbox.length && !ended) await Promise.race([new Promise((res) => (wake = res)), sleep(ms)]);
      return inbox.shift() || null;
    },
    listen(fn, endFn) { onmsg = fn; onend = endFn; inbox.splice(0).forEach(fn); if (ended) endFn(); },
  };
}

// boxLink runs the page end of the handshake (package rtc, relaylink.go) on
// a message port and returns an object shaped like a data channel (send,
// readyState, onmessage, onclose, close), so the rest of the page does not
// care which way the link runs: the relay, or Bluetooth from the app.
async function boxLink(port, kind) {
  const key = unb64u(R.rk);
  const nP = crypto.getRandomValues(new Uint8Array(16));
  port.out(cat(enc.encode("WMR1"), Uint8Array.of(VERSION), nP, enc.encode(R.id)));
  const m2 = await port.next(10000);
  if (!m2 || m2.length !== 48) { port.shut(); return null; }
  const nA = m2.slice(0, 16);
  if (!eq(m2.slice(16), await hmac(key, enc.encode("wm-b-relay-agent"), nP, nA))) { port.shut(); return null; }
  port.out(await hmac(key, enc.encode("wm-b-relay-page"), nP, nA));
  const sk = await aesKey(await hmac(key, enc.encode("wm-b-relay-p2a"), nP, nA), "encrypt");
  const rk = await aesKey(await hmac(key, enc.encode("wm-b-relay-a2p"), nP, nA), "decrypt");
  let sctr = 0, rctr = 0, sq = Promise.resolve(), rq = Promise.resolve();
  const d = {
    relay: true, // a boxed link: not WebRTC
    kind,
    readyState: "open",
    bufferedAmount: 0,
    onmessage: null,
    onclose: null,
    send(str) {
      if (d.readyState !== "open") throw new Error("closed");
      const n = sctr++;
      const b = enc.encode(str);
      d.bufferedAmount += b.length;
      // Boxes go out in order: each waits for the one before.
      sq = sq.then(async () => {
        const box = new Uint8Array(await crypto.subtle.encrypt({ name: "AES-GCM", iv: ctrNonce(n) }, sk, b));
        d.bufferedAmount -= b.length;
        if (d.readyState === "open") port.out(box);
      }).catch(() => d.close());
    },
    close() {
      if (d.readyState === "closed") return;
      d.readyState = "closed";
      port.shut();
      d.onclose?.();
    },
  };
  const dec = new TextDecoder();
  port.listen((box) => {
    const n = rctr++;
    rq = rq.then(async () => {
      const b = await crypto.subtle.decrypt({ name: "AES-GCM", iv: ctrNonce(n) }, rk, box);
      d.onmessage?.({ data: dec.decode(b) });
    }).catch(() => d.close()); // tampered or replayed: the link is over
  }, () => d.close());
  return d;
}

// ---------- 5d. over Bluetooth, in the Android app (0.2) ----------
// When no network and no relay reach the Agent, the app opens an RFCOMM
// stream to the laptop (paired once in Android's settings) and the page runs
// the same handshake and boxes over it. A browser cannot; the app can.
const BT = window.WaymarkAndroid && typeof window.WaymarkAndroid.btOpen === "function" ? window.WaymarkAndroid : null;
const btPorts = new Map();
window.wmBT = (id, ev, data) => {
  const p = btPorts.get(id);
  if (!p) return;
  if (ev === "open") p.opened?.(true);
  else if (ev === "data") p.take(unb64(data));
  else if (ev === "close") { btPorts.delete(id); p.opened?.(false); p.end(); }
};

async function btLink() {
  if (!BT || !R?.bt) return null;
  let ok = false;
  try { ok = BT.btSupported(); } catch {}
  if (!ok) return null;
  const id = BT.btOpen(R.bt);
  if (!id) return null;
  const port = msgPort();
  btPorts.set(id, port);
  port.out = (b) => { try { BT.btSend(id, b64(b)); } catch {} };
  port.shut = () => { btPorts.delete(id); try { BT.btClose(id); } catch {} };
  const opened = await Promise.race([new Promise((res) => (port.opened = res)), sleep(20000).then(() => false)]);
  port.opened = null;
  if (!opened) { port.shut(); return null; }
  return boxLink(port, "bluetooth");
}

// btLoop tries Bluetooth while the page is coming back, after the network
// and the relay had their chance: it is the slowest way, and the last.
async function btLoop() {
  if (!BT || !R?.bt) return;
  await sleep(10000);
  while (phase === "live" && linking) {
    const d = await btLink().catch(() => null);
    if (d && phase === "live" && linking) {
      takeBoxed(d);
      return;
    }
    if (d) d.close();
    await sleep(10000);
  }
}

// takeBoxed moves the page onto a relay or Bluetooth link.
function takeBoxed(d) {
  kick?.();
  closePC();
  dc = d;
  wire({}, d, []);
  path = d.kind;
  linkUp();
  upgradeLoop(d);
}

// relayLoop tries the relay while the page is coming back, every few
// seconds after the first direct tries. The first way that works wins.
async function relayLoop() {
  if (!relayCfg()) return;
  await sleep(4000); // the network may simply be back
  while (phase === "live" && linking) {
    const d = await relayLink().catch(() => null);
    if (d && phase === "live" && linking) {
      takeBoxed(d);
      return;
    }
    if (d) d.close();
    await sleep(5000);
  }
}

// upgradeLoop tries the direct way every 20 s while the page is on the
// relay. When it opens, the page moves to it and closes the relay link; the
// Agent then takes the direct link it kept.
async function upgradeLoop(d) {
  while (phase === "live" && dc === d && d.readyState === "open") {
    await sleep(20000);
    if (phase !== "live" || dc !== d || linking) return;
    const r = await directLink().catch(() => null);
    if (!r) continue;
    if (dc !== d || phase !== "live") { try { r.p.close(); } catch {} return; }
    pc = r.p;
    dc = r.d;
    myFp = r.fp;
    wire(r.p, r.d, r.backlog);
    d.onclose = null;
    d.close();
    path = "";
    linkUp();
    return;
  }
}

// directLink is one quiet try at the direct way, for upgradeLoop: no return
// code, nothing on screen.
async function directLink() {
  if (!R) return null;
  const key = unb64u(R.rk), afp = unb64u(R.fp);
  const n = await newPC(key, afp);
  const p = n.pc, d = n.dc;
  const opened = new Promise((res) => {
    d.onopen = () => res(true);
    d.onclose = () => res(false);
    p.onconnectionstatechange = () => p.connectionState === "failed" && res(false);
  });
  for (const ip of R.ips) {
    try { await p.addIceCandidate({ candidate: `candidate:1 1 udp 2130706431 ${ip} ${R.port} typ host`, sdpMid: "0", sdpMLineIndex: 0 }); } catch {}
  }
  if (!(await Promise.race([opened, sleep(8000).then(() => false)]))) { p.close(); return null; }
  const buf = [];
  let wake = () => {};
  d.onmessage = (ev) => { buf.push(ev.data); wake(); };
  const mac = await hmac(key, enc.encode("wm-b-resume"), n.fp, afp);
  try { d.send(JSON.stringify({ t: "resume", v: VERSION, id: R.id, fp: b64u(n.fp), mac: b64u(mac) })); } catch { p.close(); return null; }
  await Promise.race([new Promise((res) => { wake = res; if (buf.length) res(); }), sleep(8000)]);
  let m = null;
  try { m = JSON.parse(buf[0]); } catch {}
  const want = await hmac(key, enc.encode("wm-b-resumed"), n.fp, afp);
  if (m?.t !== "resumed" || !m.mac || !eq(unb64u(m.mac), want)) { p.close(); return null; }
  return { p, d, fp: n.fp, backlog: buf.slice(1) };
}

async function keepAwake() {
  try { window.WaymarkAndroid?.keepAwake(phase === "live"); } catch {}
  try { if (phase === "live" && "wakeLock" in navigator) wakeLock = await navigator.wakeLock.request("screen"); } catch {}
}

// call sends one command. The answer is the raw message: t is "ok" or
// "error". A presentation command carries a sequence number so the Agent
// drops an old one that arrives late.
function call(cmd, args, timeout = 15000, stream) {
  return new Promise((resolve) => {
    // While the link is coming back, a slide command is refused at once
    // rather than sent late.
    if (linking || (/^(pres|control)\./.test(cmd) && Date.now() - lastSeen > 3000)) { resolve({ t: "error", code: "WAIT" }); return; }
    if (!dc || dc.readyState !== "open") { resolve({ t: "error", code: "LINK" }); return; }
    const id = rid();
    const m = { v: VERSION, t: "cmd", id, cmd };
    if (args !== undefined && args !== null) m.args = args;
    // Full control commands are numbered too, so a late batch of input is
    // dropped; they are never sent again on a new link.
    if (cmd.startsWith("pres.") || cmd.startsWith("remote.")) m.seq = ++seq;
    const timer = setTimeout(() => { if (pending.delete(id)) resolve({ t: "error", code: "LINK" }); }, timeout);
    pending.set(id, { resolve, stream, timer });
    try { send(m); } catch { pending.delete(id); clearTimeout(timer); resolve({ t: "error", code: "LINK" }); }
  });
}

const isHolder = () => !!(agent?.state?.holder && agent.state.holder.id === agent.id);

function renderTop() {
  if (phase !== "live") { $("topStatus").innerHTML = ""; return; }
  const via = path ? ` · ${esc(T("pathNote", T("path_" + (["wired", "wifi", "cell", "relay", "bluetooth"].includes(path) ? path : "other"))))}` : "";
  $("topStatus").innerHTML = linking
    ? `<span class="status wait">${esc(T("w_back"))}</span>`
    : Date.now() - lastSeen > 3000
      ? `<span class="status wait">${esc(T("w_lost"))}</span>`
      : `<span class="status ok">${esc(T("online"))} · <span class="num">${latency < 1 ? "<1" : latency} ms</span>${via}</span>`;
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

function renderLive() {
  if (!agent || phase !== "live") return;
  const s = agent.state || {};
  $("pName").textContent = s.device || "Agent";
  $("pInfo").innerHTML = esc(T("role_" + agent.role)) + (s.holder ? ` · ${esc(T("controlBy", s.holder.name))}` : "");
  const canPres = agent.role !== "secretariat";
  const holder = isHolder();
  $("btnTake").hidden = !canPres || holder;
  $("btnRelease").hidden = !canPres || !holder;
  $("tabPres").hidden = !canPres;
  $("tabScreen").hidden = !canPres;
  if (!canPres && (!$("panePres").hidden || !$("paneScreen").hidden)) tab("files");
  $("cFile").textContent = s.file ? s.file : T("noFile");
  $("cStatus").innerHTML = statusBadge(s.status) + appText(s);
  $("cSlide").textContent = updateMedia(s, holder) || slideText(s);
  $("bCheck").hidden = !s.file;
  // A newer version of the open file arrived (Β4): one tap opens it.
  $("cNewer").hidden = !s.fileNewer;
  $("cNewerName").textContent = s.fileNewer ? s.fileNewer.split("/").pop() : "";
  $("bOpenNewer").disabled = !holder;
  document.querySelectorAll("#panePres .pad button").forEach((b) => (b.disabled = !holder));
  $("bBlack").textContent = s.status === "black" ? T("unblack") : T("black");
  updatePreview(s, canPres);
  liveState(agent.id || "agent", s);
  updateLaser(s, holder);
  updateProg(s, agent.role, holder);
  renderTop();
  if (!$("paneFiles").hidden) renderFiles();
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

let cmdTimer = null;
function cmdMsg(text) {
  $("cmdMsg").textContent = text || "";
  $("cmdMsg").hidden = !text;
  clearTimeout(cmdTimer);
  if (text) cmdTimer = setTimeout(() => ($("cmdMsg").hidden = true), 8000);
}
const errMsg = (r) => (r.code === "WAIT" ? T("w_waitLink") : errText(r.code, r.err));
function handle(r) {
  cmdMsg(r.t === "error" ? errMsg(r) : "");
  return r;
}
let fileTimer = null;
function fileResult(r) {
  const m = $("fileMsg");
  if (r.t === "error") {
    m.textContent = errMsg(r);
    m.hidden = false;
    clearTimeout(fileTimer);
    fileTimer = setTimeout(() => (m.hidden = true), 8000);
  }
  return r;
}

let wired = false;
function wireLive() {
  if (wired) return;
  wired = true;
  $("btnTake").onclick = async () => { handle(await call("control.take")); };
  $("btnRelease").onclick = async () => { handle(await call("control.release")); };
  $("tabPres").onclick = () => tab("pres");
  $("tabFiles").onclick = () => { tab("files"); loadFiles(); };
  $("tabScreen").onclick = () => tab("screen");
  $("tabProg").onclick = () => { tab("prog"); loadProg(); };
  initProg(async (c, args) => {
    const r = await call(c, args, c === "pres.speaker" ? 30000 : 10000);
    return r.t === "ok" ? { data: r.data } : { code: r.code, err: r.err };
  }, errMsg);
  // Full control (0.3): the live picture with mouse, keyboard and touch.
  const liveCall = async (c, args, timeout) => {
    if (phase !== "live" || !dc) return { code: "LINK" };
    const r = await call(c, args, timeout || 15000);
    return r.t === "ok" ? { data: r.data } : { code: r.code, err: r.err };
  };
  initLive({
    call: liveCall,
    errText: errMsg,
    mayAsk: () => phase === "live" && agent?.role !== "secretariat",
    holder: isHolder,
    take: () => liveCall("control.take"),
  });
  initScreen(async (a) => {
    if (phase !== "live" || !dc) return { code: "LINK" };
    const r = await call("screen.shot", a, 15000);
    return r.t === "ok" ? r.data : { code: r.code, err: r.err };
  }, errMsg);
  const cmd = (c, args) => async () => handle(await call(c, args));
  initTimer();
  initPreview(async (n) => {
    const r = await call("slide.preview", { slide: n }, 20000);
    return r.t === "ok" ? r.data : { code: r.code };
  });
  // Presentation check (0.2): every role sees it, the secretariat cannot fix.
  initCheck(async (c, args) => {
    const r = await call(c, args, 65000);
    return r.t === "ok" ? { data: r.data } : { code: r.code, err: r.err };
  }, () => agent?.role !== "secretariat", (path) => openPres(path), errMsg);
  $("bCheck").onclick = () => agent?.state?.file && runCheck(agent.state.file);
  $("bOpenNewer").onclick = async () => agent.state?.fileNewer && handle(await call("pres.open", { path: agent.state.fileNewer }));
  initMedia((a) => cmd("pres.media", a)());
  initMessages(async (text) => {
    const r = await call("msg.send", { text }, 8000);
    return r.t === "ok" ? {} : { code: r.code, err: r.err };
  });
  initLaser(async (p) => {
    const r = await call("pres.pointer", p, 3000);
    return r.t === "ok" ? {} : { code: r.code, err: r.err };
  });
  $("bPrev").onclick = cmd("pres.prev");
  $("bNext").onclick = cmd("pres.next");
  $("bStart").onclick = cmd("pres.start");
  $("bEnd").onclick = cmd("pres.end");
  $("bClose").onclick = cmd("pres.close");
  $("bBlack").onclick = async () => handle(await call("pres.black", { on: agent.state?.status !== "black" }));
  $("bGoto").onclick = async () => {
    const n = parseInt($("gotoNum").value, 10);
    if (n > 0) handle(await call("pres.goto", { slide: n }));
  };
  $("gotoNum").addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); $("bGoto").click(); } });
  // Clicker keys on a laptop browser: arrows, PageUp/PageDown, B, Esc, F5.
  document.addEventListener("keydown", (e) => {
    if (phase !== "live" || liveActive() && !$("paneScreen").hidden || !$("paneFiles").hidden || e.target.matches("input,select,textarea") || document.querySelector("dialog[open]")) return;
    const map = { ArrowRight: "pres.next", PageDown: "pres.next", " ": "pres.next", ArrowLeft: "pres.prev", PageUp: "pres.prev", Escape: "pres.end", F5: "pres.start" };
    if (e.key === " " && agent?.state?.kind === "video") { e.preventDefault(); cmd("pres.media", { act: "toggle" })(); }
    else if (map[e.key]) { e.preventDefault(); cmd(map[e.key])(); }
    else if (e.key === "b" || e.key === "B" || e.key === ".") { e.preventDefault(); $("bBlack").click(); }
  });
  $("fUpload").onchange = (e) => { uploadList([...e.target.files].map((f) => ({ file: f, rel: f.name }))); e.target.value = ""; };
  $("fUploadDir").onchange = (e) => { uploadList([...e.target.files].map((f) => ({ file: f, rel: f.webkitRelativePath || f.name }))); e.target.value = ""; };
  if (!("webkitdirectory" in document.createElement("input")) || /Android|iPhone|iPad/.test(navigator.userAgent)) $("fUploadDirBtn").hidden = true;
  $("fRefresh").onclick = loadFiles;
  $("fMkdir").onclick = async () => {
    const n = await ask(T("mkdirName"), "");
    if (n) { fileResult(await call("file.mkdir", { path: join(curDir, n) })); loadFiles(); }
  };
  const dz = $("dropZone");
  dz.addEventListener("dragover", (e) => { e.preventDefault(); dz.classList.add("over"); });
  dz.addEventListener("dragleave", () => dz.classList.remove("over"));
  dz.addEventListener("drop", (e) => {
    e.preventDefault();
    dz.classList.remove("over");
    uploadList([...e.dataTransfer.files].map((f) => ({ file: f, rel: f.name })));
  });
  if (/Android|iPhone|iPad/.test(navigator.userAgent)) dz.hidden = true;
  $("cFiles").addEventListener("click", onFileAction);
  $("btnBye").onclick = () => { forgetR(); try { send({ v: VERSION, t: "bye" }); } catch {} setTimeout(() => ended("w_ended"), 150); };
  $("btnBack").onclick = () => kick && kick();
  $("btnForget").onclick = () => { forgetR(); ended("w_ended"); restart(); };
}

function ask(text, value) {
  return new Promise((resolve) => {
    const d = $("askDlg"), inp = $("askInput");
    $("askText").textContent = text;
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

// ---------- files ----------
let files = [], curDir = "";
const join = (a, b) => (a ? a + "/" + b : b);
const ICON_DIR = `<svg class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg>`;
const ICON_FILE = `<svg class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M14 3H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9z"/><path d="M14 3v6h6"/></svg>`;

function fmtSize(n) {
  if (n == null) return "";
  if (n < 1024) return n + " B";
  if (n < 1048576) return (n / 1024).toFixed(0) + " KB";
  if (n < 1073741824) return (n / 1048576).toFixed(1) + " MB";
  return (n / 1073741824).toFixed(2) + " GB";
}

async function loadFiles() {
  const r = await call("file.list");
  if (r.t === "error") { fileResult(r); return; }
  files = r.data || [];
  renderFiles();
}

function renderFiles() {
  const inDir = files.filter((e) => (e.path.includes("/") ? e.path.slice(0, e.path.lastIndexOf("/")) : "") === curDir);
  $("curDir").textContent = "/" + curDir;
  const locale = lang() === "el" ? "el-GR" : "en-GB";
  const rows = inDir.map((e) => {
    const name = e.path.split("/").pop();
    // Agent Lite (a browser) shows PDFs, pictures and mp4/webm; it cannot check them.
    const lite = agent?.state?.os === "browser";
    const openable = lite ? LITE_OPENABLE.test(name) : OPENABLE.test(name);
    return `<tr data-path="${esc(e.path)}" data-dir="${e.dir ? 1 : 0}"${e.newer ? ' class="older"' : ""}>
      <td><span class="fname">${e.dir ? ICON_DIR : ICON_FILE}<span>${e.dir ? `<a href="#" data-act="cd">${esc(name)}</a>` : esc(name)}</span>${checkTag(e)}${e.open ? `<span class="open-tag">${esc(T("inUse"))}</span>` : ""}${e.latest ? `<span class="ver new">${esc(T("verNew"))}</span>` : ""}${e.newer ? `<span class="ver old">${esc(T("verOld"))}</span>` : ""}</span></td>
      <td class="small muted num">${e.dir ? "" : fmtSize(e.size)}</td>
      <td class="small muted num">${new Date(e.mtime * 1000).toLocaleString(locale, { hour12: false, dateStyle: "short", timeStyle: "short" })}</td>
      <td class="act">
        ${!e.dir && openable && agent.role !== "secretariat" ? `<button class="btn ghost small" type="button" data-act="open">${esc(T("openPres"))}</button>` : ""}
        ${e.dir && agent.role !== "secretariat" ? `<button class="btn ghost small" type="button" data-act="open">${esc(T("openShow"))}</button>` : ""}
        ${e.dir ? "" : `<button class="btn ghost small" type="button" data-act="get" title="${esc(T("download"))}" aria-label="${esc(T("download"))}">↓</button>`}
        <details class="more"><summary class="btn ghost small" title="${esc(T("more"))}" aria-label="${esc(T("more"))}">⋯</summary>
          <div class="menu">
            ${!lite && (e.dir || openable) ? `<button class="btn ghost" type="button" data-act="check">✓ ${esc(T("checkBtn"))}</button>` : ""}
            <button class="btn ghost" type="button" data-act="ren">✎ ${esc(T("rename"))}</button>
            <button class="btn ghost" type="button" data-act="del">🗑 ${esc(T("delete"))}</button>
          </div></details></td></tr>`;
  });
  const up = curDir ? `<tr><td colspan="4"><button class="btn ghost small" type="button" data-act="up">↑ ${esc(T("up"))}</button></td></tr>` : "";
  $("cFiles").innerHTML = up + (rows.join("") || `<tr><td class="muted">${esc(T("emptyFolder"))}</td></tr>`);
}

async function openPres(path) {
  if (!isHolder()) { const r = await call("control.take"); if (r.t === "error") return fileResult(r); }
  const r = await call("pres.open", { path });
  if (fileResult(r).t !== "error") tab("pres");
}

async function onFileAction(e) {
  const el = e.target.closest("[data-act]");
  if (!el) return;
  e.preventDefault();
  el.closest("details.more")?.removeAttribute("open");
  if (el.dataset.act === "up") { curDir = curDir.includes("/") ? curDir.slice(0, curDir.lastIndexOf("/")) : ""; renderFiles(); return; }
  const tr = el.closest("tr");
  const path = tr.dataset.path;
  switch (el.dataset.act) {
    case "cd": curDir = path; renderFiles(); return;
    case "open": return openPres(path);
    case "check": return runCheck(path);
    case "get": return download(path);
    case "ren": {
      const old = path.split("/").pop();
      const n = await ask(T("renameTo"), old);
      if (n && n !== old) { fileResult(await call("file.rename", { from: path, to: join(curDir, n) })); loadFiles(); }
      return;
    }
    case "del":
      if (await ask(T("deleteConfirm", path.split("/").pop()))) { fileResult(await call("file.delete", { path })); loadFiles(); }
  }
}

// Uploads go one file at a time, chunks pipelined a few deep. The Agent
// checks the SHA-256 at the end, so the whole file is hashed first.
async function uploadList(list) {
  for (const it of list) {
    const ok = await upload(it.file, join(curDir, it.rel.replace(/\\/g, "/")));
    if (!ok) break;
  }
  loadFiles();
}

async function upload(file, rel) {
  const pr = progress(true, rel, file.size);
  const h = new Sha256();
  for (let off = 0; off < file.size; off += 4 << 20) {
    h.update(new Uint8Array(await file.slice(off, off + (4 << 20)).arrayBuffer()));
  }
  const sum = h.hex();
  const r = await call("file.offer", { path: rel, size: file.size, sha256: sum });
  if (r.t === "error") { pr.fail(errMsg(r)); return false; }
  const { id, offset } = r.data;
  let off = offset || 0;
  const inflight = [];
  let failed = null;
  while (off < file.size && !failed) {
    const data = new Uint8Array(await file.slice(off, off + CHUNK).arrayBuffer());
    const at = off;
    off += data.length;
    inflight.push(call("file.chunk", { id, offset: at, data: b64(data) }).then((c) => {
      if (c.t === "error") failed = c;
      else pr.set(at + data.length);
    }));
    if (inflight.length >= 8) await inflight.shift();
  }
  await Promise.all(inflight);
  if (failed) { pr.fail(errMsg(failed)); return false; }
  const d = await call("file.done", { id });
  if (d.t === "error") { pr.fail(errMsg(d)); return false; }
  pr.ok();
  return true;
}

async function download(path) {
  const name = path.split("/").pop();
  const parts = [];
  const h = new Sha256();
  let size = 0, sha = "", got = 0, pr = null;
  const done = new Promise((resolve) => {
    let finish = null;
    const first = call("file.get", { path, offset: 0 }, 30000, (d) => {
      if (d.error) { resolve(d.error); return; }
      const b = unb64(d.data || "");
      parts.push(b);
      h.update(b);
      got += b.length;
      if (pr) pr.set(got);
      if (d.last) finish && finish();
    });
    first.then((r) => {
      if (r.t === "error") { resolve(r); return; }
      size = r.data.size;
      sha = r.data.sha256;
      pr = progress(false, path, size);
      finish = () => {
        const p = pending.get(r.id);
        if (p) { clearTimeout(p.timer); pending.delete(r.id); }
        resolve(r);
      };
      if (size === 0) finish();
      // The reply stays pending for the data; renew its timeout as chunks come.
      const p = pending.get(r.id);
      if (p) {
        const watch = () => {
          clearTimeout(p.timer);
          const last = got;
          p.timer = setTimeout(() => {
            if (got === last && pending.delete(r.id)) resolve({ t: "error", code: "LINK" });
            else if (pending.has(r.id)) watch();
          }, 15000);
        };
        watch();
      }
    });
  });
  const r = await done;
  if (r.t === "error") { (pr || progress(false, path, 0)).fail(errMsg(r)); return; }
  if (h.hex() !== sha) { pr.fail(errText("HASH_MISMATCH")); return; }
  pr.ok();
  const bridge = window.WaymarkAndroid;
  if (bridge) {
    // The Android app cannot save blob: links; it writes to Downloads.
    const id = bridge.begin(name);
    let ok = id > 0;
    for (const b of parts) if (ok) ok = bridge.append(id, b64(b));
    if (id > 0) ok = bridge.finish(id) && ok;
    if (!ok) pr.fail(errText("IO", name));
    return;
  }
  const url = URL.createObjectURL(new Blob(parts));
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  document.body.append(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 60000);
}

function progress(up, path, total) {
  const el = document.createElement("div");
  el.className = "small";
  el.innerHTML = `<div class="row" style="justify-content:space-between"><span>${up ? "↑" : "↓"} ${esc(path)}</span><span class="st num">0%</span></div><div class="bar"><i></i></div>`;
  $("progress").prepend(el);
  const st = el.querySelector(".st"), bar = el.querySelector(".bar > i");
  const remove = (ms) => setTimeout(() => el.remove(), ms);
  return {
    set(n) { const p = total ? Math.floor((n / total) * 100) : 100; st.textContent = p + "%"; bar.style.width = p + "%"; },
    ok() { bar.style.width = "100%"; st.className = "status ok"; st.textContent = T("hashOk"); remove(4000); },
    fail(t) { st.className = "status err"; st.textContent = t || ""; remove(15000); },
  };
}

// ---------- 6. end ----------
function ended(key, detail) {
  if (phase === "ended") return;
  phase = "ended";
  liveState("", null);
  clearMessages();
  clearProg();
  linking = false;
  kick && kick();
  clearInterval(pinger);
  clearTimeout(openTimer);
  failPending();
  try { wakeLock && wakeLock.release(); } catch {}
  try { window.WaymarkAndroid?.keepAwake(false); } catch {}
  closePC();
  A = null;
  path = "";
  $("topStatus").innerHTML = "";
  $("endTitle").textContent = key ? T(key) : detail || T("w_ended");
  show("sEnd");
}

function restart() {
  phase = "pair";
  acked = false;
  agent = null;
  closePC();
  $("btnConnect").disabled = true;
  msg("codeMsg", "");
  show("sStart");
}

// ---------- Bluetooth clicker (Android app only, Proposal 14) ----------
// The phone becomes a Bluetooth keyboard: Page Down / Page Up work in every
// presentation program, so no Agent is involved and nothing goes over the
// network.
const droid = () => window.WaymarkAndroid;
function clickerSupported() {
  try { return !!droid()?.clickerSupported?.(); } catch { return false; }
}
function clickerHosts() {
  let list = [];
  try { list = JSON.parse(droid().clickerHosts()); } catch {}
  const sel = $("clHost");
  const keep = sel.value;
  sel.textContent = "";
  for (const h of list) {
    const o = document.createElement("option");
    o.value = h.a;
    o.textContent = h.n || h.a;
    sel.append(o);
  }
  if (!list.length) {
    const o = document.createElement("option");
    o.textContent = T("c_noHosts");
    o.disabled = true;
    sel.append(o);
  } else if (list.some((h) => h.a === keep)) sel.value = keep;
  else if (store.get("clicker")) sel.value = store.get("clicker");
  return list.length;
}
let clickerState = "off";
window.wmClicker = (json) => {
  let s;
  try { s = JSON.parse(json); } catch { return; }
  clickerState = s.state;
  const bad = ["unsupported", "btoff", "denied"].includes(s.state);
  msg("clState", T("c_st_" + s.state, s.host || ""), s.state === "connected" ? "ok" : bad ? "err" : "info");
  $("clPad").hidden = s.state !== "connected";
  $("clSetup").hidden = s.state === "connected" || s.state === "unsupported";
  const n = s.state === "ready" ? clickerHosts() : 0;
  $("clConnect").disabled = s.state !== "ready" || !n;
  try { droid()?.keepAwake(s.state === "connected"); } catch {}
};
function openClicker() {
  show("sClicker");
  msg("clState", T("c_st_starting"), "info");
  clickerHosts();
  droid().clickerStart();
}
function initClicker() {
  if (!clickerSupported()) return;
  $("clickerCard").hidden = false;
  $("btnClicker").onclick = openClicker;
  $("clConnect").onclick = () => {
    store.set("clicker", $("clHost").value);
    droid().clickerConnect($("clHost").value);
  };
  $("clVisible").onclick = () => droid().clickerVisible();
  const key = (k) => () => droid().clickerKey(k);
  $("clNext").onclick = key("next");
  $("clPrev").onclick = key("prev");
  $("clBlack").onclick = key("black");
  $("clStart").onclick = key("start");
  $("clEnd").onclick = key("end");
  $("clBack").onclick = () => { droid().clickerStop(); show("sStart"); };
  // Back from Android's Bluetooth settings: the list may have a new computer.
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible" && clickerState === "ready") window.wmClicker(JSON.stringify({ state: "ready" }));
  });
}

// ---------- boot ----------
function boot() {
  initChrome();
  initClicker();
  $("btnScan").onclick = () => scan().catch((e) => msg("startMsg", e.message));
  $("btnPaste").onclick = () => takeQR($("pasteBox").value);
  $("btnSetup").onclick = () => prepare().catch((e) => msg("codeMsg", e.message));
  $("btnIP").onclick = async () => { myIP = $("ipInput").value.trim(); await showCode(); };
  $("btnConnect").onclick = () => connect().catch((e) => msg("codeMsg", e.message));
  $("btnAgain").onclick = restart;
  setInterval(() => phase === "live" && renderTop(), 1000);
  document.addEventListener("visibilitychange", () => document.visibilityState === "visible" && keepAwake());
  // Back on a network: try now rather than at the next turn.
  window.addEventListener("online", () => kick && kick());
  R = loadR();
  if (location.hash.includes("WM1.")) takeQR(location.hash.slice(1));
  else if (R) {
    // A reload or a new visit within the resume time: straight back in.
    myName = R.name || defaultName();
    agent = { id: R.id, role: R.role, state: null };
    phase = "live";
    enterLive();
    renderLive();
    relink();
  } else show("sStart");
}

boot();
