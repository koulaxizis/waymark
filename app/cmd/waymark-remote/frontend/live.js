// Full control, Controller side (0.3, Proposal 19): the live picture of the
// Agent's screen and the mouse, keyboard and touch input sent to it.
//
// Shared by the desktop app and the browser Controller (scripts/sync-web.sh
// copies it). The page gives a call function and tells us the Agent's state;
// everything else lives here.
//
// The picture is pulled: each remote.frame names the last picture drawn
// (base) and the Agent answers with the tiles that changed since, or a key
// frame. Input goes in small batches, moves merged, at most one batch in
// flight, so a slow link drops pointer moves rather than queueing them.

import { T } from "./i18n.js";
import { showScreen } from "./stage.js";

const $ = (id) => document.getElementById(id);

// The key names the Agent knows (internal/remote/keys.go; a Go test keeps
// the two lists equal). Anything else is never sent.
const KEYS = new Set("KeyA KeyB KeyC KeyD KeyE KeyF KeyG KeyH KeyI KeyJ KeyK KeyL KeyM KeyN KeyO KeyP KeyQ KeyR KeyS KeyT KeyU KeyV KeyW KeyX KeyY KeyZ Digit0 Digit1 Digit2 Digit3 Digit4 Digit5 Digit6 Digit7 Digit8 Digit9 F1 F2 F3 F4 F5 F6 F7 F8 F9 F10 F11 F12 Enter Escape Backspace Tab Space Minus Equal BracketLeft BracketRight Backslash Semicolon Quote Backquote Comma Period Slash IntlBackslash CapsLock ShiftLeft ShiftRight ControlLeft ControlRight AltLeft AltRight MetaLeft MetaRight ArrowUp ArrowDown ArrowLeft ArrowRight Home End PageUp PageDown Insert Delete ContextMenu PrintScreen ScrollLock Pause NumLock Numpad0 Numpad1 Numpad2 Numpad3 Numpad4 Numpad5 Numpad6 Numpad7 Numpad8 Numpad9 NumpadMultiply NumpadAdd NumpadSubtract NumpadDecimal NumpadDivide NumpadEnter AudioVolumeUp AudioVolumeDown AudioVolumeMute MediaPlayPause".split(" "));
const MAX_EVENTS = 64, MAX_TEXT = 256, FLUSH_MS = 33;

let callFn = null;            // (cmd, args, timeout) => Promise<{data} | {code, err}>
let errFn = (r) => r.code;
let canAsk = () => false;     // the Controller's role may ask
let isHolder = () => false;
let takeFn = null;            // takes the control key, => {code} on failure

let key = "";                 // which Agent the state is from
let grant = null;             // the Agent's answer: { by, mode, since, limit }
let asking = false, loop = 0, base = 0, display = 0;
let queue = [], inFlight = false, flushTimer = null;
const down = new Set();       // keys we pressed and have not let go
const buttons = new Set();
let shiftSent = false;
let cx = 0.5, cy = 0.5;       // where we think the pointer is (0..1)
let paused = false;
let startedAt = 0;
let clipOk = false;           // the presenter shares the clipboard too (idea 22)
let clipBusy = false;
const CLIP_MAX = 64 << 10;    // bytes of UTF-8, as proto.ClipMaxBytes

