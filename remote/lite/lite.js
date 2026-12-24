// Waymark Agent Lite (0.2): an Agent that is only a page in Chrome or Edge,
// for a laptop where no program may run. It holds a folder the presenter
// picks and shows PDFs, pictures (a folder of them, one by one) and mp4 or
// webm videos full screen; the Controller drives it like any Agent.
//
// A page cannot listen or open TCP, so it reaches the Controller over the
// relay: the Lite code (16 characters, 80 bits) is stretched with PBKDF2
// into a relay room, where the Controller waits, and a key that both prove
// (package pair, lite.go). After pairing the page comes back with "resume"
// in the Controller's own room. When both are on one network, the page asks
// for a direct WebRTC channel inside the encrypted link and moves to it
// (package rtc, lite.go); the relay is the way back when it drops.
//
// The wire is the desktop Agent's: 4-byte length frames, plaintext JSON for
// the handshake, then AES-256-GCM with counter nonces, one key per direction.
import { T, setLang, lang, applyI18n } from "../i18n.js";
import { Sha256 } from "../sha256.js";
import * as viewer from "../../app/cmd/waymark-remote/frontend/viewer.js";

const $ = (id) => document.getElementById(id);
const enc = new TextEncoder();
const dec = new TextDecoder();
const VERSION = 1;
const AGENT = "0.2.0 Lite";
const CHUNK = 64 << 10;
const MAX_FRAME = 1 << 20;
const MAX_FILE = 2 * 1024 ** 3;
const MAX_ENTRIES = 5000;
const ITER = 200000; // pair.LiteIter
const CROCK = "0123456789ABCDEFGHJKMNPQRSTVWXYZ";
const INTERNAL = ".waymark";
const RANK = { secretariat: 1, operator: 2, supervisor: 3 };
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// ---------- words of this page (the shared ones are in ../i18n.js) ----------
const L = {
  el: {
    oldTitle: "Αυτός ο browser δεν αρκεί",
    oldLead: "Το Agent Lite θέλει Chrome ή Edge σε υπολογιστή: χρειάζεται πρόσβαση σε φάκελο, που άλλοι browsers δεν δίνουν.",
    setupTitle: "Σύνδεση με τον Controller",
    step1: "Στον Controller άνοιξε «Agent Lite (μόνο browser)» κάτω από τον κωδικό.",
    step2: "Γράψε εδώ τον κωδικό των 16 χαρακτήρων και το relay του Controller.",
    step3: "Έλεγξε ότι ο αριθμός επιβεβαίωσης είναι ίδιος στις δύο οθόνες.",
    liteCode: "Κωδικός Agent Lite",
    relayWhy: "Ο browser δεν μπορεί να δεχτεί σύνδεση, γι' αυτό η πρώτη σύνδεση περνά από το relay. Αν είστε στο ίδιο δίκτυο, περνά μετά σε απευθείας.",
    connect: "Σύνδεση",
    working: "Σύνδεση…",
    badCode: "Ο κωδικός θέλει 16 χαρακτήρες (γράμματα και αριθμούς).",
    noRelay: "Γράψε τη διεύθυνση του relay.",
    relayDown: "Το relay δεν απαντά ή αρνήθηκε το κλειδί πρόσβασης.",
    noCtrl: "Κανένας Controller δεν περιμένει με αυτόν τον κωδικό. Έλεγξε τον κωδικό και ότι ο Controller είναι ανοιχτός με relay.",
    wrongCode: "Ο Controller δεν επιβεβαίωσε τον κωδικό.",
    sasTitle: "Αριθμός επιβεβαίωσης",
    sasFrom: "Ο {0} ζητά σύνδεση ως {1}.",
    sasHint: "Αποδοχή μόνο αν ο Controller δείχνει τον ίδιο αριθμό.",
    accept: "Αποδοχή",
    reject: "Απόρριψη",
    liveOn: "Συνδεδεμένο με {0}",
    ready: "Έτοιμο: ο Controller στέλνει αρχεία και οδηγεί την παρουσίαση.",
    stRelay: "μέσω relay",
    stDirect: "απευθείας στο δίκτυο",
    stBack: "Η σύνδεση χάθηκε, επανασύνδεση…",
    stGone: "Ο Controller δεν γνωρίζει πια αυτή τη σύνδεση (έκλεισε ή πέρασαν 24 ώρες). Ζήτα νέο κωδικό Agent Lite.",
    kvLink: "Σύνδεση", kvRole: "Ρόλος", kvFile: "Αρχείο",
    noFile: "κανένα",
    folderTitle: "Φάκελος",
    folderLead: "Τα αρχεία που στέλνει ο Controller μπαίνουν εδώ, και μόνο από εδώ διαβάζει. Διάλεξε έναν άδειο φάκελο, π.χ. στην Επιφάνεια εργασίας.",
    folderPick: "Επιλογή φακέλου",
    folderAgain: "Άδεια ξανά για τον φάκελο",
    folderNone: "Κανένας φάκελος ακόμα: χωρίς αυτόν δεν γίνεται μεταφορά αρχείων.",
    folderDenied: "Ο browser δεν έδωσε άδεια για τον φάκελο.",
    showTitle: "Παρουσίαση",
    showLead: "Ανοίγουν PDF, εικόνες (και φάκελος εικόνων) και βίντεο mp4/webm. Για πλήρη οθόνη πάτα F11 σε αυτό το παράθυρο. Άφησε την καρτέλα ανοιχτή και μπροστά.",
    fsHint: "F11: πλήρης οθόνη · Esc: τέλος",
    forget: "Αποσύνδεση και διαγραφή κλειδιού",
    privacy: "Απόρρητο",
  },
  en: {
    oldTitle: "This browser is not enough",
    oldLead: "Agent Lite needs Chrome or Edge on a computer: it needs access to a folder, which other browsers do not give.",
    setupTitle: "Connect to the Controller",
    step1: "On the Controller open “Agent Lite (browser only)” under the code.",
    step2: "Type the 16-character code here, and the Controller's relay.",
    step3: "Check that the check number is the same on both screens.",
    liteCode: "Agent Lite code",
    relayWhy: "A browser cannot take a connection, so the first one goes through the relay. On the same network it moves to a direct one.",
    connect: "Connect",
    working: "Connecting…",
    badCode: "The code has 16 characters (letters and digits).",
    noRelay: "Type the relay address.",
    relayDown: "The relay does not answer or refused the access key.",
    noCtrl: "No Controller waits with this code. Check the code, and that the Controller is open with a relay.",
    wrongCode: "The Controller did not confirm the code.",
    sasTitle: "Check number",
    sasFrom: "{0} asks to connect as {1}.",
    sasHint: "Accept only if the Controller shows the same number.",
    accept: "Accept",
    reject: "Reject",
    liveOn: "Connected to {0}",
    ready: "Ready: the Controller sends files and runs the show.",
    stRelay: "through the relay",
    stDirect: "direct on the network",
    stBack: "The connection dropped, reconnecting…",
    stGone: "The Controller no longer knows this pairing (it closed, or 24 hours passed). Ask for a new Agent Lite code.",
    kvLink: "Connection", kvRole: "Role", kvFile: "File",
    noFile: "none",
    folderTitle: "Folder",
    folderLead: "Files the Controller sends go here, and it reads from nowhere else. Pick an empty folder, e.g. on the Desktop.",
    folderPick: "Choose folder",
    folderAgain: "Allow the folder again",
    folderNone: "No folder yet: files cannot be sent without one.",
    folderDenied: "The browser did not allow the folder.",
    showTitle: "Presentation",
    showLead: "PDFs, pictures (a folder of them too) and mp4/webm videos open. For full screen press F11 in this window. Keep the tab open and in front.",
    fsHint: "F11: full screen · Esc: end",
    forget: "Disconnect and delete the key",
    privacy: "Privacy",
  },
};
const W = (k, ...a) => {
  let s = (L[lang()] || L.el)[k] ?? L.el[k] ?? k;
  a.forEach((x, i) => (s = s.replace("{" + i + "}", x)));
  return s;
};

