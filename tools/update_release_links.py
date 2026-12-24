#!/usr/bin/env python3
"""Points the site's download links at a new Waymark Remote release.

    update_release_links.py VERSION DIST PAGE [PAGE ...]

The one-click release runs this after publishing. VERSION is X.Y.Z (with
any -beta.N suffix), DIST the folder with the published packages. In each
page it moves the Windows, Linux and macOS download links, SHA256SUMS.txt,
the release notes link and the "Version", "Έκδοση" and "Remote" version
labels from the version the Windows link shows to VERSION, and writes each
package's size in MB next to its link. The macOS link moves only when the
macOS zip is in DIST, so it keeps pointing at a file that exists.

The beta wording around the links is not touched: the release PR changes
it by hand when a version is no longer a beta. Exits 0 when nothing
changed.
"""

import os
import re
import sys

REPO = "https://github.com/koulaxizis/waymark/releases"
VER = r"[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.]+)?"
# file name pattern -> the package name in DIST for VERSION
PACKAGES = {
    "windows": ("WaymarkRemote-{v}-windows-x64.exe", r"WaymarkRemote-" + VER + r"-windows-x64\.exe"),
    "linux": ("WaymarkRemote-{v}-linux-x86_64.AppImage", r"WaymarkRemote-" + VER + r"-linux-x86_64\.AppImage"),
    "macos": ("WaymarkRemote-{v}-macos.zip", r"WaymarkRemote-" + VER + r"-macos\.zip"),
}


def size_mb(path):
    return max(1, round(os.path.getsize(path) / 1_000_000))


def update(text, version, dist):
    m = re.search(re.escape(REPO) + r"/download/v(" + VER + r")/WaymarkRemote-", text)
    if not m:
        return text
    old = m.group(1)
    have = {k: os.path.join(dist, name.format(v=version)) for k, (name, _) in PACKAGES.items()}
    have = {k: p for k, p in have.items() if os.path.exists(p)}
    for key, (name, pattern) in PACKAGES.items():
        if key not in have:
            continue
        new = name.format(v=version)
        link = re.escape(REPO) + r"/download/v" + VER + "/" + pattern

        def one(line_match, new=new, path=have[key]):
            line = re.sub(link, REPO + "/download/v" + version + "/" + new, line_match.group(0))
            # "<small>.exe · 21 MB</small>" on the same line
            return re.sub(r"(·\s*)[0-9]+(\s*MB)", lambda s: s.group(1) + str(size_mb(path)) + s.group(2), line)

        text = re.sub(r"[^\n]*" + link + r"[^\n]*", one, text)
    if os.path.exists(os.path.join(dist, "SHA256SUMS.txt")):
        text = re.sub(re.escape(REPO) + r"/download/v" + VER + r"/SHA256SUMS\.txt",
                      REPO + "/download/v" + version + "/SHA256SUMS.txt", text)
    text = re.sub(re.escape(REPO) + r"/tag/v" + VER + r'(?=")', REPO + "/tag/v" + version, text)
    for label in ("Version ", "Έκδοση ", "Remote "):
        text = text.replace(label + old, label + version)
    return text


def main():
    if len(sys.argv) < 4:
        sys.exit(__doc__)
    version, dist, pages = sys.argv[1], sys.argv[2], sys.argv[3:]
    if not re.fullmatch(VER, version):
        sys.exit("not a version: " + version)
    for page in pages:
        with open(page, encoding="utf-8") as f:
            old = f.read()
        new = update(old, version, dist)
        if new != old:
            with open(page, "w", encoding="utf-8") as f:
                f.write(new)
            print("updated", page)


if __name__ == "__main__":
    main()