export function initLive({ call, errText, mayAsk, holder, take }) {
  callFn = call;
  if (errText) errFn = errText;
  if (mayAsk) canAsk = mayAsk;
  if (holder) isHolder = holder;
  takeFn = take;
  const cv = $("liveCanvas");
  $("btnLive").onclick = ask;
  $("btnLiveEnd").onclick = () => end(true);
  $("btnLiveFull").onclick = () => {
    const w = $("liveWrap");
    if (document.fullscreenElement) document.exitFullscreen?.();
    else (w.requestFullscreen || w.webkitRequestFullscreen)?.call(w);
    cv.focus();
  };
  const touchDefault = matchMedia("(pointer: coarse)").matches;
  $("liveTrackpad").checked = touchDefault;
  $("liveKeys").addEventListener("click", (e) => {
    const b = e.target.closest("button[data-k]");
    if (!b) return;
    combo(b.dataset.k.split("+"));
    cv.focus({ preventScroll: true });
  });
  $("liveTextSend").onclick = sendTextBox;
  $("liveText").addEventListener("keydown", (e) => {
    e.stopPropagation();
    if (e.key === "Enter") { e.preventDefault(); sendTextBox(); }
  });
  $("liveClipSend").onclick = clipSend;
  $("liveClipGet").onclick = clipGet;
  $("liveClipBox").addEventListener("keydown", (e) => e.stopPropagation());
  pointerInput(cv);
  keyInput(cv);
  document.addEventListener("visibilitychange", () => { if (document.hidden) releaseAll(); else if (grant) frames(); });
  window.addEventListener("blur", releaseAll);
}

// liveState: the page got a new state of Agent id (s is proto.State, or
// null when the Agent is gone).
export function liveState(id, s) {
  if (id !== key) { if (grant || asking) end(false); key = id; }
  const st = $("liveStatus");
  const show = !!s && canAsk();
  $("btnLive").hidden = !show || !!grant || asking;
  $("btnLive").disabled = !s?.remoteOk;
  $("btnLive").title = s?.remoteOk ? "" : T("liveOff");
  clipOk = !!s?.clipOk;
  clipShow();
  // A state sent just before the grant may still say no one has control.
  if (grant && (!s || !s.remote) && performance.now() - startedAt > 3000) { stop("remote_ended_lost"); return; }
  if (!grant && !asking) {
    st.hidden = !(s && s.remote);
    if (s && s.remote) st.innerHTML = `<span class="status wait">${esc(T("liveOther", s.remote.by?.name || ""))}</span>`;
  }
}

// liveEvent: an event from the Agent.
export function liveEvent(ev) {
  if (ev?.kind === "remote.ended" && grant) stop("remote_ended_" + (ev.why || "lost"));
}

// liveShown: the Screen tab opened (true) or closed; the picture is pulled
// only while it shows. It returns true when the live view took the tab.
export function liveShown(on) {
  if (on && grant) frames();
  return !!grant;
}

// liveActive tells the page to keep its own key handling away.
export const liveActive = () => !!grant;

const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);

function status(cls, text) {
  const st = $("liveStatus");
  st.hidden = !text;
  st.innerHTML = text ? `<span class="status ${cls}">${esc(text)}</span>` : "";
}

async function ask() {
  if (asking || grant || !callFn) return;
  asking = true;
  $("btnLive").hidden = true;
  status("wait", T("liveAsking"));
  if (!isHolder() && takeFn) {
    const t = await takeFn();
    if (t && t.code) { asking = false; $("btnLive").hidden = false; status("err", errFn(t)); return; }
  }
  const r = await callFn("remote.ask", null, 45000);
  asking = false;
  if (r.code) {
    $("btnLive").hidden = false;
    status("err", r.code === "DENIED" ? T("liveDenied") : errFn(r));
    return;
  }
  start(r.data || {});
}

function start(g) {
  if (!grant) startedAt = performance.now();
  grant = g;
  base = 0;
  paused = false;
  $("liveWrap").hidden = false;
  $("liveTools").hidden = false;
  $("btnLiveEnd").hidden = false;
  $("btnLive").hidden = true;
  $("scrLiveHide").hidden = true;
  showScreen(false);
  const full = g.mode === "full";
  $("liveInput").hidden = !full;
  clipShow();
  let text = full ? T("liveFull") : T("liveView");
  if (g.limit === "PERMISSION_NEEDED") text += " · " + T("liveLimitMac");
  else if (g.limit) text += " · " + T("liveLimitInput");
  status("ok", text);
  if (full) $("liveCanvas").focus({ preventScroll: true });
  frames();
}

async function end(tell) {
  const had = !!grant;
  stop("");
  if (tell && had && callFn) await callFn("remote.end", null, 5000);
}