// ---------- small helpers ----------
const store = {
  get(k, d) { try { return localStorage.getItem("wm." + k) ?? d; } catch { return d; } },
  set(k, v) { try { localStorage.setItem("wm." + k, v); } catch {} },
  del(k) { try { localStorage.removeItem("wm." + k); } catch {} },
};
function b64(u8) {
  let s = "";
  for (let i = 0; i < u8.length; i += 0x8000) s += String.fromCharCode.apply(null, u8.subarray(i, i + 0x8000));
  return btoa(s);
}
function unb64(s) {
  const bin = atob(s.replace(/-/g, "+").replace(/_/g, "/") + "===".slice((s.length + 3) % 4));
  const o = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) o[i] = bin.charCodeAt(i);
  return o;
}
const b64u = (u8) => b64(u8).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
const hex = (u8) => Array.from(u8, (b) => b.toString(16).padStart(2, "0")).join("");
const cat = (...a) => { const o = new Uint8Array(a.reduce((x, y) => x + y.length, 0)); let i = 0; for (const x of a) { o.set(x, i); i += x.length; } return o; };
const eq = (a, b) => a.length === b.length && a.every((x, i) => x === b[i]);
const rand = (n) => crypto.getRandomValues(new Uint8Array(n));

async function hmac(key, ...parts) {
  const k = await crypto.subtle.importKey("raw", key, { name: "HMAC", hash: "SHA-256" }, false, ["sign"]);
  return new Uint8Array(await crypto.subtle.sign("HMAC", k, cat(...parts.map((p) => (typeof p === "string" ? enc.encode(p) : p)))));
}
// derive is secure.Derive: HKDF-SHA256 with info "waymark-v1 <label>".
async function derive(key, label, salt) {
  const k = await crypto.subtle.importKey("raw", key, "HKDF", false, ["deriveBits"]);
  const bits = await crypto.subtle.deriveBits({ name: "HKDF", hash: "SHA-256", salt: salt || new Uint8Array(0), info: enc.encode("waymark-v1 " + label) }, k, 256);
  return new Uint8Array(bits);
}
async function pbkdf2(pass, salt, len) {
  const k = await crypto.subtle.importKey("raw", enc.encode(pass), "PBKDF2", false, ["deriveBits"]);
  return new Uint8Array(await crypto.subtle.deriveBits({ name: "PBKDF2", hash: "SHA-256", salt: enc.encode(salt), iterations: ITER }, k, len * 8));
}
async function sas(key) {
  const m = await hmac(key, "sas");
  return String(new DataView(m.buffer).getUint32(0) % 10000).padStart(4, "0");
}
const pairID = async (key) => b64u((await hmac(key, "pair-id")).slice(0, 9));

// canon reads a typed Lite code as pair.LiteCanon does: "" when not 16.
function canon(s) {
  let out = "";
  for (let ch of String(s).toUpperCase()) {
    if ("- \t.".includes(ch)) continue;
    if (ch === "O") ch = "0";
    if (ch === "I" || ch === "L") ch = "1";
    if (!CROCK.includes(ch)) return "";
    out += ch;
  }
  return out.length === 16 ? out : "";
}
// cleanURL is relay.CleanURL.
function cleanURL(s) {
  s = String(s || "").trim();
  if (!s) return "";
  if (s.startsWith("https://")) s = "wss://" + s.slice(8);
  else if (s.startsWith("http://")) s = "ws://" + s.slice(7);
  else if (!s.includes("://")) s = "wss://" + s;
  try {
    const u = new URL(s);
    if ((u.protocol !== "wss:" && u.protocol !== "ws:") || !u.host) return "";
    return u.href.replace(/\/+$/, "");
  } catch { return ""; }
}

// ---------- ports: a byte stream with frames on it ----------
// A port carries 4-byte length frames over the relay (one WebSocket) or a
// data channel. next() waits for one frame; listen() takes the rest.
function port() {
  let buf = new Uint8Array(0), ended = false, wake = () => {}, onframe = null, onend = null;
  const inbox = [];
  const p = {
    write: () => {},
    shut: () => {},
    buffered: () => 0,
    kind: "relay",
    bytes(b) {
      buf = buf.length ? cat(buf, b) : b;
      while (buf.length >= 4) {
        const n = new DataView(buf.buffer, buf.byteOffset).getUint32(0);
        if (n > MAX_FRAME) { p.end(); p.shut(); return; }
        if (buf.length < 4 + n) break;
        const f = buf.slice(4, 4 + n);
        buf = buf.slice(4 + n);
        if (onframe) onframe(f); else { inbox.push(f); wake(); }
      }
    },
    end() { if (ended) return; ended = true; wake(); onend?.(); },
    async next(ms) {
      if (!inbox.length && !ended) await Promise.race([new Promise((r) => (wake = r)), sleep(ms)]);
      return inbox.shift() || null;
    },
    listen(fn, endFn) { onframe = fn; onend = endFn; inbox.splice(0).forEach(fn); if (ended) endFn(); },
    frame(b) {
      const f = new Uint8Array(4 + b.length);
      new DataView(f.buffer).setUint32(0, b.length);
      f.set(b, 4);
      p.write(f);
    },
    sendJSON(o) { p.frame(enc.encode(JSON.stringify(o))); },
    async readJSON(ms) {
      const f = await p.next(ms);
      if (!f) return null;
      try { return JSON.parse(dec.decode(f)); } catch { return null; }
    },
  };
  return p;
}

