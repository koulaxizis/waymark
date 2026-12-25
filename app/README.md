# Waymark Remote

Portable app for conferences: the operator opens and drives the presentation on the presenter laptop and moves files to it, over the local network, without admin rights and without any server. Part of [Waymark](https://waymarked.site). MIT.

The design and every decision live in the Waymark plan document. This folder holds the code of version 0.1 (presentation and files).

## Layout

| Path | What |
|---|---|
| `cmd/waymark-remote` | The Wails app (Go + plain HTML/CSS/JS in `frontend/`) |
| `internal/code` | The typed pairing codes (Crockford base32) |
| `internal/secure` | Frames, AES-256-GCM channel, key helpers |
| `internal/pair` | Pairing: Controller listens, Agent dials out, CPace, resume |
| `internal/proto` | Messages, commands, error codes, roles and what each may do |
| `internal/files` | The Agent folder: path checks, resumable uploads, Recycle Bin |
| `internal/pres` | Presentation drivers: PowerPoint COM, Impress, system viewer |
| `internal/agent` | Agent logic: roles, control key, state reports |
| `internal/controller` | Controller logic: links, calls, uploads, downloads |
| `internal/rtc` | Flow B: the Agent side of the browser Controller (QR, return code, ICE-lite WebRTC) |
| `../remote` | The browser Controller page, served at waymarked.site/remote/ |
| `android` | The Android app `site.waymarked.app`, a WebView shell around the same page |
| `internal/diag` | Diagnostics in Settings: a report to copy, sends nothing |
| `internal/samples` | Sample .pptx and .pdf for tests (made by `scripts/make-samples.py`) |
| `e2e` | The browser page in headless Chromium against a real Agent |

## First start

The builds are not signed yet. [FIRST-START.md](FIRST-START.md) says how to start them on Windows (SmartScreen), macOS (Gatekeeper), Linux and Android.

## Build

Go 1.24 or newer. The Windows exe cross-compiles from any OS without CGO:

```sh
cd app
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -tags desktop,production \
  -ldflags "-s -w -H windowsgui -X main.Version=0.1.0" -o WaymarkRemote.exe ./cmd/waymark-remote
```

`rsrc_windows_amd64.syso` carries the icon and the manifest (runs as invoker, never asks for admin). Rebuild it after changing `winres/` with `go-winres make --in winres/winres.json --out rsrc --arch amd64`.

Tests: `go test -race ./internal/...` (includes an Agent ↔ Controller run on loopback). The browser test needs Node and Playwright: `go test -tags browser ./e2e`.

`remote/` shares `i18n.js`, `style.css` and `palette.css` with the desktop app. After changing them run `scripts/sync-web.sh`; CI checks the copies match.

Android: JDK 17 and the Android SDK, then `cd android && ./gradlew assembleDebug`. The build copies `remote/` into the APK. CI uploads a debug APK for every pull request.

## Release

One click, no PC (`.github/workflows/release-oneclick.yml`):

1. A pull request "Release vX.Y.Z" puts `X.Y.Z` in `app/RELEASE` (a suffix such as `-beta.1` makes a pre-release) and adds a `## X.Y.Z` section to `CHANGELOG.md`, which becomes the release notes. Merging it publishes nothing.
2. On `main` the workflow checks the number (well formed, higher than every tag, not tagged yet, notes present) and builds every package with the jobs of `remote-release.yml`.
3. The publish job waits in the `release` environment. Its required reviewer, koulaxizis, gets a GitHub notification and presses Approve on github.com in a browser (the GitHub Mobile app shows the waiting job but no Approve button). Reject, or no answer, publishes nothing. The job refuses to publish if the environment has lost its reviewer or the run has no Approve from koulaxizis.
4. After the Approve the workflow checks that the tag and the release do not exist yet (a re-run of the same run may go on), then creates the tag and the release with `SHA256SUMS.txt`, points the site's download links at it (`tools/update_release_links.py`), and, with the `release` environment secret `OROS_PIN_TOKEN`, opens a pull request that moves the APK pin in `koulaxizis/oros` (`.github/waymark.env`); it waits in that repository's own queue.

If no macOS runner is free, the release goes out without the macOS zip and the site keeps the older macOS link; re-running the failed jobs adds it and asks for the Approve again.

Pull requests that change these files run a dry run (checks and builds, no publish), and so does a manual run with "dry_run" ticked.

One-time setup on github.com: Settings → Environments → New environment `release` → Required reviewers: koulaxizis; leave "Prevent self-review" off; Deployment branches and tags: Selected, `main`. For the APK pin, a fine-grained token for `koulaxizis/oros` only (Contents and Pull requests: read and write; Commit statuses and Actions: read), saved as the secret `OROS_PIN_TOKEN` of the `release` environment (not as a repository secret).

Fallback from a PC, after Chris's yes to a specific version:

1. A pull request adds the `## X.Y.Z` section to `CHANGELOG.md` only. It leaves `app/RELEASE` alone, so that no one-click run starts for the same version.
2. The tag `vX.Y.Z` is pushed from the PC (or, on github.com, a new release is drafted with a new tag and published). `remote-release.yml` builds, publishes and, for the highest version tag, points the site's download links at it.
3. From the same PC, `app/scripts/move-oros-pin.sh X.Y.Z <commit>` opens the pull request that moves the APK pin in `koulaxizis/oros`, with the PC's own sign-in; the token in the `release` environment stays there.

If a one-click run for the same version still waits for its Approve, its publish job stops without publishing anything, because the tag exists already; reject that run. `remote-release.yml` adds the signed APK when the repository has the secrets `WAYMARK_KEYSTORE_B64` (the keystore, base64), `WAYMARK_KEYSTORE_PASSWORD`, `WAYMARK_KEY_ALIAS` and `WAYMARK_KEY_PASSWORD`. The update notice in the app offers only the latest stable release.

## Third-party code

- [pdf.js](https://github.com/mozilla/pdf.js) 4.10.38, Apache-2.0, in `cmd/waymark-remote/frontend/vendor/pdfjs/`.
- [jsQR](https://github.com/cozmo/jsQR) 1.4.0, Apache-2.0, in `../remote/vendor/`.
- Go modules listed in `go.mod` (Wails MIT, Pion MIT, filippo.io/cpace BSD-3, go-ole MIT, golang.org/x BSD-3).