function stop(why) {
  releaseAll();
  grant = null;
  asking = false;
  loop++;
  queue = [];
  $("liveWrap").hidden = true;
  $("liveTools").hidden = true;
  $("btnLiveEnd").hidden = true;
  $("liveClipBox").value = "";
  $("liveClipBox").hidden = true;
  $("btnLive").hidden = !canAsk();
  $("scrLiveHide").hidden = false;
  if (!$("paneScreen").hidden) showScreen(true);
  if (document.fullscreenElement) document.exitFullscreen?.();
  status(why ? "wait" : "", why ? T(why) : "");
}

// ---------- the picture ----------

async function frames() {
  const me = ++loop;
  const cv = $("liveCanvas"), ctx = cv.getContext("2d");
  while (grant && me === loop && !document.hidden && !$("paneScreen").hidden) {
    const w = cv.parentElement.clientWidth || 960;
    const width = Math.min(1920, Math.round(w * (window.devicePixelRatio || 1)));
    const r = await callFn("remote.frame", { display, width, base }, 15000);
    if (me !== loop || !grant) return;
    if (r.code) {
      if (r.code === "NO_GRANT" || r.code === "NOT_HOLDER") { stop("remote_ended_lost"); return; }
      if (r.code !== "BUSY" && r.code !== "STALE") status("err", errFn(r));
      await sleep(r.code === "BUSY" || r.code === "STALE" ? 100 : 1000);
      continue;
    }
    const f = r.data;
    if (f.key || cv.width !== f.w || cv.height !== f.h) {
      if (cv.width !== f.w) cv.width = f.w;
      if (cv.height !== f.h) cv.height = f.h;
    }
    const imgs = await Promise.all((f.tiles || []).map((t) => decode(t.image).then((b) => [t, b], () => [t, null])));
    if (me !== loop) return;
    for (const [t, b] of imgs) {
      if (!b) continue;
      ctx.drawImage(b, t.x, t.y, t.w, t.h);
      b.close?.();
    }
    base = f.seq;
    if (f.mode && f.mode !== grant.mode) { grant.mode = f.mode; start(grant); return; }
    if (f.cx >= 0 && f.cy >= 0) {
      cx = f.cx; cy = f.cy;
      const d = $("liveDot");
      d.hidden = false;
      d.style.left = (f.cx * 100) + "%";
      d.style.top = (f.cy * 100) + "%";
    } else $("liveDot").hidden = true;
    if (f.paused !== paused) {
      paused = !!f.paused;
      $("livePaused").hidden = !paused;
    }
    displays(f.displays, f.display);
    $("liveInfo").textContent = `${f.w}×${f.h}`;
  }
}

function displays(n, cur) {
  const sel = $("liveDisplay");
  if (n > 1 && sel.options.length !== n) {
    sel.innerHTML = Array.from({ length: n }, (_, i) => `<option value="${i}">${esc(T("display", i + 1))}</option>`).join("");
    sel.onchange = () => { display = parseInt(sel.value, 10) || 0; base = 0; };
  }
  sel.value = String(cur);
  sel.hidden = !(n > 1);
}

function decode(b64) {
  const bin = atob(b64), u = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) u[i] = bin.charCodeAt(i);
  const blob = new Blob([u], { type: "image/jpeg" });
  if (window.createImageBitmap) return createImageBitmap(blob);
  return new Promise((res, rej) => {
    const im = new Image();
    const url = URL.createObjectURL(blob);
    im.onload = () => { URL.revokeObjectURL(url); res(im); };
    im.onerror = () => { URL.revokeObjectURL(url); rej(new Error("tile")); };
    im.src = url;
  });
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// ---------- input ----------

const full = () => grant && grant.mode === "full";

function push(ev) {
  if (!full()) return;
  const last = queue[queue.length - 1];
  if (ev.k === "move" && last && last.k === "move") queue[queue.length - 1] = ev;
  else if (ev.k === "text" && last && last.k === "text" && [...last.text].length + [...ev.text].length <= MAX_TEXT) last.text += ev.text;
  else if (ev.k === "wheel" && last && last.k === "wheel") {
    last.dx = Math.max(-20, Math.min(20, (last.dx || 0) + (ev.dx || 0)));
    last.dy = Math.max(-20, Math.min(20, (last.dy || 0) + (ev.dy || 0)));
  } else queue.push(ev);
  if (ev.k === "move") { if (!flushTimer) flushTimer = setTimeout(flush, FLUSH_MS); }
  else flush();
}

