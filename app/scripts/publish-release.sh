#!/usr/bin/env bash
# Publishes a GitHub Release from the packages the release workflows built.
#
#   publish-release.sh TAG SHA DIST
#
# TAG is vX.Y.Z (a suffix such as -beta.1 makes a pre-release), SHA the
# commit the tag points to (or will point to, when the tag does not exist
# yet), DIST the folder with the packages. Writes SHA256SUMS.txt, takes the
# notes from the "## X.Y.Z" section of app/CHANGELOG.md and creates the
# release, or adds the files to it when it exists already (a release made on
# github.com, or a second run that brings the macOS build). Needs GH_TOKEN
# with contents: write and GITHUB_REPOSITORY.
set -euo pipefail

TAG="$1"
SHA="$2"
DIST="$3"
V="${TAG#v}"

[ -d "$DIST" ] && ls "$DIST"/* >/dev/null 2>&1 || { echo "::error::No packages in $DIST"; exit 1; }

# SHA256SUMS.txt lists every package, the older ones too when the release
# exists and this run only brings the missing macOS build.
if gh release view "$TAG" >/dev/null 2>&1; then
  mkdir -p "$DIST/.old"
  gh release download "$TAG" --dir "$DIST/.old" --pattern '*' --skip-existing >/dev/null 2>&1 || true
  for f in "$DIST"/.old/*; do
    [ -e "$f" ] || continue
    b=$(basename "$f")
    [ "$b" = SHA256SUMS.txt ] && continue
    [ -e "$DIST/$b" ] || mv "$f" "$DIST/$b"
  done
  rm -rf "$DIST/.old"
fi
rm -f "$DIST/SHA256SUMS.txt"
(cd "$DIST" && sha256sum -- * > SHA256SUMS.txt && cat SHA256SUMS.txt)

PRE=""
case "$TAG" in *-*) PRE="--prerelease" ;; esac
NOTES="$(awk -v v="## ${V}" '$0 ~ "^## " {p = ($0 == v || index($0, v " ") == 1)} p' app/CHANGELOG.md)"
NOTES="${NOTES:-See app/CHANGELOG.md}"$'\n\n'"First start of these unsigned builds (SmartScreen, Gatekeeper, AppImage, Android): https://github.com/${GITHUB_REPOSITORY}/blob/${TAG}/app/FIRST-START.md"
if ! ls "$DIST"/*macos* >/dev/null 2>&1; then
  NOTES="$NOTES"$'\n\n'"The macOS build is not in this release yet (no GitHub macOS runner was free that day)."
fi

if gh release view "$TAG" >/dev/null 2>&1; then
  gh release upload "$TAG" "$DIST"/* --clobber
  gh release edit "$TAG" $PRE --title "Waymark Remote ${V}" --notes "$NOTES"
else
  gh release create "$TAG" "$DIST"/* $PRE --target "$SHA" --title "Waymark Remote ${V}" --notes "$NOTES"
fi
