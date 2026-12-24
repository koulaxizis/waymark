// Built-in viewer, full screen on the projector. Three kinds (Proposal 17):
//   pdf    – pdf.js renders one page at a time, fitted to the screen;
//   images – the pictures of a folder, one by one, fitted to the screen;
//   video  – an .mp4 or .webm in a <video>, driven by play/pause/seek.
// The Agent drives it with commands; it reports n/N (and the video's time)
// back.
import * as pdfjs from "./vendor/pdfjs/pdf.min.mjs";

// Paths are taken from this module, so Agent Lite (remote/lite/) can load it too.
const here = (p) => new URL(p, import.meta.url).href;
pdfjs.GlobalWorkerOptions.workerSrc = here("./vendor/pdfjs/pdf.worker.min.mjs");

let kind = "pdf";
let doc = null;       // pdf.js document (pdf)
let imgs = 0;         // number of pictures (images)
let baseURL = "";     // the file, or the pictures as baseURL + "&i=N"
let urls = null;      // or the pictures one by one (Agent Lite: blob URLs)
let page = 1;
let showing = false;
let black = false;
let hooks = { report() {}, localEnd() {}, media() {} };
let renderTask = null;
let loading = null; // the open in progress
let queued = [];    // commands that came while the file was loading
let lastMedia = 0;  // when the video's time was last reported
const $ = (id) => document.getElementById(id);

export const isShowing = () => showing;

// pointer shows the laser dot from the Controller (Β3): x and y from 0 to 1
// across what is showing (the page, the picture or the video).
export function pointer(x, y, on) {
  const dot = el("vLaser", "div");
  dot.className = "laser";
  const shown = ["vCanvas", "vImg", "vVideo"].map((id) => $(id)).find((e) => e && !e.hidden);
  if (!on || !showing || black || !shown || !(x >= 0 && x <= 1 && y >= 0 && y <= 1)) { dot.hidden = true; return; }
  const r = shown.getBoundingClientRect();
  // A picture or video keeps its shape inside its box: find the drawn part.
  let w = r.width, h = r.height, l = r.left, t = r.top;
  const nw = shown.naturalWidth || shown.videoWidth, nh = shown.naturalHeight || shown.videoHeight;
  if (nw && nh) {
    const k = Math.min(r.width / nw, r.height / nh);
    w = nw * k; h = nh * k; l = r.left + (r.width - w) / 2; t = r.top + (r.height - h) / 2;
  }
  dot.style.left = (l + x * w) + "px";
  dot.style.top = (t + y * h) + "px";
  dot.hidden = false;
}

// el returns the element of the viewer with this id, made on first use, so a
// page that has only the PDF canvas (Agent Lite) works unchanged.
function el(id, tag) {
  let e = $(id);
  if (!e) {
    e = document.createElement(tag);
    e.id = id;
    e.hidden = true;
    e.style.maxWidth = "100vw";
    e.style.maxHeight = "100vh";
    e.style.objectFit = "contain";
    $("viewer").insertBefore(e, $("vBlack"));
  }
  return e;
}

export function init(h) {
  hooks = { ...hooks, ...h };
  document.addEventListener("keydown", (e) => {
    if (!showing) return;
    // The presenter can also drive the show from the laptop keyboard.
    if (kind === "video" && [" ", "k", "K"].includes(e.key)) media({ act: "toggle" });
    else if (kind === "video" && e.key === "ArrowRight") media({ act: "skip", sec: 10 });
    else if (kind === "video" && e.key === "ArrowLeft") media({ act: "skip", sec: -10 });
    else if (["ArrowRight", "PageDown", " "].includes(e.key)) command("next");
    else if (["ArrowLeft", "PageUp"].includes(e.key)) command("prev");
    else if (e.key === "b" || e.key === "B" || e.key === ".") command("black", !black);
    else if (e.key === "Escape") hooks.localEnd();
    else return;
    e.preventDefault();
  });
  window.addEventListener("resize", () => showing && render());
}

