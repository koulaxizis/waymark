// Makes the screen pictures of waymarked.site from the real browser Controller
// (remote/), put into a demo state with sample texts. Nothing here is a fake
// screen: the markup and styles are the app's own.
//
//   cd <repo> && python3 -m http.server 8765 &   (serves the repo root)
//   node tools/site_mockups.mjs                  (needs Playwright + Python Pillow)
//
// Writes assets/remote/controller-{en,el}.webp and phone-{en,el}.webp.
import { createRequire } from "node:module";
import { execFileSync } from "node:child_process";
import { mkdirSync, mkdtempSync } from "node:fs";
import { join } from "node:path";
import { tmpdir } from "node:os";
const { chromium } = createRequire(import.meta.url)("playwright");

const BASE = process.env.WM_BASE || "http://localhost:8765";
const OUT = "assets/remote";
const T = {
  en: { room: "Room A · Speaker laptop", info: "Ethernet · 2 ms · encrypted", status: "▶ Showing · PowerPoint",
        top: "● Connected", notes: "Mention the 2026 results, then hand over to questions.", s7: "Results 2026", s8: "Next steps" },
  el: { room: "Αίθουσα Α · Laptop ομιλητή", info: "Ethernet · 2 ms · κρυπτογραφημένο", status: "▶ Σε προβολή · PowerPoint",
        top: "● Συνδεδεμένο", notes: "Αναφορά στα αποτελέσματα του 2026 και μετά ερωτήσεις.", s7: "Αποτελέσματα 2026", s8: "Επόμενα βήματα" },
};
const slide = (n, title) => "data:image/svg+xml," + encodeURIComponent(
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 320 180"><rect width="320" height="180" fill="#f3f6f5"/>` +
  `<rect width="320" height="6" fill="#198378"/><text x="20" y="48" font-family="Georgia,serif" font-size="20" fill="#1a2120">${title}</text>` +
  `<rect x="20" y="70" width="170" height="8" rx="4" fill="#b2b9b8"/><rect x="20" y="88" width="140" height="8" rx="4" fill="#b2b9b8"/>` +
  `<rect x="20" y="106" width="155" height="8" rx="4" fill="#b2b9b8"/><rect x="210" y="66" width="90" height="70" rx="6" fill="#88c5bd"/>` +
  `<text x="296" y="168" font-family="Arial" font-size="10" fill="#6a7472" text-anchor="end">${n}</text></svg>`);

mkdirSync(OUT, { recursive: true });
const tmp = mkdtempSync(join(tmpdir(), "wm-mock-"));
const browser = await chromium.launch();
for (const lang of ["en", "el"]) {
  for (const [name, w, h, scale, outW] of [["controller", 860, 600, 2, 1200], ["phone", 390, 780, 2, 460]]) {
    const ctx = await browser.newContext({ viewport: { width: w, height: h }, deviceScaleFactor: scale,
      colorScheme: "dark", locale: lang === "el" ? "el-GR" : "en-US" });
    const p = await ctx.newPage();
    await p.goto(BASE + "/remote/");
    await p.waitForTimeout(600);
    const t = T[lang];
    await p.evaluate(([t, a, b]) => {
      document.querySelectorAll("section[id^=s]").forEach((s) => (s.hidden = true));
      document.getElementById("sLive").hidden = false;
      const set = (id, v) => { const e = document.getElementById(id); if (e) e.textContent = v; };
      set("pName", t.room); set("pInfo", t.info); set("cFile", "Keynote-2026.pptx"); set("cStatus", t.status);
      set("cSlide", "7 / 24"); set("tClock", "12:48"); set("topStatus", t.top);
      document.getElementById("tMin").value = "20";
      document.getElementById("btnTake").hidden = true;
      document.getElementById("btnRelease").hidden = false;
      document.getElementById("pvBox").hidden = false;
      document.getElementById("pvNow").src = a; document.getElementById("pvNext").src = b;
      set("pvNowNo", "7"); set("pvNextNo", "8"); set("pvNotes", t.notes);
    }, [t, slide("7", t.s7), slide("8", t.s8)]);
    await p.waitForTimeout(400);
    const png = join(tmp, `${name}-${lang}.png`);
    await p.screenshot({ path: png });
    const webp = join(OUT, `${name}-${lang}.webp`);
    execFileSync("python3", ["-I", "-c",
      "import sys;from PIL import Image;i=Image.open(sys.argv[1]).convert('RGB');w=int(sys.argv[3]);" +
      "i=i.resize((w,round(i.height*w/i.width)),Image.LANCZOS);i.save(sys.argv[2],'WEBP',quality=80,method=6)",
      png, webp, String(outW)]);
    console.log("wrote", webp);
    await ctx.close();
  }
}
await browser.close();

// Share image and touch icon, from the page itself so they always match it.
{
  const b2 = await chromium.launch();
  // The share images (English og-image.png, Greek og-image-el.png): the 3D desk still
  // (tools/site_3d/desk.py --shot og) with the page's own heading and fonts.
  for (const [lang, url, file, line] of [
    ["en", "/", "og-image.png", "Free and open-source tools for sound, AV and conferences. Local and offline."],
    ["el", "/el/", "og-image-el.png", "Δωρεάν εργαλεία ανοιχτού κώδικα για ήχο, οπτικοακουστικά και συνέδρια. Τοπικά και offline."],
  ]) {
    const og = await b2.newPage({ viewport: { width: 1200, height: 630 }, deviceScaleFactor: 1, colorScheme: "dark", locale: lang === "el" ? "el-GR" : "en-US" });
    await og.goto(BASE + url);
    await og.evaluate((line) => {
      const brand = document.querySelector(".brand").cloneNode(true);
      const h1 = document.querySelector("h1").cloneNode(true);
      document.body.innerHTML = "";
      document.body.style.cssText = "margin:0;width:1200px;height:630px;overflow:hidden;background:#090e0e url(/assets/3d/" + (document.documentElement.lang === "el" ? "desk-og-el" : "desk-og") + ".webp) center/cover no-repeat";
      const box = document.createElement("div");
      box.style.cssText = "position:absolute;left:3.25rem;top:3.25rem;width:30rem";
      h1.style.cssText = "font-size:3.75rem;line-height:1.05;margin:0 0 1.25rem";
      const p = document.createElement("p");
      p.textContent = line;
      p.style.cssText = "font-size:1.25rem;line-height:1.45;margin:0;color:var(--text-secondary);max-width:24rem";
      brand.style.cssText = "position:absolute;left:3.25rem;bottom:2.75rem;font-size:1.375rem";
      box.append(h1, p);
      document.body.append(box, brand);
    }, line);
    await og.waitForTimeout(800);
    await og.screenshot({ path: file });
    console.log("wrote", file);
    await og.close();
  }
  const ic = await b2.newPage({ viewport: { width: 180, height: 180 } });
  await ic.setContent(`<body style="margin:0;background:#090e0e;display:grid;place-items:center;height:180px">
    <img src="${BASE}/favicon.svg" style="width:140px;height:140px"></body>`);
  await ic.waitForTimeout(300);
  await ic.screenshot({ path: "apple-touch-icon.png" });
  console.log("wrote apple-touch-icon.png");
  await b2.close();
}
