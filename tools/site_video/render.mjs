// Renders the Waymark Remote presentation video from stage.html.
//
//   cd <repo> && python3 -m http.server 8765 &     (serves the repo root)
//   node tools/site_video/render.mjs [--stills|--guide]   (Playwright + FFmpeg 6+)
//
// Writes assets/video/remote-{en,el}.mp4 + .webp posters (16:9, 1280x720, for the
// site) and out/remote-{en,el}-9x16.mp4 (720x1280, for social posts; not committed).
// --guide writes only the three pictures of the "Set up in 3 steps" dialog (assets/video/step1-3-{en,el}.webp).
// The frames have no sound: the music bed is muxed in afterwards (see README.md).
import { createRequire } from "node:module";
import { spawn, execFileSync } from "node:child_process";
import { mkdirSync } from "node:fs";
const { chromium } = createRequire(import.meta.url)("playwright");

const BASE = process.env.WM_BASE || "http://localhost:8765";
const FPS = 30, DUR = 36;
const stills = process.argv.includes("--stills");
const guide = process.argv.includes("--guide");
mkdirSync("assets/video", { recursive: true });
mkdirSync("out", { recursive: true });

// The Agent window runs in Wails; in a plain browser it gets this small stand-in, put into its page
// as it is served (an init script is not reliable in iframes, and a blank Agent would end up in the video).
const STUB = `<script>(() => {
  const el = navigator.language.startsWith("el");
  const info = { config: { lang: el ? "el" : "en", theme: "dark", updateAsked: true, mode: "agent", name: el ? "Αίθουσα Α" : "Room A" }, running: "agent" };
  window.go = { main: { App: new Proxy({}, { get: (t, k) => (k === "GetInfo" ? async () => info : async () => null) }) } };
  window.runtime = new Proxy({}, { get: () => () => () => {} });
})();</script>`;

// Without these flags Chromium may hold back painting of the iframes (a blank laptop screen in the video).
const browser = await chromium.launch({ args: ["--disable-renderer-backgrounding", "--disable-background-timer-throttling",
  "--disable-backgrounding-occluded-windows", "--disable-features=PaintHolding,ThrottleDisplayNoneAndVisibilityHiddenCrossOriginIframes"] });
for (const lang of ["en", "el"]) {
  for (const fmt of guide ? ["wide"] : ["wide", "tall"]) {
    const [w, h] = fmt === "wide" ? [1280, 720] : [720, 1280];
    const ctx = await browser.newContext({ viewport: { width: w, height: h }, deviceScaleFactor: 1, colorScheme: "dark",
      locale: lang === "el" ? "el-GR" : "en-US", reducedMotion: "reduce" });
    await ctx.route("**/waymark-remote/frontend/index.html", async (route) => {
      const res = await route.fetch();
      route.fulfill({ response: res, body: (await res.text()).replace("<head>", "<head>" + STUB) });
    });
    const page = await ctx.newPage();
    await page.goto(`${BASE}/tools/site_video/stage.html?lang=${lang}&fmt=${fmt}`);
    await page.evaluate(() => window.ready);
    const label = await page.evaluate(() => document.getElementById("fAgent").contentDocument.getElementById("modeLabel").textContent);
    if (!label) throw new Error("the Agent window did not start: its screen would be blank");
    const stage = page.locator("#stage");
    if (guide) {
      await page.addStyleTag({ content: ".cap,.endc,.trail{display:none!important}" });
      for (const [n, t] of [[1, 3], [2, 8.6], [3, 16]]) {
        await page.evaluate((t) => seek(t), t);
        const png = `out/step${n}-${lang}.png`;
        await page.screenshot({ path: png, clip: { x: 440, y: 0, width: 840, height: 720 } });
        execFileSync("python3", ["-I", "-c", "import sys;from PIL import Image;Image.open(sys.argv[1]).convert('RGB').save(sys.argv[2],'WEBP',quality=80,method=6)",
          png, `assets/video/step${n}-${lang}.webp`]);
      }
      await ctx.close();
      continue;
    }
    if (stills) {
      for (const t of [2, 8, 11, 15, 22, 25, 30, 35]) {
        await page.evaluate((t) => seek(t), t);
        await stage.screenshot({ path: `out/still-${lang}-${fmt}-${t}.png` });
      }
      await ctx.close();
      continue;
    }
    const out = fmt === "wide" ? `assets/video/remote-${lang}.mp4` : `out/remote-${lang}-9x16.mp4`;
    const ff = spawn("ffmpeg", ["-y", "-loglevel", "error", "-f", "image2pipe", "-framerate", String(FPS), "-c:v", "mjpeg", "-i", "-",
      "-c:v", "libx264", "-preset", "slow", "-crf", fmt === "wide" ? "27" : "28", "-pix_fmt", "yuv420p", "-movflags", "+faststart",
      "-tune", "stillimage", out], { stdio: ["pipe", "inherit", "inherit"] });
    for (let i = 0; i < FPS * DUR; i++) {
      await page.evaluate((t) => seek(t), i / FPS);
      const buf = await stage.screenshot({ type: "jpeg", quality: 92 });
      if (!ff.stdin.write(buf)) await new Promise((r) => ff.stdin.once("drain", r));
    }
    ff.stdin.end();
    await new Promise((r) => ff.on("close", r));
    if (fmt === "wide") {
      await page.evaluate(() => seek(15.6));
      const png = `out/poster-${lang}.png`;
      await stage.screenshot({ path: png });
      execFileSync("python3", ["-I", "-c", "import sys;from PIL import Image;Image.open(sys.argv[1]).convert('RGB').save(sys.argv[2],'WEBP',quality=78,method=6)",
        png, `assets/video/remote-${lang}.webp`]);
    }
    console.log("wrote", out);
    await ctx.close();
  }
}
await browser.close();
