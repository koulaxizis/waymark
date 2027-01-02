// Drives remote/ in headless Chromium for browser_test.go.
// Args: <QR url> <file for the return code> <file to upload> <download dir>
import { createRequire } from "module";
import { writeFileSync } from "fs";
import { join } from "path";
const require = createRequire(import.meta.url);
const { chromium } = require("playwright");

const [url, codeFile, upFile, outDir] = process.argv.slice(2);
const log = (...a) => console.log(...a);
const browser = await chromium.launch({
  args: ["--use-fake-ui-for-media-stream", "--use-fake-device-for-media-stream"],
});
try {
  const ctx = await browser.newContext({ acceptDownloads: true, permissions: ["camera"], bypassCSP: true });
  const page = await ctx.newPage();
  // WM_SHOTS=<dir> keeps phone-size screenshots of each step.
  const shots = process.env.WM_SHOTS;
  if (shots) await page.setViewportSize({ width: 390, height: 844 });
  const shot = async (n) => shots && page.screenshot({ path: join(shots, n + ".png"), fullPage: true });
  page.on("console", (m) => log("console:", m.text()));
  page.on("pageerror", (e) => log("pageerror:", e.message));
  await page.goto(url);
  await shot("1-setup");
  await page.fill("#nameInput", "Test phone");
  if (process.env.WM_RELAY_URL) {
    await page.click("#relayFold summary");
    await page.fill("#relayUrlIn", process.env.WM_RELAY_URL);
    await page.fill("#relayKeyIn", process.env.WM_RELAY_KEY || "");
  }
  await page.click("#btnSetup");
  await page.waitForFunction(() => /^[0-9A-Z]{4}-[0-9A-Z]{4}-[0-9A-Z]{4}$/.test(document.getElementById("retCode").textContent), null, { timeout: 15000 });
  const code = await page.textContent("#retCode");
  if (page.url().includes("WM1.")) throw new Error("token left in the address bar");
  await shot("2-code");
  writeFileSync(codeFile, code);
  log("code", code);
  await page.waitForTimeout(500);
  await page.click("#btnConnect");
  await page.waitForSelector("#sLive:not([hidden])", { timeout: 30000 });
  const sas = (await page.textContent("#sasNum")).trim();
  log("sas", sas);
  log("live");
  await page.click("#btnTake");
  await page.waitForSelector("#btnRelease:not([hidden])", { timeout: 10000 });
  // Files: upload, then open the PDF.
  await page.click("#tabFiles");
  await page.waitForSelector('tr[data-path="talk.pdf"]', { timeout: 10000 });
  await page.setInputFiles("#fUpload", upFile);
  await page.waitForSelector('tr[data-path="notes.txt"]', { timeout: 30000 });
  log("uploaded");
  await shot("4-files");
  const dl = page.waitForEvent("download", { timeout: 30000 });
  await page.click('tr[data-path="big.bin"] [data-act=get]');
  const d = await dl;
  await d.saveAs(join(outDir, "big.bin"));
  log("downloaded");
  await page.click('tr[data-path="talk.pdf"] [data-act=open]');
  await page.waitForSelector("#panePres:not([hidden])");
  await page.click("#bStart");
  await page.waitForFunction(() => document.getElementById("cSlide").textContent === "1 / 5", null, { timeout: 10000 });
  await page.click("#bNext");
  await page.waitForFunction(() => document.getElementById("cSlide").textContent === "2 / 5", null, { timeout: 10000 });
  const slide = await page.textContent("#cSlide");
  // The slide now and the next one, with the notes of this one (Β2).
  await page.waitForFunction(() => document.getElementById("pvNotes").textContent === "Notes for slide 2" && document.getElementById("pvNextNo").textContent === "3", null, { timeout: 10000 });
  const notes = await page.textContent("#pvNotes");
  // The talk timer counts down (Β1).
  await page.click("#tStart");
  await page.waitForFunction(() => document.getElementById("tClock").textContent !== "20:00", null, { timeout: 5000 });
  const timer = await page.textContent("#tClock");
  // The presentation check of the open file (0.2).
  await page.click("#bCheck");
  await page.waitForFunction(() => document.querySelectorAll("#chkList li").length > 0, null, { timeout: 15000 });
  const check = String(await page.evaluate(() => document.querySelectorAll("#chkList li.lv-ok").length));
  // The laser (Β3): hold a finger on the slide, move it, let go.
  await page.waitForSelector("#pvLaser:not([disabled])", { timeout: 10000 });
  await page.click("#pvLaser");
  const lb = await page.locator("#pvNow").boundingBox();
  await page.mouse.move(lb.x + lb.width * 0.25, lb.y + lb.height * 0.5);
  await page.mouse.down();
  await page.mouse.move(lb.x + lb.width * 0.75, lb.y + lb.height * 0.5, { steps: 5 });
  await page.mouse.up();
  await page.click("#pvLaser");
  // A short message (Β6) comes back from the Agent, marked as mine.
  await page.click("#msgBox summary");
  await page.fill("#msgText", "Ο επόμενος ομιλητής είναι έτοιμος");
  await page.click("#msgSend");
  await page.waitForFunction(() => /έτοιμος/.test(document.querySelector("#msgList li.mine")?.textContent || ""), null, { timeout: 10000 });
  const msg = (await page.textContent("#msgList li.mine .text")).trim();
  await page.click("#msgBox summary");
  // The programme (11) with how ready each file is (Β5); the PDF that is
  // already there is checked by itself (12); Next speaker sets the timer.
  await page.click("#tabProg");
  await page.click("#progEdit");
  await page.fill("#progText", 'Ώρα;Ομιλητής;Θέμα;Αρχείο;Λεπτά\n09:00;Μαρία Π.;"Άνοιγμα; καλωσόρισμα";talk.pdf;15\n9.20;Γιώργος Κ.;;missing.pptx;20\n');
  await page.click("#progSave");
  await page.waitForFunction(() => {
    const r = [...document.querySelectorAll("#progRows [data-ready]")].map((e) => e.dataset.ready);
    return r.length === 2 && r[0] !== "checking";
  }, null, { timeout: 20000 });
  const ready = await page.evaluate(() => [...document.querySelectorAll("#progRows [data-ready]")].map((e) => e.dataset.ready).join(","));
  await shot("5d-programme");
  await page.click("#progNext");
  await page.waitForFunction(() => document.querySelector("#progRows tr.now") && document.getElementById("tMin").value === "15", null, { timeout: 10000 });
  const speaker = (await page.textContent("#progNow")).trim();
  const timerMin = await page.inputValue("#tMin");
  // Clear programme (Proposal 14): the first press asks, the second deletes.
  // One programme write a second per Controller (ProgEvery), so wait.
  await page.click("#progClear");
  await page.waitForTimeout(1200);
  await page.click("#progClear");
  await page.waitForFunction(() => !document.querySelector("#progRows [data-ready]") && document.getElementById("progClear").hidden, null, { timeout: 10000 });
  await page.click("#tabPres");
  await shot("5-pres");
  // The Agent's screen, as snapshots (0.2).
  await page.click("#tabScreen");
  await page.waitForFunction(() => !document.getElementById("scrImg").hidden && document.getElementById("scrInfo").textContent, null, { timeout: 10000 });
  const screen = await page.textContent("#scrInfo");
  await shot("5b-screen");
  // Full control (0.3): ask, the presenter allows, the live picture draws,
  // and a click, typing, a shortcut, Greek text and a right click arrive.
  await page.click("#btnLive");
  await page.waitForSelector("#liveWrap:not([hidden])", { timeout: 40000 });
  await page.waitForFunction(() => /×/.test(document.getElementById("liveInfo").textContent), null, { timeout: 10000 });
  const live = await page.textContent("#liveInfo");
  const painted = await page.evaluate(() => {
    const c = document.getElementById("liveCanvas");
    const d = c.getContext("2d").getImageData(Math.floor(c.width / 2), Math.floor(c.height / 2), 1, 1).data;
    return d[2] > 80 && d[3] === 255;
  });
  if (!painted) throw new Error("the live picture was not drawn");
  await page.locator("#liveCanvas").scrollIntoViewIfNeeded();
  const box = await page.locator("#liveCanvas").boundingBox();
  await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2);
  await page.keyboard.type("Hi 1!");
  await page.keyboard.press("Control+c");
  await page.fill("#liveText", "Γειά σου");
  await page.press("#liveText", "Enter");
  // Typing in the text box scrolled the page: measure the picture again.
  const box2 = await page.locator("#liveCanvas").boundingBox();
  await page.mouse.click(box2.x + box2.width / 4, box2.y + box2.height / 4, { button: "right" });
  // The shared clipboard (idea 22): first copy the laptop's, then send
  // ours. The page's clipboard is a stand-in, as headless Chromium has none.
  await page.evaluate(() => {
    window.__clip = "";
    Object.defineProperty(navigator, "clipboard", { configurable: true, value: {
      readText: async () => "Πρόχειρο του χειριστή\nδεύτερη γραμμή",
      writeText: async (t) => { window.__clip = t; },
    } });
  });
  await page.waitForSelector("#liveClip:not([hidden])", { timeout: 10000 });
  await page.click("#liveClipGet");
  await page.waitForFunction(() => window.__clip, null, { timeout: 10000 });
  const clipGot = await page.evaluate(() => window.__clip);
  await page.waitForTimeout(600);
  await page.click("#liveClipSend");
  await page.waitForFunction(() => /36/.test(document.getElementById("liveStatus").textContent), null, { timeout: 10000 });
  await page.waitForTimeout(800);
  await shot("5c-live");
  await page.click("#btnLiveEnd");
  await page.waitForSelector("#liveWrap[hidden]", { state: "attached", timeout: 10000 });
  await page.waitForSelector("#btnLive:not([hidden])", { timeout: 10000 });
  const liveEnd = "ended";
  await page.click("#tabPres");
  // A reload drops the link; the page comes back by itself with the key it
  // kept, no QR, and the presenter still holds the control.
  await page.reload();
  await page.waitForSelector("#sLive:not([hidden])", { timeout: 10000 });
  await page.waitForSelector("#topStatus .status.ok", { timeout: 60000 });
  await page.waitForFunction(() => document.getElementById("cSlide").textContent === "2 / 5", null, { timeout: 10000 });
  log("resumed:", await page.textContent("#topStatus"));
  await page.click("#bNext");
  await page.waitForFunction(() => document.getElementById("cSlide").textContent === "3 / 5", null, { timeout: 10000 });
  const resumed = await page.textContent("#cSlide");
  await shot("6-resumed");
  // Every direct way gone: the page knows only an address that never
  // answers, so it comes back over the relay.
  let relayed = "", relayNotes = "";
  if (process.env.WM_RELAY_URL) {
    await page.evaluate(() => {
      const r = JSON.parse(localStorage.getItem("wm.resume"));
      r.ips = ["192.0.2.1"];
      r.port = 9;
      localStorage.setItem("wm.resume", JSON.stringify(r));
    });
    await page.reload();
    await page.waitForSelector("#sLive:not([hidden])", { timeout: 10000 });
    await page.waitForFunction(() => /relay/i.test(document.getElementById("topStatus").textContent) && document.querySelector("#topStatus .status.ok"), null, { timeout: 60000 });
    log("relayed:", await page.textContent("#topStatus"));
    await page.waitForFunction(() => document.getElementById("cSlide").textContent === "3 / 5", null, { timeout: 10000 });
    await page.click("#bNext");
    await page.waitForFunction(() => document.getElementById("cSlide").textContent === "4 / 5", null, { timeout: 10000 });
    relayed = await page.textContent("#cSlide");
    await page.waitForFunction(() => document.getElementById("pvNotes").textContent === "Notes for slide 4", null, { timeout: 15000 });
    relayNotes = await page.textContent("#pvNotes");
    await shot("7-relay");
  }
  // No network and no relay: the Android app comes back over Bluetooth
  // (0.2). A stand-in for the app's bridge carries the stream over a
  // WebSocket to the test, which hands it to the Agent's Bluetooth door.
  let bt = "";
  if (process.env.WM_BT_PROXY) {
    await page.addInitScript((proxy) => {
      const socks = new Map();
      let n = 0;
      const b64 = (buf) => { let s = ""; new Uint8Array(buf).forEach((c) => (s += String.fromCharCode(c))); return btoa(s); };
      window.WaymarkAndroid = {
        btSupported: () => true,
        btOpen(addr) {
          const id = ++n;
          const ws = new WebSocket(proxy + "?addr=" + encodeURIComponent(addr));
          ws.binaryType = "arraybuffer";
          ws.onopen = () => window.wmBT(id, "open", "");
          ws.onmessage = (e) => window.wmBT(id, "data", b64(e.data));
          ws.onclose = () => window.wmBT(id, "close", "");
          socks.set(id, ws);
          return id;
        },
        btSend(id, b) { const ws = socks.get(id); if (!ws || ws.readyState !== 1) return false; ws.send(Uint8Array.from(atob(b), (c) => c.charCodeAt(0))); return true; },
        btClose(id) { socks.get(id)?.close(); },
        keepAwake() {},
      };
    }, process.env.WM_BT_PROXY);
    await page.evaluate(() => {
      localStorage.removeItem("wm.relay");
      const r = JSON.parse(localStorage.getItem("wm.resume"));
      if (!r.bt) throw new Error("the Agent never gave its Bluetooth address");
      r.ips = ["192.0.2.1"];
      r.port = 9;
      localStorage.setItem("wm.resume", JSON.stringify(r));
    });
    await page.reload();
    await page.waitForSelector("#sLive:not([hidden])", { timeout: 10000 });
    await page.waitForFunction(() => /Bluetooth/.test(document.getElementById("topStatus").textContent) && document.querySelector("#topStatus .status.ok"), null, { timeout: 60000 });
    log("bluetooth:", await page.textContent("#topStatus"));
    await page.waitForFunction(() => document.getElementById("cSlide").textContent === "4 / 5", null, { timeout: 10000 });
    await page.click("#bNext");
    await page.waitForFunction(() => document.getElementById("cSlide").textContent === "5 / 5", null, { timeout: 10000 });
    bt = await page.textContent("#cSlide");
    await shot("8-bluetooth");
  }
  // No internet at all: the page still loads from the files it kept (0.3b).
  await page.waitForFunction(() => navigator.serviceWorker && navigator.serviceWorker.controller, null, { timeout: 15000 });
  await ctx.setOffline(true);
  await page.reload();
  await page.waitForFunction(() => document.getElementById("topStatus") && document.querySelector("[data-i18n]")?.textContent, null, { timeout: 15000 });
  const offline = (await page.title()) || "loaded";
  await ctx.setOffline(false);
  log(JSON.stringify({ SAS: sas, Slide: slide, Resumed: resumed, Relayed: relayed, Notes: notes, RelayNotes: relayNotes, Timer: timer, Screen: screen, Check: check, Bluetooth: bt, Live: live, LiveEnd: liveEnd, Msg: msg, Ready: ready, Speaker: speaker, TimerMin: timerMin, Offline: offline, ClipGot: clipGot }));
} finally {
  await browser.close();
}
