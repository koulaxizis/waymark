// Waymark Remote: keeps the page's own files so it reloads without the
// internet (0.3b). At a venue the phone is often on a network that reaches
// the laptop but not waymarked.site.
//
// Only the files of this page are kept, and nothing else: no messages, no
// presentation files, no addresses. Each load asks the site first and uses
// the kept copy only when the site does not answer within a few seconds, so
// a new version arrives as soon as the site is reachable.
const CACHE = "waymark-remote-v1";
const FILES = ["./", "index.html", "remote.js", "i18n.js", "stage.js", "live.js", "sha256.js",
  "style.css", "palette.css", "vendor/jsQR.js", "../favicon.svg"];
const WAIT = 4000;

const here = (p) => new URL(p, self.registration.scope).href;
const KEPT = new Set(FILES.map(here));

self.addEventListener("install", (e) => {
  e.waitUntil((async () => {
    const c = await caches.open(CACHE);
    // One missing file must not stop the rest from being kept.
    await Promise.all(FILES.map((f) => c.add(new Request(here(f), { cache: "reload" })).catch(() => {})));
    await self.skipWaiting();
  })());
});

self.addEventListener("activate", (e) => {
  e.waitUntil((async () => {
    for (const k of await caches.keys()) if (k.startsWith("waymark-remote-") && k !== CACHE) await caches.delete(k);
    await self.clients.claim();
  })());
});

// key is the kept file a request stands for: the page itself whatever its
// query or hash (the pairing link carries them), else the file.
function key(req) {
  const u = new URL(req.url);
  if (u.origin !== self.location.origin) return "";
  if (req.mode === "navigate" && (u.pathname === new URL(here("./")).pathname || u.pathname.endsWith("/remote/index.html"))) return here("./");
  u.search = ""; u.hash = "";
  return KEPT.has(u.href) ? u.href : "";
}

self.addEventListener("fetch", (e) => {
  if (e.request.method !== "GET") return;
  const k = key(e.request);
  if (!k) return; // Agent Lite and everything else go to the network as before
  e.respondWith((async () => {
    const c = await caches.open(CACHE);
    const net = fetch(e.request).then((r) => {
      if (r.ok && r.type === "basic") c.put(k, r.clone()).catch(() => {});
      return r;
    });
    const late = new Promise((res) => setTimeout(res, WAIT));
    try {
      const first = await Promise.race([net, late]);
      if (first) return first;
    } catch {}
    const kept = await c.match(k);
    if (kept) return kept;
    return net; // nothing kept yet: wait for the network after all
  })());
});
