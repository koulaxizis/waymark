#!/usr/bin/env python3
"""Weekly site check for waymarked.site (run by .github/workflows/site-check.yml).

Checks, using the Python standard library only:
- every page in sitemap.xml answers 200 over HTTPS;
- http:// redirects to https://;
- the TLS certificate is valid for at least MIN_DAYS more days;
- every local link and asset (href/src on the same host) on those pages answers 200;
- every sitemap page has a canonical link and the share tags (og:title, og:description,
  og:image with its 1200x630 size, twitter:card), and its og:image answers 200.
External links are not checked here (their status is often uncertain).
Writes a Markdown report to the path in argv[1] and exits 1 if anything failed.
"""
import datetime
import html.parser
import socket
import ssl
import sys
import urllib.error
import urllib.parse
import urllib.request
import xml.etree.ElementTree as ET

HOST = "waymarked.site"
BASE = f"https://{HOST}/"
MIN_DAYS = 14  # Let's Encrypt (GitHub Pages) renews about 30 days before expiry
UA = "waymark-site-check (GitHub Actions)"


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


def fetch(url, follow=True):
    opener = urllib.request.build_opener() if follow else urllib.request.build_opener(NoRedirect)
    req = urllib.request.Request(url, headers={"User-Agent": UA})
    try:
        with opener.open(req, timeout=30) as r:
            return r.status, r.headers, r.read()
    except urllib.error.HTTPError as e:
        return e.code, e.headers, b""


SHARE_TAGS = ("og:title", "og:description", "og:image", "og:image:width", "og:image:height", "twitter:card")


class Links(html.parser.HTMLParser):
    def __init__(self):
        super().__init__()
        self.found = set()
        self.meta = {}
        self.canonical = None

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        if tag == "meta" and (a.get("property") or a.get("name")):
            self.meta.setdefault(a.get("property") or a.get("name"), a.get("content") or "")
        if tag == "link" and a.get("rel") == "canonical":
            self.canonical = a.get("href")
        for name, value in attrs:
            if name in ("href", "src") and value:
                self.found.add(value)


def cert_days_left():
    ctx = ssl.create_default_context()
    with socket.create_connection((HOST, 443), timeout=30) as sock:
        with ctx.wrap_socket(sock, server_hostname=HOST) as tls:
            not_after = tls.getpeercert()["notAfter"]
    expires = datetime.datetime.strptime(not_after, "%b %d %H:%M:%S %Y %Z").replace(tzinfo=datetime.timezone.utc)
    return (expires - datetime.datetime.now(datetime.timezone.utc)).days


def main():
    report = sys.argv[1] if len(sys.argv) > 1 else "site-check.md"
    failures, lines = [], []

    try:
        days = cert_days_left()
        lines.append(f"- TLS certificate: {days} days left")
        if days < MIN_DAYS:
            failures.append(f"TLS certificate expires in {days} days")
    except Exception as e:  # noqa: BLE001
        failures.append(f"TLS check failed: {e}")

    status, headers, _ = fetch(f"http://{HOST}/", follow=False)
    location = (headers or {}).get("Location", "") if headers else ""
    if status in (301, 302, 307, 308) and location.startswith("https://"):
        lines.append(f"- http → https: {status}")
    else:
        failures.append(f"http://{HOST}/ does not redirect to https (status {status}, Location {location!r})")

    status, _, body = fetch(BASE + "sitemap.xml")
    pages = [BASE]
    if status == 200:
        ns = {"s": "http://www.sitemaps.org/schemas/sitemap/0.9"}
        pages = [loc.text.strip() for loc in ET.fromstring(body).findall("s:url/s:loc", ns)] or pages
    else:
        failures.append(f"sitemap.xml: {status}")

    local = set()
    for page in pages:
        status, _, body = fetch(page)
        lines.append(f"- {page}: {status}")
        if status != 200:
            failures.append(f"{page}: {status}")
            continue
        parser = Links()
        parser.feed(body.decode("utf-8", "replace"))
        missing = [t for t in SHARE_TAGS if not parser.meta.get(t)] + ([] if parser.canonical else ["canonical"])
        if missing:
            failures.append(f"{page}: missing share tags {', '.join(missing)}")
        elif (parser.meta["og:image:width"], parser.meta["og:image:height"]) != ("1200", "630"):
            failures.append(f"{page}: og:image is not declared 1200x630")
        if parser.meta.get("og:image"):
            parser.found.add(parser.meta["og:image"])
        for link in parser.found:
            url = urllib.parse.urljoin(page, link)
            parts = urllib.parse.urlsplit(url)
            if parts.scheme in ("http", "https") and parts.hostname == HOST:
                local.add(urllib.parse.urlunsplit((parts.scheme, parts.netloc, parts.path, parts.query, "")))

    bad = 0
    for url in sorted(local):
        status, _, _ = fetch(url)
        if status != 200:
            bad += 1
            failures.append(f"broken local link: {url} ({status})")
    lines.append(f"- local links and assets checked: {len(local)}, broken: {bad}")

    with open(report, "w", encoding="utf-8") as f:
        f.write("# Site check " + datetime.date.today().isoformat() + "\n\n")
        f.write("\n".join(lines) + "\n")
        if failures:
            f.write("\n## Failures\n\n" + "\n".join(f"- {x}" for x in failures) + "\n")
    with open(report, encoding="utf-8") as f:
        print(f.read())
    sys.exit(1 if failures else 0)


if __name__ == "__main__":
    main()
