#!/usr/bin/env python3
"""Writes the Greek pages under /el/ from the English pages, so the two never drift apart.

The pages are bilingual already (<span lang="en"> / <span lang="el">); the Greek copy only
changes what search engines and link previews read: <html lang>, data-alt, the canonical and
og:url, the title and share texts, og:locale, the share image, and links between site pages.

    python3 tools/site_el.py          # writes el/index.html, el/support/, el/media-kit/, el/privacy/
    python3 tools/site_el.py --check  # exits 1 if a Greek page is out of date (for CI)
Standard library only.
"""
import html
import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
SITE = "https://waymarked.site"
PAGES = ["/", "/support/", "/media-kit/", "/privacy/"]

# Greek share texts: title, description, og/twitter title, og description, twitter description.
TEXT = {
    "/": dict(
        title="Waymark: δωρεάν εργαλεία ανοιχτού κώδικα για οπτικοακουστικά και συνέδρια",
        description="Δωρεάν εργαλεία ανοιχτού κώδικα (MIT) για ηχοληψία, οπτικοακουστικά και συνέδρια. Φορητά, τοπικά και offline: χωρίς εγκατάσταση, λογαριασμούς ή cloud server. Δημόσια beta.",
        og_title="Waymark: δωρεάν εργαλεία ανοιχτού κώδικα για οπτικοακουστικά και συνέδρια",
        og_description="Φορητά, τοπικά και offline εργαλεία για ηχοληψία, οπτικοακουστικά και συνέδρια. Πρώτο εργαλείο: Waymark Remote. Δημόσια beta.",
        tw_description="Φορητά, τοπικά και offline εργαλεία για ηχοληψία, οπτικοακουστικά και συνέδρια. Δημόσια beta.",
    ),
    "/support/": dict(
        title="Στήριξε το Waymark",
        description="Το Waymark είναι δωρεάν και ανοιχτού κώδικα (MIT) και θα μείνει έτσι. Στήριξέ το, αν θέλεις, με merch, μια δωρεά ή αναθέτοντας δουλειά στον Χρήστο.",
        og_title="Στήριξε το Waymark",
        og_description="Το Waymark είναι δωρεάν και θα μείνει δωρεάν. Merch, μια δωρεά ή μια συνεργασία: προαιρετικοί τρόποι να δώσεις κάτι πίσω.",
        tw_description="Το Waymark είναι δωρεάν και θα μείνει δωρεάν. Merch, μια δωρεά ή μια συνεργασία: προαιρετικοί τρόποι να δώσεις κάτι πίσω.",
    ),
    "/media-kit/": dict(
        title="Media kit · Waymark",
        description="Το media kit του Waymark: λογότυπα, wallpapers, banners, αρχεία εκτύπωσης, παλέτα και κείμενα για τον Τύπο σε ελληνικά και αγγλικά, δωρεάν για λήψη.",
        og_title="Media kit · Waymark",
        og_description="Λογότυπα, wallpapers, banners, αρχεία εκτύπωσης, παλέτα και κείμενα για τον Τύπο για το Waymark. Δωρεάν για λήψη.",
        tw_description="Λογότυπα, wallpapers, banners, αρχεία εκτύπωσης, παλέτα και κείμενα για τον Τύπο για το Waymark.",
    ),
    "/privacy/": dict(
        title="Απόρρητο του Waymark",
        description="Τι στέλνει και τι κρατά το Waymark: χωρίς λογαριασμούς, cookies και analytics. Οι λίγες φορές που δεδομένα φεύγουν από τη συσκευή σου, και τα δικαιώματά σου.",
        og_title="Απόρρητο του Waymark",
        og_description="Χωρίς λογαριασμούς, cookies και analytics. Οι λίγες φορές που δεδομένα φεύγουν από τη συσκευή σου, και τι γίνεται τότε.",
        tw_description="Χωρίς λογαριασμούς, cookies και analytics. Οι λίγες φορές που δεδομένα φεύγουν από τη συσκευή σου, και τι γίνεται τότε.",
    ),
}
OG_ALT_EL = ("Waymark: ένα laptop και ένα κινητό Android με το Waymark Remote σε γραφείο τεχνικού δίπλα σε μια μικρή κονσόλα, "
             "3D render, με τις λέξεις Εργαλεία που κρατούν την εκδήλωση στην ώρα της")