// open loads a file. opts.kind is "pdf" (the default), "images" with
// opts.slides pictures (served at url + "&i=N") or the list opts.urls, or
// "video".
export async function open(url, opts = {}) {
  close();
  kind = opts.kind === "images" ? "images" : opts.kind === "video" ? "video" : "pdf";
  baseURL = url;
  if (kind === "images") {
    urls = Array.isArray(opts.urls) ? opts.urls.slice() : null;
    imgs = urls ? urls.length : opts.slides | 0;
    page = clamp(opts.slide || 1);
    hooks.report(page, imgs);
    return;
  }
  if (kind === "video") {
    const v = el("vVideo", "video");
    v.preload = "auto";
    v.playsInline = true;
    v.onloadedmetadata = v.onplay = v.onpause = v.onseeked = v.onvolumechange = v.onended = () => reportMedia(true);
    v.ontimeupdate = () => reportMedia(false);
    v.onerror = () => console.error("video", v.error && v.error.code);
    v.src = url;
    v.load();
    return;
  }
  const task = (loading = pdfjs.getDocument({
      url,
      cMapUrl: here("./vendor/pdfjs/cmaps/"),
      cMapPacked: true,
      standardFontDataUrl: here("./vendor/pdfjs/standard_fonts/"),
      isEvalSupported: false,
    }).promise);
  try {
    const d = await task;
    if (loading !== task) { d.destroy(); return; }
    doc = d;
    page = 1;
    hooks.report(page, doc.numPages);
    const q = queued;
    queued = [];
    q.forEach(([c, a]) => command(c, a));
  } catch (e) {
    console.error("pdf open", e);
    doc = null;
  } finally {
    if (loading === task) loading = null;
  }
}

function reportMedia(now) {
  const v = $("vVideo");
  if (!v || kind !== "video") return;
  const t = Date.now();
  if (!now && t - lastMedia < 1000) return;
  lastMedia = t;
  hooks.media(v.currentTime || 0, isFinite(v.duration) ? v.duration : 0, !v.paused && !v.ended, v.volume, v.muted);
}

function close() {
  loading = null;
  queued = [];
  showing = false;
  black = false;
  $("viewer").hidden = true;
  if (doc) doc.destroy();
  doc = null;
  imgs = 0;
  urls = null;
  const v = $("vVideo");
  if (v) {
    v.pause();
    v.removeAttribute("src");
    v.load();
    v.hidden = true;
  }
  const i = $("vImg");
  if (i) { i.removeAttribute("src"); i.hidden = true; }
  $("vCanvas").hidden = false;
}

const total = () => (kind === "pdf" ? (doc ? doc.numPages : 1) : kind === "images" ? imgs : 1);
const ready = () => (kind === "pdf" ? !!doc : true);

export function command(cmd, arg) {
  if (!ready() && cmd !== "close" && cmd !== "end") {
    if (loading) queued.push([cmd, arg]);
    return;
  }
  switch (cmd) {
    case "start":
      showing = true;
      $("viewer").hidden = false;
      $("vHint").textContent = "";
      setBlack(false);
      if (kind === "video") {
        const v = $("vVideo");
        $("vCanvas").hidden = true;
        v.hidden = false;
        v.play().catch((e) => console.error("video play", e));
        return;
      }
      page = clamp(arg || page);
      break;
    case "next":
      if (kind === "video") return media({ act: "skip", sec: 10 });
      page = clamp(page + 1); setBlack(false); break;
    case "prev":
      if (kind === "video") return media({ act: "skip", sec: -10 });
      page = clamp(page - 1); setBlack(false); break;
    case "goto": page = clamp(arg); setBlack(false); break;
    case "black": setBlack(!!arg); return;
    case "end":
      showing = false;
      $("viewer").hidden = true;
      if (kind === "video") $("vVideo").pause();
      return;
    case "close": close(); return;
  }
  render();
  hooks.report(page, total());
}