async function flush() {
  clearTimeout(flushTimer);
  flushTimer = null;
  if (inFlight || !queue.length || !grant) return;
  const events = queue.splice(0, MAX_EVENTS);
  inFlight = true;
  const r = await callFn("remote.input", { display, events }, 5000);
  inFlight = false;
  if (r.code === "NO_GRANT") { if (grant) { grant.mode = "view"; $("liveInput").hidden = true; clipShow(); status("ok", T("liveView")); } queue = []; return; }
  if (r.code === "PERMISSION_NEEDED") status("err", T("liveBlocked"));
  else if (r.code && r.code !== "BUSY") status("err", errFn(r));
  if (r.data && r.data.paused !== undefined && !!r.data.paused !== paused) {
    paused = !!r.data.paused;
    $("livePaused").hidden = !paused;
  }
  if (queue.length) flush();
}

function at(cv, e) {
  const b = cv.getBoundingClientRect();
  const x = Math.min(1, Math.max(0, (e.clientX - b.left) / Math.max(1, b.width)));
  const y = Math.min(1, Math.max(0, (e.clientY - b.top) / Math.max(1, b.height)));
  return [x, y];
}

function releaseAll() {
  for (const b of buttons) queue.push({ k: "up", b });
  for (const c of down) queue.push({ k: "key", code: c, down: false });
  if (shiftSent) queue.push({ k: "key", code: "ShiftLeft", down: false });
  buttons.clear();
  down.clear();
  shiftSent = false;
  if (grant && queue.length) flush();
}

