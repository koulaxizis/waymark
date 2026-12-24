#!/usr/bin/env bash
# Smoke tests of the Android app in an emulator, for .github/workflows/smoke.yml.
#   D1  the debug APK installs, starts, stays up 20 s without a crash, and
#       its page shows the setup screen (checked over the WebView's DevTools).
#   D2  the app connects to a real Agent on this computer and moves a slide
#       (e2e TestAndroidApp).
# Usage: android-smoke.sh <apk> <output folder>   (run from app/)
set -uo pipefail
apk=$1
out=$2
mkdir -p "$out"
res=0
row() { echo "| $1 | $2 |" >>"$out/summary.md"; echo "$1: $2"; }
printf '## Android smoke tests\n\n| Check | Result |\n| --- | --- |\n' >"$out/summary.md"

adb install -r "$apk" || { row "D1 APK starts" "FAIL: install"; exit 1; }
# The page asks for the camera once to learn the phone's real address (as on
# a phone after "Allow"); the emulator's virtual camera stands in.
adb shell pm grant site.waymarked.app android.permission.CAMERA
adb logcat -c
adb shell am start -W -n site.waymarked.app/.MainActivity
sleep 20
pid=$(adb shell pidof site.waymarked.app | tr -d '\r')
adb exec-out screencap -p >"$out/D1-start.png"
adb logcat -d >"$out/D1-logcat.txt"
# The page itself, through the WebView's DevTools socket (debug APK).
page=""
if [ -n "$pid" ] && adb forward tcp:9335 "localabstract:webview_devtools_remote_$pid" >/dev/null; then
  timeout 60 node e2e/android.mjs http://127.0.0.1:9335 --check >"$out/D1-page.txt" 2>&1
  page=$(tail -1 "$out/D1-page.txt")
  adb forward --remove tcp:9335
fi
echo "page: $page"
if [ -z "$pid" ]; then
  row "D1 APK starts" "FAIL: the app is not running after 20 s"; res=1
elif adb logcat -d -b crash | grep -q site.waymarked.app; then
  row "D1 APK starts" "FAIL: crash in the log"; res=1
elif ! echo "$page" | grep -q '"Title"'; then
  row "D1 APK starts" "FAIL: the setup screen of the page did not appear"; res=1
else
  row "D1 APK starts" "ok: running after 20 s, setup screen shown, no crash"
fi
# What the log needs when something above failed: no artifact is needed to see it.
if [ $res -ne 0 ]; then
  echo "--- WebView provider"; adb shell dumpsys webviewupdate | grep -iE "current webview package" | head -2
  echo "--- the page check"; grep -v '^console:' "$out/D1-page.txt" | tail -20
  echo "--- the app's own log"; [ -n "$pid" ] && adb logcat -d --pid="$pid" | tail -80
fi
adb shell am force-stop site.waymarked.app

if WM_ANDROID_OUT="$out" go test -tags browser,emulator -count=1 -run '^TestAndroidApp$' -v ./e2e 2>&1 | tee "$out/D2-test.txt"; then
  ua=$(grep -o 'WebView: .*' "$out/D2-test.txt" | head -1)
  row "D2 app connects to an Agent, Next" "ok: same confirmation number, slide 2 / 5 on both sides. ${ua}"
else
  row "D2 app connects to an Agent, Next" "FAIL: see D2-test.txt"; res=1
fi
[ -n "${GITHUB_STEP_SUMMARY:-}" ] && cat "$out/summary.md" >>"$GITHUB_STEP_SUMMARY"
exit $res
