// Drives remote/ inside the Android app's WebView for android_test.go, over
// the DevTools protocol of a debug APK.
// Args: <DevTools URL> <file for the return code>
import { createRequire } from "module";
import { writeFileSync } from "fs";
const require = createRequire(import.meta.url);
const { chromium } = require("playwright");

const [cdp, codeFile] = process.argv.slice(2);
const log = (...a) => console.log(...a);

let browser;
for (let i = 0; i < 30 && !browser; i++) {
  try {
    browser = await chromium.connectOverCDP(cdp, { timeout: 10000 });
  } catch (e) {
    if (i === 29) throw e;
    await new Promise((r) => setTimeout(r, 1000));
  }
}
let page;
for (let i = 0; i < 60 && !page; i++) {
  for (const c of browser.contexts()) {
    for (const p of c.pages()) if (p.url().includes("appassets.androidplatform.net/remote/")) page = p;
  }
  if (!page) await new Promise((r) => setTimeout(r, 500));
}
if (!page) throw new Error("no Waymark page in the WebView");
page.on("console", (m) => log("console:", m.text()));
page.on("pageerror", (e) => log("pageerror:", e.message));
const ua = await page.evaluate(() => navigator.userAgent);
log("ua", ua);
await page.waitForSelector("#nameInput", { timeout: 30000 });
await page.fill("#nameInput", "Emulator");
await page.click("#btnSetup");
await page.waitForFunction(() => /^[0-9A-Z]{4}-[0-9A-Z]{4}-[0-9A-Z]{4}$/.test(document.getElementById("retCode").textContent), null, { timeout: 30000 });
const code = await page.textContent("#retCode");
if (page.url().includes("WM1.")) throw new Error("token left in the address bar");
writeFileSync(codeFile, code);
log("code", code);
await page.waitForTimeout(500);
await page.click("#btnConnect");
await page.waitForSelector("#sLive:not([hidden])", { timeout: 60000 });
const sas = (await page.textContent("#sasNum")).trim();
log("sas", sas);
await page.click("#btnTake");
await page.waitForSelector("#btnRelease:not([hidden])", { timeout: 15000 });
await page.click("#tabFiles");
await page.waitForSelector('tr[data-path="talk.pdf"]', { timeout: 15000 });
await page.click('tr[data-path="talk.pdf"] [data-act=open]');
await page.waitForSelector("#panePres:not([hidden])", { timeout: 15000 });
await page.click("#bStart");
await page.waitForFunction(() => document.getElementById("cSlide").textContent === "1 / 5", null, { timeout: 15000 });
await page.click("#bNext");
await page.waitForFunction(() => document.getElementById("cSlide").textContent === "2 / 5", null, { timeout: 15000 });
const slide = await page.textContent("#cSlide");
log(JSON.stringify({ SAS: sas, Slide: slide, UA: ua }));
process.exit(0);