// Mouse and pen point where they are; on touch the trackpad mode moves the
// pointer like a laptop's touchpad (tap clicks, two fingers right-click or
// scroll, hold then drag to drag), the other mode taps where the finger is.
function pointerInput(cv) {
  const touches = new Map();
  let tStart = 0, moved = 0, maxFingers = 0, holdTimer = null, dragging = false, lastScroll = null;
  cv.addEventListener("contextmenu", (e) => e.preventDefault());
  cv.addEventListener("pointerdown", (e) => {
    if (!full()) return;
    cv.focus({ preventScroll: true });
    if (e.pointerType !== "touch") {
      e.preventDefault();
      cv.setPointerCapture?.(e.pointerId);
      const [x, y] = at(cv, e);
      const b = e.button === 1 ? 1 : e.button === 2 ? 2 : 0;
      push({ k: "move", x, y });
      buttons.add(b);
      push({ k: "down", b });
      return;
    }
    e.preventDefault();
    touches.set(e.pointerId, { x: e.clientX, y: e.clientY });
    maxFingers = Math.max(maxFingers, touches.size);
    if (touches.size === 1) {
      tStart = performance.now(); moved = 0; maxFingers = 1; dragging = false;
      if (!$("liveTrackpad").checked) {
        const [x, y] = at(cv, e);
        push({ k: "move", x, y });
      }
      clearTimeout(holdTimer);
      holdTimer = setTimeout(() => {
        if (touches.size === 1 && moved < 8) { dragging = true; buttons.add(0); push({ k: "down", b: 0 }); navigator.vibrate?.(20); }
      }, 450);
    }
    if (touches.size === 2) { clearTimeout(holdTimer); lastScroll = centre(touches); }
  });
  cv.addEventListener("pointermove", (e) => {
    if (!full()) return;
    if (e.pointerType !== "touch") { const [x, y] = at(cv, e); push({ k: "move", x, y }); return; }
    const t = touches.get(e.pointerId);
    if (!t) return;
    e.preventDefault();
    const dx = e.clientX - t.x, dy = e.clientY - t.y;
    t.x = e.clientX; t.y = e.clientY;
    moved += Math.abs(dx) + Math.abs(dy);
    if (touches.size >= 2) {
      const c = centre(touches);
      if (lastScroll) {
        const sy = (c.y - lastScroll.y), sx = (c.x - lastScroll.x);
        if (Math.abs(sy) >= 24 || Math.abs(sx) >= 24) {
          push({ k: "wheel", dx: Math.round(-sx / 24), dy: Math.round(-sy / 24) });
          lastScroll = c;
        }
      }
      return;
    }
    if ($("liveTrackpad").checked) {
      const b = cv.getBoundingClientRect();
      const speed = 1.6;
      cx = Math.min(1, Math.max(0, cx + (dx * speed) / Math.max(1, b.width)));
      cy = Math.min(1, Math.max(0, cy + (dy * speed) / Math.max(1, b.height)));
      push({ k: "move", x: cx, y: cy });
    } else {
      const [x, y] = at(cv, e);
      push({ k: "move", x, y });
    }
  });
  const lift = (e) => {
    if (!full()) return;
    if (e.pointerType !== "touch") {
      const b = e.button === 1 ? 1 : e.button === 2 ? 2 : 0;
      if (buttons.delete(b)) push({ k: "up", b });
      return;
    }
    if (!touches.delete(e.pointerId)) return;
    e.preventDefault();
    if (touches.size) return;
    clearTimeout(holdTimer);
    if (dragging) { buttons.delete(0); push({ k: "up", b: 0 }); dragging = false; return; }
    const quick = performance.now() - tStart < 350 && moved < 12;
    if (quick && e.type === "pointerup") {
      const b = maxFingers >= 2 ? 2 : 0;
      push({ k: "down", b });
      push({ k: "up", b });
    }
    lastScroll = null;
  };
  cv.addEventListener("pointerup", lift);
  cv.addEventListener("pointercancel", lift);
  let acc = 0, accX = 0;
  cv.addEventListener("wheel", (e) => {
    if (!full()) return;
    e.preventDefault();
    const unit = e.deltaMode === 1 ? 3 : e.deltaMode === 2 ? 0.3 : 100;
    acc += e.deltaY / unit; accX += e.deltaX / unit;
    const dy = Math.trunc(acc), dx = Math.trunc(accX);
    if (dy || dx) { acc -= dy; accX -= dx; push({ k: "wheel", dx, dy }); }
  }, { passive: false });
}

function centre(m) {
  let x = 0, y = 0;
  for (const t of m.values()) { x += t.x; y += t.y; }
  return { x: x / m.size, y: y / m.size };
}

// Printable characters go as text, so the Agent types the same letter
// whatever its own keyboard layout (Greek included). Other keys and every
// shortcut go by their place on the keyboard. Shift alone is held back
// and pressed only around a key that needs it, or it would change the text.
function keyInput(cv) {
  cv.addEventListener("keydown", (e) => {
    if (!full()) return;
    e.stopPropagation();
    if (e.isComposing || e.keyCode === 229) return;
    const altGr = e.getModifierState?.("AltGraph");
    if (e.key && [...e.key].length === 1 && (altGr || (!e.ctrlKey && !e.altKey && !e.metaKey))) {
      e.preventDefault();
      if (shiftSent) { push({ k: "key", code: "ShiftLeft", down: false }); shiftSent = false; }
      push({ k: "text", text: e.key });
      return;
    }
    if (e.code === "ShiftLeft" || e.code === "ShiftRight") { e.preventDefault(); return; }
    if (!KEYS.has(e.code)) return;
    e.preventDefault();
    if (e.shiftKey && !shiftSent) { push({ k: "key", code: "ShiftLeft", down: true }); shiftSent = true; }
    down.add(e.code);
    push({ k: "key", code: e.code, down: true });
  });
  cv.addEventListener("keyup", (e) => {
    if (!full()) return;
    e.stopPropagation();
    if (e.code === "ShiftLeft" || e.code === "ShiftRight") {
      e.preventDefault();
      if (shiftSent) { push({ k: "key", code: "ShiftLeft", down: false }); shiftSent = false; }
      return;
    }
    if (down.delete(e.code)) { e.preventDefault(); push({ k: "key", code: e.code, down: false }); }
  });
  // Text typed with an input method (phones, Chinese, dictation).
  cv.addEventListener("compositionend", (e) => e.data && push({ k: "text", text: e.data.slice(0, MAX_TEXT) }));
  cv.addEventListener("blur", releaseAll);
}

