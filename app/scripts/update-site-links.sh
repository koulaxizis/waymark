#!/usr/bin/env bash
# Points the site's download links at a new release and pushes that to main.
#
#   update-site-links.sh VERSION DIST
#
# VERSION is X.Y.Z (with a suffix for a pre-release), DIST the folder with the
# release's packages (tools/update_release_links.py reads their names and
# sizes; the macOS link moves only when the zip is there). Run from the root
# of a checkout of main with push rights (GITHUB_TOKEN with contents: write).
# Only warns when the push fails: the release itself is already out.
set -euo pipefail

V="$1"
DIST="$2"

python3 -I tools/update_release_links.py "$V" "$DIST" index.html el/index.html
if git diff --quiet -- index.html el/index.html; then echo "No change."; exit 0; fi
git config user.name "github-actions[bot]"
git config user.email "41898282+github-actions[bot]@users.noreply.github.com"
git add index.html el/index.html
git commit -m "Site: download links for Waymark Remote $V"
# main may have moved while the release was built or waited for the Approve.
for _ in 1 2 3; do
  if git pull --rebase origin main && git push origin HEAD:main; then exit 0; fi
  sleep 5
done
echo "::warning::Could not push the site links; update them by hand"
