// Drives remote/lite/ in headless Chromium for lite_test.go.
// Args: <page url> <Lite code> <relay url> <relay key> <out dir>
// Writes <out>/sas.txt once it accepts, and ends when <out>/stop appears.
import { createRequire } from "module";
import { existsSync, writeFileSync } from "fs";
import { join } from "path";
const require = createRequire(import.meta.url);
const { chromium } = require("playwright");

const [url, code, relayURL, relayKey, outDir] = process.argv.slice(2);
const log = (...a) => console.log(...a);
const shots = process.env.WM_SHOTS;
// Chromium hides host addresses behind mDNS names unless told not to; the
// Controller resolves those on a real network, not in a container.
const browser = await chromium.launch({ args: ["--disable-features=WebRtcHideLocalIpsWithMdns"] });
try {
  // bypassCSP: a waitForFunction that polls more than once is run with eval,
  // which the page's own policy refuses.
  const ctx = await browser.newContext({ bypassCSP: true });
  const page = await ctx.newPage();
  const shot = async (n) => shots && page.screenshot({ path: join(shots, "lite-" + n + ".png"), fullPage: true });
  // A folder picker cannot be clicked headless: hand out a folder of the
  // page's private storage instead, which has the same interface.
  await page.addInitScript(() => {
    window.showDirectoryPicker = async () => (await navigator.storage.getDirectory()).getDirectoryHandle("folder", { create: true });
  });
  page.on("console", (m) => log("console:", m.text()));
  page.on("pageerror", (e) => log("pageerror:", e.message));
  await page.goto(url);
  await shot("1-setup");
  await page.fill("#codeIn", code);
  await page.fill("#nameIn", "Lite laptop");
  await page.fill("#relayUrlIn", relayURL);
  await page.fill("#relayKeyIn", relayKey);
  // The Controller may not wait in the room yet: try until it does.
  for (let i = 0; ; i++) {
    await page.click("#btnPair");
    try {
      await page.waitForSelector("#sSas:not([hidden])", { timeout: 4000 });
      break;
    } catch (e) {
      if (i === 10) throw e;
    }
  }
  const sas = (await page.textContent("#sasNum")).trim();
  await shot("2-sas");
  await page.click("#btnAccept");
  await page.waitForSelector("#sLive:not([hidden])");
  await page.click("#btnFolder");
  await page.waitForFunction(() => document.getElementById("folderName").textContent === "folder");
  writeFileSync(join(outDir, "sas.txt"), sas);
  log("paired, check number", sas);
  await shot("3-live");
  let showShot = false;
  while (!existsSync(join(outDir, "stop"))) {
    await page.waitForTimeout(200);
    if (!showShot && (await page.isVisible("#viewer"))) { showShot = true; await page.waitForTimeout(500); await shot("4-show"); }
  }
  log("link:", await page.textContent("#kvLink"));
} finally {
  await browser.close();
}