// combo presses keys in order and lets go in reverse: the special keys bar.
function combo(codes) {
  const ok = codes.filter((c) => KEYS.has(c));
  if (ok.length !== codes.length) return;
  for (const c of ok) push({ k: "key", code: c, down: true });
  for (const c of ok.slice().reverse()) push({ k: "key", code: c, down: false });
}

function sendTextBox() {
  const inp = $("liveText");
  const v = inp.value.replace(/[\u0000-\u0008\u000b-\u001f\u007f]/g, "");
  if (!v) return;
  const chars = [...v];
  for (let i = 0; i < chars.length; i += MAX_TEXT) push({ k: "text", text: chars.slice(i, i + MAX_TEXT).join("") });
  inp.value = "";
}

// ---------- shared clipboard (Proposal 19, idea 22) ----------
//
// Text only, and only on a press: nothing is synced by itself. "Send my
// clipboard" puts this device's clipboard text on the presenter's laptop;
// "Copy theirs" brings the laptop's clipboard text here. Where the page may
// not touch the clipboard (some browsers, the phone app), the box below
// takes the text instead: paste into it and send, or copy from it.

function clipShow() {
  const on = !!grant && grant.mode === "full" && clipOk;
  $("liveClip").hidden = !on;
  if (!on) $("liveClipBox").hidden = true;
}

async function readLocal() {
  if (window.runtime?.ClipboardGetText) return await window.runtime.ClipboardGetText();
  if (navigator.clipboard?.readText) return await navigator.clipboard.readText();
  throw new Error("no clipboard");
}

async function writeLocal(text) {
  if (window.runtime?.ClipboardSetText) { if (await window.runtime.ClipboardSetText(text)) return; throw new Error("refused"); }
  if (navigator.clipboard?.writeText) return await navigator.clipboard.writeText(text);
  throw new Error("no clipboard");
}

const clipClean = (s) => String(s ?? "").replace(/[\u0000-\u0008\u000b\u000c\u000e-\u001f\u007f]/g, "");

async function clipSend() {
  if (clipBusy || !full() || !callFn) return;
  const box = $("liveClipBox");
  let text = "";
  if (!box.hidden && box.value) text = box.value;
  else {
    try { text = await readLocal(); } catch { text = ""; }
    if (!text) {
      box.hidden = false;
      box.value = "";
      box.focus();
      status("wait", T("clipPaste"));
      return;
    }
  }
  text = clipClean(text);
  if (!text) { status("err", T("clipEmpty")); return; }
  if (new TextEncoder().encode(text).length > CLIP_MAX) { status("err", T("e_TOO_BIG")); return; }
  clipBusy = true;
  const r = await callFn("remote.clip.set", { text }, 10000);
  clipBusy = false;
  if (r.code) { status("err", errFn(r)); return; }
  box.value = "";
  box.hidden = true;
  status("ok", T("clipSent", [...text].length));
  $("liveCanvas").focus({ preventScroll: true });
}

async function clipGet() {
  if (clipBusy || !full() || !callFn) return;
  clipBusy = true;
  const r = await callFn("remote.clip.get", null, 10000);
  clipBusy = false;
  if (r.code) { status("err", errFn(r)); return; }
  const text = r.data?.text || "";
  if (!text) { status("wait", T("clipNone")); return; }
  try {
    await writeLocal(text);
    $("liveClipBox").hidden = true;
    status("ok", T("clipGot", [...text].length));
  } catch {
    const box = $("liveClipBox");
    box.hidden = false;
    box.value = text;
    box.focus();
    box.select();
    status("wait", T("clipCopyHere"));
  }
}