// wsPort joins a relay room as the Agent. It resolves to the port, or to
// "down" (the relay refused or did not answer) or "empty" (nobody waits).
function wsPort(url, key, room) {
  return new Promise((resolve) => {
    const protos = ["waymark"];
    if (key) protos.push("k." + hex(enc.encode(key)));
    let ws;
    try { ws = new WebSocket(`${url}/r/${room}?s=a`, protos); } catch { resolve("down"); return; }
    ws.binaryType = "arraybuffer";
    const p = port();
    let opened = false;
    const t = setTimeout(() => { if (!opened) { try { ws.close(); } catch {} resolve("down"); } }, 10000);
    ws.onopen = () => {
      opened = true;
      clearTimeout(t);
      // The relay closes a room it has no Controller for right away.
      setTimeout(() => { if (ws.readyState === 1) resolve(p); }, 0);
    };
    ws.onmessage = (ev) => { if (typeof ev.data !== "string") p.bytes(new Uint8Array(ev.data)); };
    ws.onclose = (ev) => {
      clearTimeout(t);
      if (!opened) resolve("down");
      else if (ev.code === 1013) resolve("empty");
      p.end();
    };
    p.write = (b) => { if (ws.readyState === 1) ws.send(b); };
    p.shut = () => { try { ws.close(); } catch {} };
    p.buffered = () => ws.bufferedAmount;
    p.kind = "relay";
    // The relay drops a quiet socket: say something now and then.
    const keep = setInterval(() => { if (ws.readyState === 1) ws.send("ping"); else clearInterval(keep); }, 25000);
  });
}

// dcPort is a data channel as a port, in pieces a channel takes.
function dcPort(pc, dc) {
  const p = port();
  dc.binaryType = "arraybuffer";
  dc.onmessage = (ev) => { if (typeof ev.data !== "string") p.bytes(new Uint8Array(ev.data)); };
  dc.onclose = () => p.end();
  pc.onconnectionstatechange = () => { if (["failed", "closed"].includes(pc.connectionState)) { p.end(); } };
  p.write = (b) => {
    if (dc.readyState !== "open") return;
    for (let o = 0; o < b.length; o += 16384) dc.send(b.subarray(o, Math.min(o + 16384, b.length)));
  };
  p.shut = () => { try { dc.close(); } catch {} try { pc.close(); } catch {} };
  p.buffered = () => dc.bufferedAmount;
  p.kind = "direct";
  return p;
}

// ---------- the encrypted link (secure.Conn, Agent side) ----------
const nonce = (n) => { const b = new Uint8Array(12); new DataView(b.buffer).setBigUint64(4, BigInt(n)); return b; };
async function secureLink(p, sessionKey) {
  const key = (label, use) => derive(sessionKey, label).then((k) => crypto.subtle.importKey("raw", k, "AES-GCM", false, [use]));
  const sk = await key("a2c", "encrypt");
  const rk = await key("c2a", "decrypt");
  let sn = 0, rn = 0, sq = Promise.resolve(), rq = Promise.resolve();
  const link = {
    kind: p.kind,
    open: true,
    onmsg: null,
    onclose: null,
    buffered: () => p.buffered(),
    // send queues one message; the promise settles when it is on the wire.
    send(o) {
      if (!link.open) return Promise.resolve(false);
      const n = sn++;
      const b = enc.encode(JSON.stringify(o));
      sq = sq.then(async () => {
        const ct = new Uint8Array(await crypto.subtle.encrypt({ name: "AES-GCM", iv: nonce(n) }, sk, b));
        if (link.open) p.frame(ct);
        return true;
      }).catch(() => { link.close(); return false; });
      return sq;
    },
    close() {
      if (!link.open) return;
      link.open = false;
      p.shut();
      link.onclose?.();
    },
  };
  p.listen((ct) => {
    const n = rn++;
    rq = rq.then(async () => {
      const b = await crypto.subtle.decrypt({ name: "AES-GCM", iv: nonce(n) }, rk, ct);
      let m;
      try { m = JSON.parse(dec.decode(b)); } catch { return; }
      link.onmsg?.(m);
    }).catch(() => link.close()); // tampered or out of order: the link is over
  }, () => link.close());
  return link;
}

// resumeOn runs the Agent end of "resume" (pair.resumeOn). It returns the
// link, "gone" when the Controller no longer knows the pairing, or null.
async function resumeOn(p) {
  const k = unb64(P.k);
  const nA = rand(16);
  p.sendJSON({ t: "resume", id: P.id, n: b64u(nA) });
  const r = await p.readJSON(10000);
  if (!r) { p.shut(); return null; }
  if (r.t === "err") { p.shut(); return "gone"; }
  if (r.t !== "resume2") { p.shut(); return null; }
  const nB = unb64(r.n || "");
  if (!eq(unb64(r.mac || ""), await hmac(k, "resume-C", nA, nB))) { p.shut(); return null; }
  p.sendJSON({ t: "resume3", mac: b64u(await hmac(k, "resume-A", nA, nB)) });
  return secureLink(p, await derive(k, "session", cat(nA, nB)));
}

// ---------- pairing ----------
// P is the pairing kept in this browser: { id, k, name (the Controller's),
// role, me (this laptop's name), relay: {url, key, room} }.
let P = null;
const loadP = () => { try { P = JSON.parse(store.get("lite", "null")); } catch { P = null; } };
const saveP = () => store.set("lite", JSON.stringify(P));

let pairing = null; // { p, key, name, role } while the check number shows

async function pair() {
  const code = canon($("codeIn").value);
  const url = cleanURL($("relayUrlIn").value);
  const rkey = $("relayKeyIn").value.trim();
  const me = $("nameIn").value.trim() || defaultName();
  if (!code) return msg("setupMsg", W("badCode"));
  if (!url) return msg("setupMsg", W("noRelay"));
  msg("setupMsg", W("working"), "info");
  $("btnPair").disabled = true;
  try {
    const room = hex(await pbkdf2(code, "waymark-lite-room", 16));
    const key = await pbkdf2(code, "waymark-lite-key", 32);
    const p = await wsPort(url, rkey, room);
    if (p === "down") return msg("setupMsg", W("relayDown"));
    if (p === "empty") return msg("setupMsg", W("noCtrl"));
    const nL = rand(16);
    p.sendJSON({ t: "lite", v: VERSION, name: me, n: b64u(nL) });
    const h2 = await p.readJSON(15000);
    if (!h2) { p.shut(); return msg("setupMsg", W("noCtrl")); }
    if (h2.t === "err") { p.shut(); return msg("setupMsg", h2.err || W("wrongCode")); }
    const nC = unb64(h2.n || "");
    if (h2.t !== "lite2" || !eq(unb64(h2.mac || ""), await hmac(key, "lite-C", nL, nC))) { p.shut(); return msg("setupMsg", W("wrongCode")); }
    p.sendJSON({ t: "lite3", mac: b64u(await hmac(key, "lite-A", nL, nC)) });
    const pk = await hmac(key, "lite-key", nL, nC);
    store.set("lite.setup", JSON.stringify({ url, me }));
    store.set("lite.relayKey", rkey);
    pairing = { p, key: pk, name: h2.name || "Controller", role: RANK[h2.role] ? h2.role : "secretariat", me, relay: { url, key: rkey } };
    msg("setupMsg", "");
    $("sasNum").textContent = await sas(pk);
    $("sasLead").textContent = W("sasFrom", pairing.name, T("role_" + pairing.role));
    for (const r of document.querySelectorAll("#roleBox input")) {
      r.disabled = RANK[r.value] > RANK[pairing.role];
      r.parentElement.hidden = r.disabled;
      r.checked = r.value === pairing.role;
    }
    show("sSas");
    // The Controller waits two minutes for the answer.
    p.listen(() => {}, () => { if (pairing?.p === p) { pairing = null; show("sSetup"); msg("setupMsg", W("noCtrl")); } });
  } finally {
    $("btnPair").disabled = false;
  }
}