def meta(s, attr, key, value):
    pat = re.compile(r'(<meta %s="%s" content=")[^"]*(">)' % (attr, re.escape(key)))
    s, n = pat.subn(lambda m: m.group(1) + html.escape(value, quote=True) + m.group(2), s)
    return s


def to_el(src, path):
    t = TEXT[path]
    s = src.replace(f'<html lang="en" data-alt="/el{path}">', f'<html lang="el" data-alt="{path}">', 1)
    if f'data-alt="{path}"' not in s:
        raise SystemExit(f"{path}: the English page has no <html lang=\"en\" data-alt=\"/el{path}\">")
    s = re.sub(r"<title>[^<]*</title>", f"<title>{html.escape(t['title'])}</title>", s, count=1)
    s = meta(s, "name", "description", t["description"])
    s = meta(s, "property", "og:title", t["og_title"])
    s = meta(s, "property", "og:description", t["og_description"])
    s = meta(s, "name", "twitter:title", t["og_title"])
    s = meta(s, "name", "twitter:description", t["tw_description"])
    s = s.replace(f'<link rel="canonical" href="{SITE}{path}">', f'<link rel="canonical" href="{SITE}/el{path}">')
    s = s.replace(f'<meta property="og:url" content="{SITE}{path}">', f'<meta property="og:url" content="{SITE}/el{path}">')
    s = s.replace('<meta property="og:locale" content="en_US">\n<meta property="og:locale:alternate" content="el_GR">',
                  '<meta property="og:locale" content="el_GR">\n<meta property="og:locale:alternate" content="en_US">')
    s = s.replace(f'content="{SITE}/og-image.png"', f'content="{SITE}/og-image-el.png"')
    if path == "/":
        s = meta(s, "property", "og:image:alt", OG_ALT_EL)
    pre = '<link rel="preload" href="/assets/fonts/serif-latin.woff2" as="font" type="font/woff2" crossorigin>'
    s = s.replace(pre, pre.replace("latin", "greek") + "\n" + pre, 1)
    # The Greek feed comes first, so feed readers pick it on the Greek pages.
    rss_en = '<link rel="alternate" type="application/rss+xml" title="Waymark: What\'s new" hreflang="en" href="/whatsnew/en.xml">\n'
    rss_el = '<link rel="alternate" type="application/rss+xml" title="Waymark: Τι νέο υπάρχει" hreflang="el" href="/whatsnew/el.xml">\n'
    s = s.replace(rss_en + rss_el, rss_el + rss_en, 1)
    # Links between site pages stay in Greek.
    for p in PAGES:
        s = s.replace(f'href="{p}"', f'href="/el{p}"').replace(f'href="{p}#', f'href="/el{p}#')
    s = s.replace('href="/?lang=el"', 'href="/el/"')
    note = "<!-- Generated by tools/site_el.py from the English page: edit that page, then run the script. -->\n"
    return s.replace("<head>\n", "<head>\n" + note, 1)


def main():
    check = "--check" in sys.argv
    stale = []
    for path in PAGES:
        src = (ROOT / path.strip("/") / "index.html") if path != "/" else ROOT / "index.html"
        out = ROOT / "el" / path.strip("/") / "index.html" if path != "/" else ROOT / "el" / "index.html"
        el = to_el(src.read_text(encoding="utf-8"), path)
        if check:
            if not out.exists() or out.read_text(encoding="utf-8") != el:
                stale.append(str(out.relative_to(ROOT)))
            continue
        out.parent.mkdir(parents=True, exist_ok=True)
        out.write_text(el, encoding="utf-8")
        print("wrote", out.relative_to(ROOT))
    if stale:
        print("out of date (run tools/site_el.py):", ", ".join(stale))
        sys.exit(1)


if __name__ == "__main__":
    main()