// media plays, pauses, seeks or sets the volume of the video.
export function media(a) {
  const v = $("vVideo");
  if (kind !== "video" || !v) return;
  switch (a.act) {
    case "play": v.play().catch(() => {}); break;
    case "pause": v.pause(); break;
    case "toggle": if (v.paused || v.ended) v.play().catch(() => {}); else v.pause(); break;
    case "seek": v.currentTime = Math.max(0, +a.sec || 0); break;
    case "skip": v.currentTime = Math.max(0, Math.min(v.duration || 0, v.currentTime + (+a.sec || 0))); break;
    case "volume": v.volume = Math.max(0, Math.min(1, +a.vol || 0)); if (v.volume > 0) v.muted = false; break;
    case "mute": v.muted = !!a.mute; break;
  }
  reportMedia(true);
}

function clamp(n) {
  return Math.max(1, Math.min(total(), n | 0));
}

function setBlack(on) {
  black = on;
  $("vBlack").hidden = !on;
  if (on) pointer(0, 0, false);
}

const imgURL = (n) => (urls ? urls[n - 1] || "" : baseURL + (baseURL.includes("?") ? "&" : "?") + "i=" + n);

async function render() {
  if (!showing) return;
  if (kind === "images") {
    const i = el("vImg", "img");
    $("vCanvas").hidden = true;
    i.hidden = false;
    i.alt = "";
    i.src = imgURL(page);
    // The next picture loads now, so Next shows it at once.
    if (page < imgs) new Image().src = imgURL(page + 1);
    return;
  }
  if (kind !== "pdf" || !doc) return;
  const p = await doc.getPage(page);
  const base = p.getViewport({ scale: 1 });
  const scale = Math.min(window.innerWidth / base.width, window.innerHeight / base.height);
  const dpr = window.devicePixelRatio || 1;
  const vp = p.getViewport({ scale: scale * dpr });
  const c = $("vCanvas");
  c.width = Math.floor(vp.width);
  c.height = Math.floor(vp.height);
  c.style.width = Math.floor(vp.width / dpr) + "px";
  c.style.height = Math.floor(vp.height / dpr) + "px";
  if (renderTask) renderTask.cancel();
  renderTask = p.render({ canvasContext: c.getContext("2d"), viewport: vp });
  try { await renderTask.promise; } catch {}
  renderTask = null;
}

// thumb draws page or picture n small, off screen, for the Controller's
// next-slide picture, and returns it as a JPEG data URL ("" when it cannot).
export async function thumb(n, width) {
  try {
    if (kind === "images") {
      if (n < 1 || n > imgs) return "";
      const im = new Image();
      im.src = imgURL(n);
      await im.decode();
      const c = document.createElement("canvas");
      c.width = width;
      c.height = Math.max(1, Math.round((width * im.naturalHeight) / im.naturalWidth));
      const ctx = c.getContext("2d");
      ctx.fillStyle = "#000";
      ctx.fillRect(0, 0, c.width, c.height);
      ctx.drawImage(im, 0, 0, c.width, c.height);
      return c.toDataURL("image/jpeg", 0.75);
    }
    if (kind !== "pdf") return "";
    if (!doc && loading) await loading;
    if (!doc || n < 1 || n > doc.numPages) return "";
    const p = await doc.getPage(n);
    const base = p.getViewport({ scale: 1 });
    const vp = p.getViewport({ scale: width / base.width });
    const c = document.createElement("canvas");
    c.width = Math.floor(vp.width);
    c.height = Math.floor(vp.height);
    const ctx = c.getContext("2d");
    ctx.fillStyle = "#fff"; // a PDF page without a background is white, not black
    ctx.fillRect(0, 0, c.width, c.height);
    await p.render({ canvasContext: ctx, viewport: vp }).promise;
    return c.toDataURL("image/jpeg", 0.75);
  } catch (e) {
    console.error("viewer thumb", e);
    return "";
  }
}