async function accept() {
  const pg = pairing;
  if (!pg) return;
  pairing = null;
  const role = document.querySelector("#roleBox input:checked")?.value || "secretariat";
  const id = await pairID(pg.key);
  const link = await secureLink(pg.p, await derive(pg.key, "session"));
  await link.send({ t: "confirm", id, role });
  P = { id, k: b64u(pg.key), name: pg.name, role, me: pg.me, relay: pg.relay };
  saveP();
  goLive();
  attach(link);
}

function reject() {
  if (pairing) { pairing.p.shut(); pairing = null; }
  show("sSetup");
}

// ---------- the live link ----------
let cur = null;      // the link in use
let loopWake = () => {};
let gone = false;

function attach(link) {
  const old = cur;
  cur = link;
  link.onmsg = (m) => onMsg(link, m);
  link.onclose = () => {
    if (cur !== link) return;
    cur = null;
    renderLive();
    loopWake();
  };
  if (old && old !== link) { old.onclose = null; old.close(); }
  renderLive();
  sendState();
  keepAwake();
}

// liveLoop keeps a link: over the relay when there is none, and tries a
// direct one now and then while on the relay.
let loopGen = 0;
async function liveLoop() {
  const gen = ++loopGen;
  let backoff = 1000, lastTry = 0, fails = 0;
  for (;;) {
    if (!P || gen !== loopGen) return;
    if (!cur) {
      const r = await relayResume();
      if (r === "gone") { gone = true; renderLive(); return; }
      if (!r) {
        await Promise.race([sleep(backoff), new Promise((res) => (loopWake = res))]);
        backoff = Math.min(backoff * 2, 10000);
        continue;
      }
      backoff = 1000;
      attach(r);
      lastTry = 0;
      continue;
    }
    if (cur.kind === "relay" && Date.now() - lastTry > (fails < 3 ? 30000 : 120000)) {
      lastTry = Date.now();
      const d = await goDirect();
      if (d && cur) { fails = 0; attach(d); } else fails++;
    }
    await Promise.race([sleep(5000), new Promise((res) => (loopWake = res))]);
  }
}

async function relayResume() {
  const rc = P.relay || {};
  if (!rc.url || !rc.room) return null;
  const p = await wsPort(rc.url, rc.key, rc.room);
  if (typeof p === "string") return null;
  return resumeOn(p);
}

// goDirect asks the Controller, over the encrypted link, for a WebRTC
// channel. No ICE servers: it works only when both are on one network.
let rtcWait = null;
async function goDirect() {
  if (typeof RTCPeerConnection !== "function" || !cur) return null;
  const pc = new RTCPeerConnection({ iceServers: [] });
  const dc = pc.createDataChannel("waymark", { ordered: true });
  try {
    await pc.setLocalDescription(await pc.createOffer());
    await Promise.race([
      new Promise((r) => { if (pc.iceGatheringState === "complete") r(); pc.onicegatheringstatechange = () => pc.iceGatheringState === "complete" && r(); }),
      sleep(3000),
    ]);
    const id = "rtc-" + hex(rand(4));
    const answer = new Promise((r) => (rtcWait = { id, r }));
    cur.send({ v: VERSION, t: "rtc", id, data: { sdp: pc.localDescription.sdp } });
    const a = await Promise.race([answer, sleep(15000).then(() => null)]);
    rtcWait = null;
    if (!a || !a.sdp) throw new Error("no answer");
    await pc.setRemoteDescription({ type: "answer", sdp: a.sdp });
    const ok = await Promise.race([
      new Promise((r) => { dc.onopen = () => r(true); dc.onclose = () => r(false); }),
      sleep(10000).then(() => false),
    ]);
    if (!ok) throw new Error("no channel");
    const link = await resumeOn(dcPort(pc, dc));
    if (!link || link === "gone") throw new Error("no resume");
    return link;
  } catch {
    try { pc.close(); } catch {}
    return null;
  }
}

// ---------- what the Controller asks ----------
let holder = false;
let peerSeq = 0; // kept across links: a command sent again must not run twice
let addrs = null;

function onMsg(link, m) {
  switch (m.t) {
    case "cmd":
      handle(link, m).then((r) => r && link.send(r)).catch((e) => link.send(fail(m, "IO", String(e?.message || e))));
      break;
    case "addrs":
      addrs = m.data || {};
      if (addrs.relay?.url && addrs.relay?.room) {
        P.relay = { url: addrs.relay.url, key: addrs.relay.key || "", room: addrs.relay.room };
        saveP();
      }
      break;
    case "rtc":
      if (rtcWait && m.id === rtcWait.id) rtcWait.r(m.data || {});
      break;
    case "bye":
      link.close();
      break;
  }
}

const ok = (m, data) => ({ v: VERSION, t: "ok", id: m.id, cmd: m.cmd, ...(data !== undefined ? { data } : {}) });
const fail = (m, code, err) => ({ v: VERSION, t: "error", id: m.id, cmd: m.cmd, code, err });
class WErr extends Error { constructor(code, msg) { super(msg); this.code = code; } }

function allowed(role, cmd) {
  if (["ping", "state.get", "file.list", "file.offer", "file.chunk", "file.done", "file.get", "file.mkdir", "file.rename", "file.delete", "file.check", "msg.send", "prog.get", "prog.set"].includes(cmd)) return !!RANK[role];
  if (["control.take", "control.release", "slide.preview", "screen.shot", "file.fix"].includes(cmd) || cmd.startsWith("pres.")) return role === "operator" || role === "supervisor";
  return null; // unknown
}

