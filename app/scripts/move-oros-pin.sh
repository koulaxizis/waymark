#!/usr/bin/env bash
# Opens a pull request in koulaxizis/oros that moves the Waymark APK pin.
#
#   move-oros-pin.sh VERSION SHA [NOTE]
#
# The APK for Koulaxizis Apps / F-Droid is built in koulaxizis/oros from the
# commit pinned in .github/waymark.env (commit=, version=, build=). VERSION
# is X.Y.Z (with a suffix such as -beta.1 for a pre-release), SHA the
# koulaxizis/waymark commit of the release, NOTE how the release was
# approved (it goes into the pull request text). The pull request is only
# opened: it waits in the normal queue of koulaxizis/oros.
#
# The one-click release runs this with GH_TOKEN, a token for koulaxizis/oros
# only (the OROS_PIN_TOKEN secret of the "release" environment). From Chris's
# PC, after a release made by a tag push, it runs without GH_TOKEN and uses
# the git and gh sign-in of that PC.
set -euo pipefail

V="$1"
SHA="$2"
NOTE="${3:-Opened after the Waymark release.}"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
cd "$work"

if [ -n "${GH_TOKEN:-}" ]; then
  git clone --depth 1 "https://x-access-token:${GH_TOKEN}@github.com/koulaxizis/oros.git" oros
else
  git clone --depth 1 https://github.com/koulaxizis/oros.git oros
fi
cd oros

f=.github/waymark.env
[ -f "$f" ] || { echo "::error::$f is missing in koulaxizis/oros"; exit 1; }
old_version="$(sed -n 's/^version=//p' "$f")"
old_build="$(sed -n 's/^build=//p' "$f")"
if [ "$old_version" = "$V" ] && grep -q "^commit=$SHA\$" "$f"; then
  echo "Pin already at $V (a re-run): nothing to do."; exit 0
fi

br="waymark-pin-$V"
if git ls-remote --exit-code --heads origin "$br" >/dev/null 2>&1; then
  echo "::warning::Branch $br exists in koulaxizis/oros already: its pull request is open or was handled; nothing done"
  exit 0
fi

# versionCode = (major*1e4 + minor*1e2 + patch)*100 + build, so a second beta
# or the stable after betas of the same X.Y.Z needs a higher build number to
# reach the phones.
if [ -n "$old_build" ]; then
  if [ "${old_version%%-*}" = "${V%%-*}" ]; then build=$((old_build + 1)); else build=0; fi
  sed -i "s/^build=.*/build=$build/" "$f"
else
  echo "::warning::$f has no build= line; the versionCode may not rise for a second release of ${V%%-*}"
fi
sed -i "s/^commit=.*/commit=$SHA/; s/^version=.*/version=$V/" "$f"
if git diff --quiet; then echo "Pin already at $V."; exit 0; fi

if [ -n "${GITHUB_ACTIONS:-}" ]; then
  git config user.name "github-actions[bot]"
  git config user.email "41898282+github-actions[bot]@users.noreply.github.com"
fi
git checkout -b "$br"
git commit -am "Waymark app $V"
git push origin "$br"
url="$(gh pr create --repo koulaxizis/oros --base main --head "$br" \
  --title "Waymark app $V" \
  --body "Moves the Waymark APK pin to koulaxizis/waymark@$SHA ($V), released at https://github.com/koulaxizis/waymark/releases/tag/v$V. $NOTE It waits in the normal queue of this repository.")"
echo "$url"
if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
  echo "### APK pin" >> "$GITHUB_STEP_SUMMARY"
  echo "Opened $url (waits in the koulaxizis/oros queue)" >> "$GITHUB_STEP_SUMMARY"
fi
