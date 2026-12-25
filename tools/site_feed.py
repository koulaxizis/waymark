#!/usr/bin/env python3
"""Writes the site's RSS feeds /whatsnew/el.xml and /whatsnew/en.xml from whatsnew/items.json.

The feeds follow the FEEDS-1 format of koulaxizis.gr (RSS 2.0, UTF-8, a stable guid per
item, RFC 822 dates); the Greek feed also carries <kx:summary>, the short text that
koulaxizis.gr's «Ενημερώσεις» may show (at most 280 characters, exactly one link).
Only news a visitor would notice belongs here: releases, new tools, events.

    python3 tools/site_feed.py          # writes whatsnew/el.xml and whatsnew/en.xml
    python3 tools/site_feed.py --check  # exits 1 if a feed is out of date or an item breaks a rule
Standard library only. The output depends only on items.json, so --check is stable.
"""
import datetime
import email.utils
import json
import pathlib
import re
import sys
from xml.sax.saxutils import escape

ROOT = pathlib.Path(__file__).resolve().parent.parent
SRC = ROOT / "whatsnew" / "items.json"
SITE = "https://waymarked.site"
MAX_SUMMARY = 280

CHANNEL = {
    "el": dict(
        title="Waymark: Τι νέο υπάρχει",
        link=f"{SITE}/el/",
        description="Οι νέες εκδόσεις του Waymark, της δωρεάν σουίτας εργαλείων ανοιχτού κώδικα για "
                    "ηχοληψία, οπτικοακουστικά και συνέδρια: νέα εργαλεία, νέες δυνατότητες και διορθώσεις.",
        more="Σημειώσεις έκδοσης και λήψεις",
    ),
    "en": dict(
        title="Waymark: What's new",
        link=f"{SITE}/",
        description="New releases of Waymark, the free, open-source suite of tools for sound "
                    "engineering, AV and conferences: new tools, new features and fixes.",
        more="Release notes and downloads",
    ),
}


def rfc822(iso):
    dt = datetime.datetime.strptime(iso, "%Y-%m-%dT%H:%M:%SZ").replace(tzinfo=datetime.timezone.utc)
    return email.utils.format_datetime(dt)


def check(items):
    errors = []
    guids = set()
    for n, it in enumerate(items, 1):
        where = f"item {n} ({it.get('guid', '?')})"
        for k in ("guid", "link", "date"):
            if not it.get(k):
                errors.append(f"{where}: {k} is missing")
        for lang in ("el", "en"):
            if not it.get(lang, {}).get("title") or not it.get(lang, {}).get("body"):
                errors.append(f"{where}: {lang} title or body is missing")
        if it.get("guid") in guids:
            errors.append(f"{where}: guid used twice")
        guids.add(it.get("guid"))
        try:
            rfc822(it.get("date", ""))
        except ValueError:
            errors.append(f"{where}: date is not YYYY-MM-DDTHH:MM:SSZ")
        s = it.get("el", {}).get("summary", "")
        if s:
            if len(s) > MAX_SUMMARY:
                errors.append(f"{where}: el summary has {len(s)} characters (at most {MAX_SUMMARY})")
            if len(re.findall(r"https?://\S+", s)) != 1:
                errors.append(f"{where}: el summary needs exactly one link")
    dates = [it.get("date", "") for it in items]
    if dates != sorted(dates, reverse=True):
        errors.append("items are not newest first")
    return errors


def feed(items, lang):
    c = CHANNEL[lang]
    self_url = f"{SITE}/whatsnew/{lang}.xml"
    ns = ' xmlns:kx="https://koulaxizis.gr/ns/updates"' if lang == "el" else ""
    last = rfc822(items[0]["date"]) if items else rfc822("2026-12-23T00:00:00Z")
    out = [
        '<?xml version="1.0" encoding="UTF-8"?>',
        f'<rss version="2.0" xmlns:atom="http://www.w3.org/2005/Atom"{ns}>',
        "  <channel>",
        f"    <title>{escape(c['title'])}</title>",
        f"    <link>{c['link']}</link>",
        f"    <description>{escape(c['description'])}</description>",
        f"    <language>{lang}</language>",
        f"    <lastBuildDate>{last}</lastBuildDate>",
        f'    <atom:link href="{self_url}" rel="self" type="application/rss+xml"/>',
        "    <image>",
        f"      <url>{SITE}/og-image{'-el' if lang == 'el' else ''}.png</url>",
        f"      <title>{escape(c['title'])}</title>",
        f"      <link>{c['link']}</link>",
        "    </image>",
    ]
    for it in items:
        t = it[lang]
        body = "".join(f"<p>{escape(p)}</p>" for p in t["body"])
        body += f'<p><a href="{escape(it["link"])}">{escape(c["more"])}</a></p>'
        out += [
            "    <item>",
            f"      <title>{escape(t['title'])}</title>",
            f"      <link>{escape(it['link'])}</link>",
            f'      <guid isPermaLink="{"true" if it["guid"].startswith("http") else "false"}">{escape(it["guid"])}</guid>',
            f"      <pubDate>{rfc822(it['date'])}</pubDate>",
            f"      <description>{escape(body)}</description>",
        ]
        if lang == "el" and t.get("summary"):
            out.append(f"      <kx:summary>{escape(t['summary'])}</kx:summary>")
        out.append("    </item>")
    out += ["  </channel>", "</rss>", ""]
    return "\n".join(out)


def main():
    items = json.loads(SRC.read_text(encoding="utf-8"))["items"]
    errors = check(items)
    if errors:
        print("\n".join(errors))
        sys.exit(1)
    stale = []
    for lang in ("el", "en"):
        path = ROOT / "whatsnew" / f"{lang}.xml"
        xml = feed(items, lang)
        if "--check" in sys.argv:
            if not path.exists() or path.read_text(encoding="utf-8") != xml:
                stale.append(str(path.relative_to(ROOT)))
            continue
        path.write_text(xml, encoding="utf-8")
        print("wrote", path.relative_to(ROOT))
    if stale:
        print("out of date (run tools/site_feed.py):", ", ".join(stale))
        sys.exit(1)


if __name__ == "__main__":
    main()