async function handle(link, m) {
  const a = m.args || {};
  const ok_ = allowed(P.role, m.cmd || "");
  if (ok_ === null) return fail(m, "UNKNOWN_COMMAND", "unknown command");
  if (!ok_) return fail(m, "NOT_ALLOWED", "your role cannot do this");
  if (m.cmd.startsWith("pres.")) {
    if (!holder) return fail(m, "NOT_HOLDER", "take control first");
    if (m.seq && m.seq <= peerSeq) return fail(m, "STALE", "old command ignored");
    if (m.seq) peerSeq = m.seq;
  }
  try {
    switch (m.cmd) {
      case "ping": return ok(m, a);
      case "state.get": return ok(m, state());
      case "control.take": holder = true; changed(); return ok(m);
      case "control.release": holder = false; changed(); return ok(m);
      case "screen.shot": return fail(m, "UNSUPPORTED", "Agent Lite cannot show the screen");
      case "file.check": case "file.fix": return fail(m, "UNSUPPORTED", "Agent Lite cannot check presentations");
      case "msg.send": return fail(m, "UNSUPPORTED", "Agent Lite has one Controller: there is no one else to write to");
      case "prog.get": return ok(m, { items: [], current: -1, rev: 0 });
      case "prog.set": return fail(m, "UNSUPPORTED", "Agent Lite has no programme");
      case "slide.preview": return ok(m, await preview(a.slide | 0));
      case "file.list": return ok(m, await listFiles());
      case "file.offer": return ok(m, await offer(a));
      case "file.chunk": return ok(m, { offset: await chunk(a) });
      case "file.done": {
        const { path, again } = await done(a.id);
        if (again) return ok(m, { path }); // already here: no second "new file"
        const ev = { kind: "file.new", path, by: peerInfo() };
        link.send({ v: VERSION, t: "event", data: ev });
        changed();
        return ok(m, { path });
      }
      case "file.get": return download(link, m, a);
      case "file.mkdir": return ok(m, { path: await mkdir(a.path) });
      case "file.rename": return ok(m, { path: await rename(a.from, a.to) });
      case "file.delete": await remove(a.path); return ok(m);
    }
    return ok(m, await presCmd(m.cmd, a));
  } catch (e) {
    return fail(m, e.code || "IO", String(e.message || e));
  }
}

function peerInfo() {
  return { id: P.id, name: P.name, role: P.role, path: cur ? (cur.kind === "relay" ? "relay" : "other") : "", browser: false };
}

function state() {
  const s = {
    device: P?.me || defaultName(), agent: AGENT, os: "browser", slide: show_.slide, slides: show_.slides,
    status: show_.file ? (show_.black ? "black" : viewer.isShowing() ? "showing" : "open") : "idle",
    peers: cur ? [peerInfo()] : [], folder: dir ? dir.name : "",
  };
  if (show_.file) { s.app = "viewer"; s.kind = show_.kind || "slides"; if (show_.media) s.media = show_.media; s.file = show_.file; if (show_.sha) s.fileSha = show_.sha; if (show_.newer) s.fileNewer = show_.newer; }
  if (holder) s.holder = peerInfo();
  if (!cur && P) s.waiting = [peerInfo()];
  return s;
}

let stateTimer = 0;
function changed() {
  renderLive();
  clearTimeout(stateTimer);
  stateTimer = setTimeout(sendState, 50);
}
function sendState() { cur?.send({ v: VERSION, t: "state", data: state() }); }

// ---------- the folder ----------
let dir = null; // FileSystemDirectoryHandle

function idb() {
  return new Promise((res, rej) => {
    const r = indexedDB.open("waymark-lite", 1);
    r.onupgradeneeded = () => r.result.createObjectStore("kv");
    r.onsuccess = () => res(r.result);
    r.onerror = () => rej(r.error);
  });
}
async function idbPut(k, v) { const db = await idb(); await new Promise((res, rej) => { const t = db.transaction("kv", "readwrite"); t.objectStore("kv").put(v, k); t.oncomplete = res; t.onerror = () => rej(t.error); }); }
async function idbGet(k) { const db = await idb(); return new Promise((res) => { const r = db.transaction("kv").objectStore("kv").get(k); r.onsuccess = () => res(r.result); r.onerror = () => res(undefined); }); }

async function pickFolder() {
  try {
    const h = await window.showDirectoryPicker({ id: "waymark", mode: "readwrite", startIn: "desktop" });
    dir = h;
    try { await idbPut("dir", h); } catch {}
    msg("folderMsg", "");
    changed();
  } catch (e) {
    if (e?.name !== "AbortError") msg("folderMsg", W("folderDenied"));
  }
}
async function folderAgain() {
  const h = await idbGet("dir").catch(() => null);
  if (!h) return pickFolder();
  if ((await h.requestPermission({ mode: "readwrite" })) === "granted") { dir = h; msg("folderMsg", ""); changed(); }
  else msg("folderMsg", W("folderDenied"));
}
async function loadFolder() {
  const h = await idbGet("dir").catch(() => null);
  if (!h) return;
  if ((await h.queryPermission({ mode: "readwrite" })) === "granted") dir = h;
  else $("btnFolderAgain").hidden = false;
}
function needDir() { if (!dir) throw new WErr("PERMISSION_NEEDED", "no folder chosen on the laptop yet"); return dir; }

