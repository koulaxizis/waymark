// Timeline of the presentation video. seek(t) draws the frame at t seconds;
// it can be called in any order, so every frame is the same on every render.
(function () {
  const q = new URLSearchParams(location.search);
  const LANG = q.get("lang") === "el" ? "el" : "en";
  const FMT = q.get("fmt") === "tall" ? "tall" : "wide";
  document.documentElement.lang = LANG;
  document.body.className = FMT;
  const $ = (id) => document.getElementById(id);
  const clamp = (x) => Math.max(0, Math.min(1, x));
  const ease = (x) => { x = clamp(x); return x < .5 ? 4 * x * x * x : 1 - Math.pow(-2 * x + 2, 3) / 2; };
  const lerp = (a, b, k) => a + (b - a) * k;

  // Device poses: [time, x, y, width, rotateY, opacity]. Between two keys the pose eases.
  const POSES = {
    wide: {
      laptop: [[0, 640, 120, 640, -48, 0], [1.3, 560, 120, 660, -10, 1], [12.5, 560, 120, 660, -10, 1], [13.6, 470, 160, 560, -16, .22],
               [20, 470, 160, 560, -16, .22], [21.1, 540, 110, 700, -8, 1], [32.5, 540, 110, 700, -8, 1], [33.3, 600, 130, 640, -8, 0]],
      phone:  [[0, 1300, 250, 190, 70, 0], [6.0, 1300, 250, 190, 70, 0], [7.3, 1030, 260, 200, -8, 1], [12.5, 1030, 260, 200, -8, 1],
               [13.6, 790, 40, 300, -6, 1], [20, 790, 40, 300, -6, 1], [21.0, 1320, 120, 260, 60, 0], [36, 1320, 120, 260, 60, 0]],
    },
    tall: {
      laptop: [[0, 120, 600, 560, -48, 0], [1.3, 40, 600, 600, -10, 1], [12.5, 40, 600, 600, -10, 1], [13.6, 30, 640, 520, -16, .22],
               [20, 30, 640, 520, -16, .22], [21.1, 20, 560, 680, -8, 1], [32.5, 20, 560, 680, -8, 1], [33.3, 60, 600, 600, -8, 0]],
      phone:  [[0, 760, 740, 190, 70, 0], [6.0, 760, 740, 190, 70, 0], [7.3, 500, 760, 190, -8, 1], [12.5, 500, 760, 190, -8, 1],
               [13.6, 200, 520, 330, -6, 1], [20, 200, 520, 330, -6, 1], [21.0, 760, 600, 260, 60, 0], [36, 760, 600, 260, 60, 0]],
    },
  };
  const NATIVE = { laptop: 1000, phone: 422 }; // outer width of each frame at scale 1

  function pose(keys, t) {
    let i = 0;
    while (i < keys.length - 1 && t >= keys[i + 1][0]) i++;
    const a = keys[i], b = keys[Math.min(i + 1, keys.length - 1)];
    const k = b[0] === a[0] ? 0 : ease((t - a[0]) / (b[0] - a[0]));
    return a.map((v, j) => (j === 0 ? t : lerp(v, b[j], k)));
  }
  function place(el, p, name, t) {
    const [, x, y, w, ry, o] = p;
    const drift = Math.sin(t * 0.6 + (name === "phone" ? 1.3 : 0)) * 1.5;
    el.style.transform = `translate(${x}px, ${y}px) scale(${w / NATIVE[name]}) rotateY(${ry + drift}deg)`;
    el.style.opacity = o;
  }

  // ---- demo states inside the real apps ----
  const SLIDES = { en: ["", "", "", "", "", "", "", "Results 2026", "Next steps", "Timeline", "Questions"],
                   el: ["", "", "", "", "", "", "", "Αποτελέσματα 2026", "Επόμενα βήματα", "Χρονοδιάγραμμα", "Ερωτήσεις"] };
  const slide = (n) => "data:image/svg+xml," + encodeURIComponent(
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 320 180"><rect width="320" height="180" fill="#f3f6f5"/>` +
    `<rect width="320" height="6" fill="#198378"/><text x="20" y="48" font-family="Georgia,serif" font-size="20" fill="#1a2120">${SLIDES[LANG][n] || ""}</text>` +
    `<rect x="20" y="70" width="${120 + n * 6}" height="8" rx="4" fill="#b2b9b8"/><rect x="20" y="88" width="140" height="8" rx="4" fill="#b2b9b8"/>` +
    `<rect x="20" y="106" width="${160 - n * 4}" height="8" rx="4" fill="#b2b9b8"/><rect x="210" y="66" width="90" height="${50 + n * 2}" rx="6" fill="#88c5bd"/>` +
    `<text x="296" y="168" font-family="Arial" font-size="10" fill="#6a7472" text-anchor="end">${n}</text></svg>`);
  const TXT = {
    en: { room: "Room A · Speaker laptop", info: "Ethernet · 2 ms · encrypted", status: "▶ Showing · PowerPoint", top: "● Connected",
          notes: "Mention the 2026 results, then hand over to questions.", file: "Keynote-2026.pptx",
          chk: [["bad", "✕", "Will not work", "Font “Brandon Text” is not on this laptop: slides 3, 7 and 12 would change."],
                ["warn", "⚠", "Warning", "Video “intro.mov” may not play in PowerPoint on Windows. An .mp4 plays everywhere."],
                ["ok", "✓", "OK", "All 24 slides open. Screen ratio 16:9, as the projector."]],
          fixed: "Installed for this user. Nothing changed in the file.", sum: "Will not work: 1 · Warnings: 1", sum2: "Will not work: 0 · Warnings: 1",
          install: "Install for this user", inst: "Font “Brandon Text” installed for this user." },
    el: { room: "Αίθουσα Α · Laptop ομιλητή", info: "Ethernet · 2 ms · κρυπτογραφημένο", status: "▶ Σε προβολή · PowerPoint", top: "● Συνδεδεμένο",
          notes: "Αναφορά στα αποτελέσματα του 2026 και μετά ερωτήσεις.", file: "Keynote-2026.pptx",
          chk: [["bad", "✕", "Δεν θα δουλέψει", "Η γραμματοσειρά «Brandon Text» δεν υπάρχει σε αυτό το laptop: οι διαφάνειες 3, 7 και 12 θα αλλάξουν."],
                ["warn", "⚠", "Προσοχή", "Το βίντεο «intro.mov» ίσως δεν παίζει στο PowerPoint στα Windows. Ένα .mp4 παίζει παντού."],
                ["ok", "✓", "Εντάξει", "Ανοίγουν και οι 24 διαφάνειες. Λόγος οθόνης 16:9, όπως ο προβολέας."]],
          fixed: "Εγκαταστάθηκε για αυτόν τον χρήστη. Το αρχείο δεν άλλαξε.", sum: "Δεν θα δουλέψουν: 1 · Προσοχή: 1", sum2: "Δεν θα δουλέψουν: 0 · Προσοχή: 1",
          install: "Εγκατάσταση για αυτόν τον χρήστη", inst: "Η γραμματοσειρά «Brandon Text» εγκαταστάθηκε για αυτόν τον χρήστη." },
  }[LANG];

  const doc = (id) => $(id).contentDocument;
  const set = (d, id, v) => { const e = d.getElementById(id); if (e) e.textContent = v; };
  function live(d, n, t0) {
    d.querySelectorAll("section[id^=s]").forEach((s) => (s.hidden = true));
    d.getElementById("sLive").hidden = false;
    set(d, "pName", TXT.room); set(d, "pInfo", TXT.info); set(d, "cFile", TXT.file); set(d, "cStatus", TXT.status);
    set(d, "cSlide", n + " / 24"); set(d, "topStatus", TXT.top);
    const sec = Math.max(0, Math.floor(768 - (t0 || 0)));
    set(d, "tClock", String(Math.floor(sec / 60)).padStart(2, "0") + ":" + String(sec % 60).padStart(2, "0"));
    d.getElementById("tMin").value = "20";
    d.getElementById("btnTake").hidden = true; d.getElementById("btnRelease").hidden = false;
    d.getElementById("pvBox").hidden = false;
    const a = d.getElementById("pvNow"), b = d.getElementById("pvNext");
    if (a.dataset.n != n) { a.src = slide(n); b.src = slide(n + 1); a.dataset.n = n; }
    set(d, "pvNowNo", String(n)); set(d, "pvNextNo", String(n + 1)); set(d, "pvNotes", TXT.notes);
  }
  function tab(d, name) {
    for (const [t, p] of [["tabPres", "panePres"], ["tabFiles", "paneFiles"], ["tabScreen", "paneScreen"]]) {
      d.getElementById(t).setAttribute("aria-selected", t === name ? "true" : "false");
      d.getElementById(p).hidden = t !== name;
    }
  }
  function check(d, fixed) {
    const box = d.getElementById("checkBox"); box.hidden = false;
    set(d, "chkFile", TXT.file); set(d, "chkSum", fixed ? TXT.sum2 : TXT.sum);
    d.getElementById("chkList").innerHTML = TXT.chk.map(([lv, ic, word, what], i) => {
      if (i === 0 && fixed) { lv = "ok"; ic = "✓"; word = TXT.chk[2][2]; what = TXT.inst; }
      const btn = i === 0 && !fixed ? `<button class="btn small" type="button" id="demoFix">${TXT.install}</button>` : "";
      return `<li class="lv-${lv}"><span class="lv"><span aria-hidden="true">${ic}</span> ${word}</span><span class="what">${what}</span>${btn}</li>`;
    }).join("");
    const f = d.getElementById("chkFixed"); f.hidden = !fixed; f.textContent = TXT.fixed;
  }
  const FILE = `<svg class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M14 3H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9z"/><path d="M14 3v6h6"/></svg>`;
  const DIR = `<svg class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg>`;
  function files(d, withNew, pct) {
    tab(d, "tabFiles");
    d.getElementById("checkBox").hidden = true;
    set(d, "curDir", "/");
    const rows = [[1, LANG === "el" ? "Συνεδρία 1" : "Session 1", "", "23/12/26 09:10"], [0, "Keynote-2026.pptx", "18.4 MB", "23/12/26 09:12"], [0, "intro.mp4", "42.0 MB", "23/12/26 09:14"]];
    if (withNew) rows.push([0, "Session-2-Keynote.pptx", "21.7 MB", "23/12/26 10:31"]);
    d.getElementById("cFiles").innerHTML = rows.map(([dir, n, s, m]) =>
      `<tr><td><span class="fname">${dir ? DIR : FILE}<span>${n}</span></span></td><td class="small muted num">${s}</td><td class="small muted num">${m}</td><td class="act"></td></tr>`).join("");
    const pr = d.getElementById("progress");
    pr.innerHTML = pct > 0 && pct < 100 ? `<div class="small">Session-2-Keynote.pptx · ${Math.round(pct)}%</div><div style="height:6px;border-radius:3px;background:#2d3533;margin-top:6px"><div style="height:6px;border-radius:3px;background:#5ca89e;width:${pct}%"></div></div>` : "";
    const dz = d.getElementById("dropZone"); dz.style.borderColor = pct > 0 && pct < 100 ? "#5ca89e" : "";
  }
  function agentQR(d, show) {
    d.getElementById("phoneStart").hidden = show;
    d.getElementById("phoneBox").hidden = !show;
    const img = d.getElementById("phoneQR");
    if (show && !img.src.includes("qr-sample")) img.src = "/tools/site_video/qr-sample.png";
    set(d, "phoneExpires", LANG === "el" ? "Λήγει σε 4:52" : "Expires in 4:52");
  }

  // ---- taps and the dragged file ----
  function tapAt(frameId, elId, t, t0) {
    const tp = $("tap");
    const k = (t - t0) / 0.45;
    if (k < 0 || k > 1) return false;
    const f = $(frameId), r = f.getBoundingClientRect(), el = f.contentDocument.getElementById(elId);
    if (!el) return false;
    const b = el.getBoundingClientRect(), s = r.width / f.offsetWidth, st = $("stage").getBoundingClientRect();
    tp.style.left = (r.left - st.left + (b.left + b.width / 2) * s) + "px";
    tp.style.top = (r.top - st.top + (b.top + b.height / 2) * s) + "px";
    tp.style.opacity = String(Math.sin(k * Math.PI));
    tp.style.transform = `scale(${0.7 + 0.5 * k})`;
    return true;
  }

  // ---- captions ----
  function caps(t) {
    document.querySelectorAll(".cap").forEach((c) => {
      const a = +c.dataset.in, b = +c.dataset.out;
      const o = Math.min(clamp((t - a) / 0.45), clamp((b - t) / 0.4));
      c.style.opacity = o;
      c.style.transform = `translateY(${(1 - clamp((t - a) / 0.6)) * 14}px)`;
    });
  }

  window.seek = function (t) {
    caps(t);
    const P = POSES[FMT];
    place($("laptop"), pose(P.laptop, t), "laptop", t);
    place($("phone"), pose(P.phone, t), "phone", t);
    const ag = doc("fAgent"), ct = doc("fCtl"), ph = doc("fPhone");
    // Laptop: the Agent until 20 s, then the operator's Controller.
    const cross = clamp((t - 20.2) / 0.6);
    $("fAgent").style.opacity = 1 - cross; $("fCtl").style.opacity = cross;
    agentQR(ag, t >= 5.8);
    // Phone: start screen, then live from 9.8 s.
    if (t < 9.8) {
      ph.querySelectorAll("section[id^=s]").forEach((s) => (s.hidden = s.id !== "sStart"));
    } else {
      let n = 7; if (t >= 14.25) n = 8; if (t >= 16.25) n = 9; if (t >= 18.25) n = 10;
      live(ph, n, t > 12.5 ? t - 12.5 : 0);
    }
    // Operator laptop: check, then files.
    live(ct, 10, 8);
    if (t < 27.5) { tab(ct, "tabPres"); check(ct, t >= 24.4); } else { const pct = clamp((t - 29.4) / 1.8) * 100; files(ct, t >= 29.4, t >= 29.4 ? pct || 1 : 0); }
    // Taps.
    $("tap").style.opacity = 0;
    tapAt("fPhone", "btnScan", t, 8.9) || [14, 16, 18].some((t0) => tapAt("fPhone", "bNext", t, t0)) || tapAt("fCtl", "demoFix", t, 24.0);
    // Dragged file into the drop zone.
    const dg = $("drag"), k = (t - 28.3) / 1.2;
    if (k >= 0 && k <= 1.15) {
      const f = $("fCtl"), r = f.getBoundingClientRect(), s = r.width / f.offsetWidth, st = $("stage").getBoundingClientRect();
      const dz = ct.getElementById("dropZone").getBoundingClientRect();
      const tx = r.left - st.left + (dz.left + 40) * s, ty = r.top - st.top + (dz.top + dz.height / 2) * s - 22;
      const sx = FMT === "wide" ? 90 : 60, sy = FMT === "wide" ? 560 : 1100, e = ease(Math.min(k, 1));
      dg.style.left = lerp(sx, tx, e) + "px"; dg.style.top = lerp(sy, ty, e) + "px";
      dg.style.opacity = k > 1 ? String(1 - (k - 1) / .15) : "1";
    } else dg.style.opacity = 0;
    // Trail draws through the whole video; the end card.
    const tr = $("trail"); tr.style.strokeDasharray = "100"; tr.style.strokeDashoffset = String(100 - 100 * clamp(t / 34));
    $("endc").style.opacity = clamp((t - 32.9) / 0.6);
  };

  window.ready = new Promise((res) => {
    const frames = ["fAgent", "fCtl", "fPhone"].map((id) => new Promise((ok) => {
      const f = $(id);
      const go = () => setTimeout(ok, 700);
      if (f.contentDocument && f.contentDocument.readyState === "complete" && f.contentDocument.getElementById("sLive" ) || (f.contentDocument && f.contentDocument.getElementById("pairCard"))) go(); else f.addEventListener("load", go, { once: true });
    }));
    Promise.all([...frames, document.fonts.ready]).then(() => { seek(0); res(true); });
  });
})();
