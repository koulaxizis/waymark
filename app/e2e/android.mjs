// Drives remote/ inside the Android app's WebView for android_test.go and
// scripts/android-smoke.sh, over the DevTools protocol a debug APK opens.
// Plain CDP (Node's own fetch and WebSocket): Playwright cannot attach to a
// WebView over CDP.
// Args: <DevTools URL> <file for the return code>   pair, connect, Next
//       <DevTools URL> --check                      the start screen is there
import { writeFileSync } from "fs";

const [base, codeFile] = process.argv.slice(2);
const log = (...a) => console.log(...a);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

let target;
for (let i = 0; i < 60 && !target; i++) {
  try {
    const list = await (await fetch(base + "/json/list")).json();
    target = list.find((t) => t.type === "page" && t.url.includes(process.env.WM_PAGE_MATCH || "appassets.androidplatform.net/remote/"));
  } catch {}
  if (!target) await sleep(500);
}
if (!target) throw new Error("no Waymark page in the WebView");

const ws = new WebSocket(target.webSocketDebuggerUrl);
await new Promise((ok, bad) => {
  ws.onopen = ok;
  ws.onerror = () => bad(new Error("DevTools WebSocket failed"));
});
let seq = 0;
const waiting = new Map();
ws.onmessage = (m) => {
  const msg = JSON.parse(m.data);
  if (msg.id && waiting.has(msg.id)) {
    waiting.get(msg.id)(msg);
    waiting.delete(msg.id);
  } else if (msg.method === "Runtime.consoleAPICalled") {
    log("console:", msg.params.args.map((a) => a.value ?? a.description ?? "").join(" "));
  } else if (msg.method === "Runtime.exceptionThrown") {
    log("pageerror:", msg.params.exceptionDetails?.exception?.description || msg.params.exceptionDetails?.text);
  }
};
const send = (method, params = {}) =>
  new Promise((ok) => {
    const id = ++seq;
    waiting.set(id, ok);
    ws.send(JSON.stringify({ id, method, params }));
  });
const js = async (expr) => {
  const r = await send("Runtime.evaluate", { expression: expr, returnByValue: true, awaitPromise: true });
  if (r.result?.exceptionDetails) throw new Error(`${expr}: ${r.result.exceptionDetails.exception?.description || r.result.exceptionDetails.text}`);
  return r.result?.result?.value;
};
const waitFor = async (expr, ms, what) => {
  const end = Date.now() + ms;
  while (Date.now() < end) {
    if (await js(expr)) return;
    await sleep(200);
  }
  throw new Error(`timed out after ${ms} ms: ${what || expr}`);
};
const q = (sel) => `document.querySelector(${JSON.stringify(sel)})`;
const visible = (sel) => `(() => { const e = ${q(sel)}; return !!e && !e.closest("[hidden]") && e.getClientRects().length > 0; })()`;
const click = async (sel) => {
  await waitFor(visible(sel), 15000, "visible " + sel);
  await js(`${q(sel)}.click()`);
};
const fill = (sel, v) =>
  js(`(() => { const e = ${q(sel)}; e.value = ${JSON.stringify(v)}; e.dispatchEvent(new Event("input", { bubbles: true })); e.dispatchEvent(new Event("change", { bubbles: true })); })()`);
const text = (sel) => js(`(${q(sel)}?.textContent || "").trim()`);

await send("Runtime.enable");
const ua = await js("navigator.userAgent");
log("ua", ua);
if (codeFile === "--check") {
  // Opened from the launcher, with no QR: the start screen.
  await waitFor(`${visible("#sStart")} || ${visible("#sSetup")}`, 30000, "the start screen");
  const title = await js("document.title");
  const screen = await js(`${visible("#sStart")} ? "start" : "setup"`);
  log(JSON.stringify({ Title: title, Screen: screen, UA: ua }));
  process.exit(0);
}
await waitFor(visible("#nameInput"), 30000, "the setup screen");

await fill("#nameInput", "Emulator");
await click("#btnSetup");
await waitFor(`/^[0-9A-Z]{4}-[0-9A-Z]{4}-[0-9A-Z]{4}$/.test(${q("#retCode")}?.textContent || "")`, 30000, "the return code");
const code = await text("#retCode");
if ((await js("location.href")).includes("WM1.")) throw new Error("token left in the address bar");
writeFileSync(codeFile, code);
log("code", code);
await sleep(500);
await click("#btnConnect");
await waitFor(visible("#sLive"), 60000, "connected (live screen)");
const sas = await text("#sasNum");
log("sas", sas);
await click("#btnTake");
await waitFor(visible("#btnRelease"), 15000, "the control key");
await click("#tabFiles");
await waitFor(`!!${q('tr[data-path="talk.pdf"]')}`, 15000, "talk.pdf in the list");
await click('tr[data-path="talk.pdf"] [data-act=open]');
await waitFor(visible("#panePres"), 15000, "the presentation pane");
await click("#bStart");
await waitFor(`${q("#cSlide")}?.textContent === "1 / 5"`, 15000, "slide 1 / 5");
await click("#bNext");
await waitFor(`${q("#cSlide")}?.textContent === "2 / 5"`, 15000, "slide 2 / 5");
const slide = await text("#cSlide");
log(JSON.stringify({ SAS: sas, Slide: slide, UA: ua }));
process.exit(0);