// clean is files.Clean: a wire path in canonical form, or an error.
const WIN_RESERVED = new Set(["CON", "PRN", "AUX", "NUL", ..."123456789".split("").flatMap((n) => ["COM" + n, "LPT" + n])]);
function clean(rel) {
  rel = String(rel || "").replace(/\\/g, "/");
  if (!rel || rel.startsWith("/") || rel.includes(":") || rel.includes("\0")) throw new WErr("BAD_REQUEST", `invalid path "${rel}"`);
  const out = [];
  for (const p of rel.split("/")) {
    if (p === "" || p === ".") continue;
    if (p === "..") throw new WErr("BAD_REQUEST", "path leaves the folder");
    if (p.length > 255 || p.endsWith(".") || p.endsWith(" ") || /[<>:"|?*\x00-\x1f]/.test(p) || WIN_RESERVED.has(p.split(".")[0].toUpperCase())) throw new WErr("BAD_REQUEST", `invalid name "${p}"`);
    out.push(p);
  }
  if (!out.length) throw new WErr("BAD_REQUEST", "empty path");
  if (out[0].toLowerCase() === INTERNAL) throw new WErr("BAD_REQUEST", "reserved name");
  return out.join("/");
}
const splitPath = (rel) => { const i = rel.lastIndexOf("/"); return i < 0 ? ["", rel] : [rel.slice(0, i), rel.slice(i + 1)]; };

async function dirOf(rel, create) {
  let d = needDir();
  for (const part of rel ? rel.split("/") : []) {
    try { d = await d.getDirectoryHandle(part, { create }); } catch { throw new WErr("NOT_FOUND", "not found: " + rel); }
  }
  return d;
}
async function fileOf(rel) {
  const [d, name] = splitPath(rel);
  try { return await (await dirOf(d, false)).getFileHandle(name); } catch { throw new WErr("NOT_FOUND", "not found: " + rel); }
}
async function exists(rel) {
  const [d, name] = splitPath(rel);
  let p;
  try { p = await dirOf(d, false); } catch { return false; }
  for (const get of ["getFileHandle", "getDirectoryHandle"]) { try { await p[get](name); return true; } catch {} }
  return false;
}
// unique is uniqueLocked: rel, or rel with " (n)" before the extension.
async function unique(rel) {
  const [d, name] = splitPath(rel);
  const dot = name.lastIndexOf(".");
  const stem = dot > 0 ? name.slice(0, dot) : name, ext = dot > 0 ? name.slice(dot) : "";
  for (let n = 1; n < 1000; n++) {
    const cand = n === 1 ? rel : (d ? d + "/" : "") + `${stem} (${n})${ext}`;
    if (!(await exists(cand))) return cand;
  }
  throw new WErr("BUSY", `too many files named "${name}"`);
}

async function listFiles() {
  const root = needDir();
  const out = [];
  async function walk(d, pre) {
    for await (const [name, h] of d.entries()) {
      if (out.length >= MAX_ENTRIES) return;
      if (!pre && name.toLowerCase() === INTERNAL) continue;
      const rel = pre + name;
      if (h.kind === "directory") {
        out.push({ path: rel, dir: true, mtime: 0 });
        await walk(h, rel + "/");
      } else {
        try {
          const f = await h.getFile();
          out.push({ path: rel, size: f.size, mtime: Math.floor(f.lastModified / 1000) });
        } catch {}
      }
    }
  }
  await walk(root, "");
  for (const e of out) if (show_.file && (e.path === show_.file || show_.file.startsWith(e.path + "/"))) e.open = true;
  out.sort((a, b) => (a.path.toLowerCase() < b.path.toLowerCase() ? -1 : a.path.toLowerCase() > b.path.toLowerCase() ? 1 : 0));
  markVersions(out);
  return out;
}

// markVersions finds files sent again under one name (Β4, files.go).
function versionOf(rel) {
  const [d, name] = splitPath(rel);
  const dot = name.lastIndexOf(".");
  const stem = dot > 0 ? name.slice(0, dot) : name, ext = dot > 0 ? name.slice(dot) : "";
  const m = / \((\d+)\)$/.exec(stem);
  if (m && +m[1] >= 2 && m.index > 0) return [(d ? d + "/" : "") + stem.slice(0, m.index) + ext, +m[1]];
  return [rel, 1];
}
function markVersions(es) {
  const groups = new Map();
  es.forEach((e, i) => {
    if (e.dir) return;
    const [base, n] = versionOf(e.path);
    const k = base.toLowerCase();
    if (!groups.has(k)) groups.set(k, []);
    groups.get(k).push({ i, n });
  });
  for (const g of groups.values()) {
    if (g.length < 2) continue;
    let best = g[0];
    for (const v of g.slice(1)) {
      const a = es[v.i], b = es[best.i];
      if (a.mtime > b.mtime || (a.mtime === b.mtime && v.n > best.n)) best = v;
    }
    es[best.i].latest = true;
    for (const v of g) if (v.i !== best.i) es[v.i].newer = es[best.i].path;
  }
}
async function newerOf(rel) {
  try {
    const [d] = splitPath(rel);
    const h = await dirOf(d, false);
    const es = [];
    for await (const [name, f] of h.entries()) {
      if (f.kind !== "file") continue;
      es.push({ path: (d ? d + "/" : "") + name, mtime: Math.floor((await f.getFile()).lastModified / 1000) });
    }
    markVersions(es);
    return es.find((e) => e.path === rel)?.newer || "";
  } catch { return ""; }
}

// Uploads land in this browser's private storage first and move into the
// folder only once the SHA-256 matches, so a half file never shows there.
const xfers = new Map(); // id -> { path, size, sha, off, w, h, name }
async function opfs() { return navigator.storage.getDirectory(); }

// Uploads that finished lately (files.go recent): sent again after a lost
// answer, they find their file instead of storing a second copy.
const RECENT_FOR = 10 * 60 * 1000, MAX_RECENT = 256;
const recentDone = new Map(); // id -> { path, size, at }
function remember(id, path, size) {
  const now = Date.now();
  for (const [k, f] of recentDone) if (now - f.at > RECENT_FOR || recentDone.size >= MAX_RECENT) recentDone.delete(k);
  recentDone.set(id, { path, size, at: now });
}
async function recentOf(id) {
  const f = recentDone.get(id);
  if (!f) return "";
  if (Date.now() - f.at > RECENT_FOR) { recentDone.delete(id); return ""; }
  try {
    if ((await (await fileOf(f.path)).getFile()).size === f.size) return f.path;
  } catch {}
  recentDone.delete(id);
  return "";
}

async function offer(a) {
  const rel = clean(a.path);
  const size = Number(a.size);
  if (!(size >= 0) || size > MAX_FILE) throw new WErr("BAD_REQUEST", "file larger than 2 GB");
  const sha = String(a.sha256 || "").toLowerCase();
  if (!/^[0-9a-f]{64}$/.test(sha)) throw new WErr("BAD_REQUEST", "sha256 must be 64 hex characters");
  needDir();
  const id = hex(new Uint8Array(await crypto.subtle.digest("SHA-256", enc.encode(`${rel.toLowerCase()}\0${size}\0${sha}`))).slice(0, 8));
  let x = xfers.get(id);
  if (!x) {
    const had = await recentOf(id);
    if (had) return { id, path: had, offset: size };
    // A transfer this page has seen resumes; one from before a reload starts over.
    const name = "part-" + id;
    const fh = await (await opfs()).getFileHandle(name, { create: true });
    x = { path: rel, size, sha, off: 0, w: await fh.createWritable(), h: new Sha256(), name };
    xfers.set(id, x);
  }
  return { id, path: await unique(rel), offset: x.off };
}

async function chunk(a) {
  const x = xfers.get(a.id);
  if (!x) throw new WErr("NOT_FOUND", "unknown transfer, offer the file again");
  const data = unb64(a.data || "");
  if (data.length > CHUNK) throw new WErr("BAD_REQUEST", "chunk larger than 64 KB");
  if (Number(a.offset) !== x.off) throw new WErr("BAD_REQUEST", `offset ${a.offset}, expected ${x.off}`);
  if (x.off + data.length > x.size) throw new WErr("BAD_REQUEST", "more data than offered");
  await x.w.write({ type: "write", position: x.off, data });
  x.h.update(data);
  x.off += data.length;
  return x.off;
}

// done returns { path, again }: again when it had finished already.
async function done(id) {
  const x = xfers.get(id);
  if (!x) {
    const had = await recentOf(id);
    if (had) return { path: had, again: true };
    throw new WErr("NOT_FOUND", "unknown transfer, offer the file again");
  }
  if (x.off !== x.size) throw new WErr("BAD_REQUEST", `file incomplete: ${x.off} of ${x.size} bytes`);
  xfers.delete(id);
  const root = await opfs();
  await x.w.close();
  if (x.h.hex() !== x.sha) {
    await root.removeEntry(x.name).catch(() => {});
    throw new WErr("HASH_MISMATCH", "the file arrived damaged, send it again");
  }
  const final = await unique(x.path);
  const [d, name] = splitPath(final);
  const fh = await (await dirOf(d, true)).getFileHandle(name, { create: true });
  const src = await (await root.getFileHandle(x.name)).getFile();
  const w = await fh.createWritable();
  await src.stream().pipeTo(w);
  await root.removeEntry(x.name).catch(() => {});
  remember(id, final, x.size);
  if (show_.file) newerOf(show_.file).then((n) => { if (n !== show_.newer) { show_.newer = n; changed(); } });
  return { path: final, again: false };
}

// hashOf reads a file once for its SHA-256; it is kept while unchanged.
const sums = new Map();
async function hashOf(rel, f) {
  const k = `${rel}\0${f.size}\0${f.lastModified}`;
  if (sums.has(k)) return sums.get(k);
  const h = new Sha256();
  for (let o = 0; o < f.size; o += 4 << 20) h.update(new Uint8Array(await f.slice(o, o + (4 << 20)).arrayBuffer()));
  const s = h.hex();
  sums.set(k, s);
  return s;
}

async function download(link, m, a) {
  const rel = clean(a.path);
  const f = await (await fileOf(rel)).getFile();
  const off0 = Number(a.offset) || 0;
  if (off0 < 0 || off0 > f.size) return fail(m, "BAD_REQUEST", "bad offset");
  const sha = await hashOf(rel, f);
  await link.send(ok(m, { size: f.size, sha256: sha }));
  (async () => {
    let off = off0;
    for (;;) {
      if (!link.open) return;
      // Wait while the socket is full: the relay and the channel buffer.
      while (link.open && link.buffered() > (2 << 20)) await sleep(20);
      const b = new Uint8Array(await f.slice(off, off + CHUNK).arrayBuffer());
      const last = off + b.length >= f.size;
      await link.send({ v: VERSION, t: "file.data", id: m.id, data: { offset: off, data: b64(b), ...(last ? { last: true } : {}) } });
      off += b.length;
      if (last) return;
    }
  })().catch(() => link.send(fail(m, "IO", "read failed")));
  return null;
}

async function mkdir(rel) {
  rel = clean(rel);
  await dirOf(rel, true);
  return rel;
}

const inUse = (rel) => show_.file && (show_.file === rel || show_.file.startsWith(rel + "/") || (show_.kind === "images" && rel.startsWith(show_.file + "/")));

// moveTo moves a file (or, where the browser can, a folder) and never
// overwrites: the caller picks a free name.
async function moveTo(from, to) {
  const [fd, fname] = splitPath(from);
  const [td, tname] = splitPath(to);
  const src = await (await dirOf(fd, false)).getFileHandle(fname).catch(() => null)
    || await (await dirOf(fd, false)).getDirectoryHandle(fname).catch(() => null);
  if (!src) throw new WErr("NOT_FOUND", "not found: " + from);
  const dst = await dirOf(td, true);
  if (typeof src.move === "function") {
    try { await src.move(dst, tname); return; } catch {}
  }
  if (src.kind !== "file") throw new WErr("UNSUPPORTED", "this browser cannot move folders");
  const w = await (await dst.getFileHandle(tname, { create: true })).createWritable();
  await (await src.getFile()).stream().pipeTo(w);
  await (await dirOf(fd, false)).removeEntry(fname);
}

async function rename(from, to) {
  from = clean(from);
  to = clean(to);
  if (inUse(from)) throw new WErr("IN_USE", "the file is playing");
  if (!(await exists(from))) throw new WErr("NOT_FOUND", "not found: " + from);
  if (await exists(to)) throw new WErr("BAD_REQUEST", `"${to}" already exists`);
  await moveTo(from, to);
  return to;
}

// remove keeps what it deletes in .waymark/deleted, the page's Recycle Bin:
// a page cannot reach the system one.
async function remove(rel) {
  rel = clean(rel);
  if (inUse(rel)) throw new WErr("IN_USE", "the file is playing");
  if (!(await exists(rel))) throw new WErr("NOT_FOUND", "not found: " + rel);
  const [, name] = splitPath(rel);
  const stamp = new Date().toISOString().replace(/[:.]/g, "-");
  await moveTo(rel, `${INTERNAL}/deleted/${stamp} ${name}`);
}

// ---------- the presentation ----------
const show_ = { file: "", url: "", urls: [], kind: "", media: null, slide: 0, slides: 0, black: false, sha: "", newer: "" };
const EMPTY = { file: "", url: "", urls: [], kind: "", media: null, slide: 0, slides: 0, black: false, sha: "", newer: "" };
const IMG = /\.(jpe?g|png|webp|gif)$/i, VID = /\.(mp4|m4v|webm)$/i, PDF = /\.pdf$/i;
const MAX_PICTURES = 1000;

function forgetShow() {
  if (show_.url) URL.revokeObjectURL(show_.url);
  for (const u of show_.urls) URL.revokeObjectURL(u);
  Object.assign(show_, { ...EMPTY, urls: [] });
}

// pictures are the picture files of one folder, in name order (2 before 10).
async function pictures(rel) {
  const d = await dirOf(rel, false);
  const list = [];
  for await (const h of d.values()) {
    if (h.kind === "file" && IMG.test(h.name)) list.push(h);
    if (list.length > MAX_PICTURES) throw new WErr("TOO_LARGE", `more than ${MAX_PICTURES} pictures in one folder`);
  }
  list.sort((a, b) => a.name.localeCompare(b.name, undefined, { numeric: true, sensitivity: "base" }));
  return Promise.all(list.map(async (h) => URL.createObjectURL(await h.getFile())));
}

async function presCmd(cmd, a) {
  switch (cmd) {
    case "pres.open": {
      const rel = clean(a.path);
      let folder = false;
      if (!PDF.test(rel) && !IMG.test(rel) && !VID.test(rel)) {
        try { await dirOf(rel, false); folder = true; } catch {}
        if (!folder) throw new WErr("FILE_TYPE", "Agent Lite shows PDF, pictures, a folder of pictures, mp4 and webm");
      }
      if (folder) {
        const urls = await pictures(rel);
        if (!urls.length) throw new WErr("FILE_TYPE", "there are no pictures in this folder");
        forgetShow();
        Object.assign(show_, { file: rel, urls, kind: "images" });
        await viewer.open("", { kind: "images", urls });
        break;
      }
      const f = await (await fileOf(rel)).getFile();
      forgetShow();
      const url = URL.createObjectURL(f);
      if (IMG.test(rel)) {
        Object.assign(show_, { file: rel, urls: [url], kind: "images" });
        await viewer.open("", { kind: "images", urls: [url] });
      } else if (VID.test(rel)) {
        Object.assign(show_, { file: rel, url, kind: "video", media: { pos: 0, dur: 0, playing: false, vol: 1, full: true } });
        await viewer.open(url, { kind: "video" });
      } else {
        Object.assign(show_, { file: rel, url, kind: "slides" });
        await viewer.open(url);
        if (!show_.slides) throw new WErr("IO", "the PDF did not open");
      }
      hashOf(rel, f).then((s) => { if (show_.file === rel) { show_.sha = s; changed(); } });
      newerOf(rel).then((n) => { if (show_.file === rel) { show_.newer = n; changed(); } });
      break;
    }
    case "pres.media":
      needShow();
      if (show_.kind !== "video") throw new WErr("BAD_REQUEST", "no video is open");
      viewer.media(a);
      break;
    case "pres.pointer":
      needShow();
      if (!(a.x >= 0 && a.x <= 1 && a.y >= 0 && a.y <= 1)) throw new WErr("BAD_REQUEST", "the pointer goes from 0 to 1 across the slide");
      viewer.pointer(a.x, a.y, !!a.on);
      return null; // no new state for a pointer move
    case "pres.speaker":
      throw new WErr("UNSUPPORTED", "Agent Lite has no programme");
    case "pres.start":
      needShow();
      viewer.command("start", a.from | 0);
      show_.black = false;
      fullScreen();
      break;
    case "pres.next": needShow(); viewer.command("next"); show_.black = false; break;
    case "pres.prev": needShow(); viewer.command("prev"); show_.black = false; break;
    case "pres.goto": needShow(); viewer.command("goto", a.slide | 0); show_.black = false; break;
    case "pres.black": needShow(); viewer.command("black", !!a.on); show_.black = !!a.on; break;
    case "pres.end": viewer.command("end"); show_.black = false; leaveFullScreen(); break;
    case "pres.close":
      viewer.command("close");
      forgetShow();
      leaveFullScreen();
      break;
    default:
      throw new WErr("UNKNOWN_COMMAND", "unknown command");
  }
  changed();
  return state();
}
function needShow() { if (!show_.file) throw new WErr("BAD_REQUEST", "no presentation is open"); }

// A page may go full screen only from a key or a click on it, not from a
// command that came over the network: the hint says F11.
function fullScreen() {
  document.documentElement.requestFullscreen?.().catch(() => {});
  $("vHint").textContent = document.fullscreenElement ? "" : W("fsHint");
}
function leaveFullScreen() { if (document.fullscreenElement) document.exitFullscreen().catch(() => {}); }

async function preview(n) {
  const url = await viewer.thumb(n, 480);
  if (!url) return { slide: n };
  return { slide: n, image: url.slice(url.indexOf(",") + 1), mime: "image/jpeg" };
}

viewer.init({
  report(n, total) { show_.slide = n; show_.slides = total; changed(); },
  localEnd() { viewer.command("end"); show_.black = false; leaveFullScreen(); changed(); },
  media(pos, dur, playing, vol, muted) { if (show_.kind === "video") { show_.media = { pos, dur, playing, vol, muted, full: true }; changed(); } },
});

// ---------- keep the screen on while connected ----------
let lock = null;
async function keepAwake() {
  if (lock || !navigator.wakeLock || document.visibilityState !== "visible") return;
  try { lock = await navigator.wakeLock.request("screen"); lock.onrelease = () => (lock = null); } catch {}
}
document.addEventListener("visibilitychange", () => { if (cur) keepAwake(); });

// ---------- screens ----------
function show(id) {
  for (const s of ["sOld", "sSetup", "sSas", "sLive"]) $(s).hidden = s !== id;
}
function msg(id, text, kind = "err") {
  const m = $(id);
  m.className = "msg " + kind;
  m.textContent = text || "";
  m.hidden = !text;
}
function defaultName() {
  const ua = navigator.userAgent;
  return /Windows/.test(ua) ? "Windows laptop" : /Mac/.test(ua) ? "Mac" : /CrOS/.test(ua) ? "Chromebook" : /Linux/.test(ua) ? "Linux laptop" : "Agent Lite";
}

function goLive() {
  gone = false;
  show("sLive");
  renderLive();
  liveLoop();
}

function renderLive() {
  if (!P || $("sLive").hidden) return;
  $("liveTitle").textContent = W("liveOn", P.name);
  const st = $("liveState");
  if (gone) { st.className = "msg err"; st.textContent = W("stGone"); }
  else if (cur) { st.className = "msg ok"; st.textContent = W("ready"); }
  else { st.className = "msg info"; st.textContent = W("stBack"); }
  $("kvLink").textContent = cur ? (cur.kind === "relay" ? W("stRelay") : W("stDirect")) : "—";
  $("kvRole").textContent = T("role_" + P.role);
  $("kvFile").textContent = show_.file ? `${show_.file.split("/").pop()}${show_.slides ? ` · ${show_.slide} / ${show_.slides}` : ""}` : W("noFile");
  $("folderName").textContent = dir ? dir.name : W("folderNone");
  $("btnFolderAgain").hidden = !!dir || $("btnFolderAgain").hidden;
  $("topStatus").textContent = cur ? "●" : "○";
  $("topStatus").title = st.textContent;
}

function forget() {
  cur?.send({ v: VERSION, t: "bye" });
  const c = cur;
  cur = null;
  c?.close();
  P = null;
  store.del("lite");
  holder = false;
  show("sSetup");
}

function relabel() {
  applyI18n();
  document.querySelectorAll("[data-l]").forEach((el) => (el.textContent = W(el.dataset.l)));
  $("btnLang").textContent = lang() === "el" ? "EN" : "EL";
  renderLive();
}

function boot() {
  setLang(store.get("lang", (navigator.language || "el").startsWith("el") ? "el" : "en"));
  const theme = (t) => { document.documentElement.dataset.theme = t === "light" ? "light" : "dark"; store.set("theme", t); };
  theme(store.get("theme", "dark"));
  relabel();
  $("btnLang").onclick = () => { setLang(lang() === "el" ? "en" : "el"); store.set("lang", lang()); relabel(); };
  $("btnTheme").onclick = () => theme(document.documentElement.dataset.theme === "dark" ? "light" : "dark");
  if (typeof window.showDirectoryPicker !== "function" || !crypto.subtle) { show("sOld"); return; }
  $("btnPair").onclick = () => pair().catch((e) => msg("setupMsg", String(e?.message || e)));
  $("codeIn").onkeydown = (e) => { if (e.key === "Enter") $("btnPair").click(); };
  $("btnAccept").onclick = () => accept();
  $("btnReject").onclick = reject;
  $("btnFolder").onclick = pickFolder;
  $("btnFolderAgain").onclick = folderAgain;
  $("btnForget").onclick = forget;
  let setup = {};
  try { setup = JSON.parse(store.get("lite.setup", "{}")); } catch {}
  $("nameIn").value = setup.me || defaultName();
  $("relayUrlIn").value = setup.url ? setup.url.replace(/^wss:\/\//, "https://") : "";
  $("relayKeyIn").value = store.get("lite.relayKey", "");
  const q = new URLSearchParams(location.hash.slice(1));
  if (q.get("code")) $("codeIn").value = q.get("code");
  loadFolder().finally(renderLive);
  loadP();
  if (P && P.relay?.room) goLive();
  else show("sSetup");
}

boot();
