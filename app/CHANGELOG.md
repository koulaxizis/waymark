# Changelog

All notable changes to Waymark Remote. Versions follow `MAJOR.MINOR.PATCH`.

## 0.3.0-beta.5 (unreleased)

- Programme: "Clear programme" in the Programme tab deletes the event programme on the Agent after a second press (Proposal 14, approved by Chris on 2027-01-02). An empty programme now leaves no `.waymark/programme.json` behind, since speaker names are personal data.
- When the app closes, it also offers to delete the programme: together with the received files in the app's own folder, or on its own in a folder the presenter picked (their other files stay).

## 0.3.0-beta.4

This beta adds a shared clipboard to full control and updates the desktop and Android build tools.

- Full control: a shared clipboard for text (Proposal 19, idea 22). During full control with mouse and keys, the operator can press "Send my clipboard" to put the text on their own clipboard onto the presenter's laptop, or "Copy the laptop's clipboard" to bring the laptop's text back. Nothing is copied by itself, only on a press. It is off by default: the presenter turns it on in the Agent, under "Allow requests for full control", and it never works in view only. Text only, up to 64 KB; the Agent's log says who used the clipboard and how many characters, never the text. Where a browser or the phone app may not touch the clipboard, a box appears to paste into or copy from. Agent Lite has no clipboard. New commands `remote.clip.set` and `remote.clip.get`, new error codes `CLIP_OFF` and `TOO_BIG`, and `clipOk` in the state.
- Android app: now built with Gradle 9.9 and Android Gradle Plugin 9.5. No change to what the app does.
- Security: updated the Wails desktop framework to 2.13.0 and its Echo dependency to 4.16.3, which close the open GitHub security alerts. Waymark Remote was not affected in practice: Echo is only used by the Wails developer server, which is not part of the released apps, and Waymark does not use the Wails setting that the Wails alert is about.
- Desktop apps: updated the Wails desktop framework to 2.17.3.

Tested here: unit tests, the browser Controller against a real Agent in headless Chromium (the shared clipboard both ways included), the Windows build and tests run as a Standard user on a GitHub Windows machine, Linux and macOS builds, and the Android build with a smoke test on an emulator. Not yet tested on real devices: the clipboard in the desktop Agents, the clipboard permission of Chrome or Edge on a real PC, the paste box on the Xiaomi phone. Everything in 0.3.0-beta.3, beta.2 and beta.1 still applies.

Something not working, or an idea? Open an issue on GitHub and paste Settings → Diagnostics → Copy text; it holds no names, addresses or keys.

## 0.3.0-beta.3

A small fix to the 0.3.0-beta.2 beta.

- File uploads: when the network dropped at the very end of an upload, the file could arrive twice, the second time as "name (2)". The Agent and Agent Lite now recognise an upload they have just finished (for 10 minutes) and keep only one copy.

Tested here: unit tests of the Agent's file store and the Agent Lite page in headless Chromium, with the same picture sent twice over a link that drops. Not yet tested on real devices. Everything in 0.3.0-beta.2 and 0.3.0-beta.1 still applies.

Something not working, or an idea? Open an issue on GitHub and paste Settings → Diagnostics → Copy text; it holds no names, addresses or keys.

## 0.3.0-beta.2

This beta adds tools for conferences with several rooms and a secretariat, and makes the browser parts more complete.

- Event programme: each room's laptop keeps a list of talks (time, speaker, title, file, minutes) in its own folder. The secretariat writes it in the new Programme tab, pastes it from a spreadsheet or imports a CSV file (Greek from Excel works too). The operator presses "Next speaker": that speaker's file opens and the talk timer is set to their minutes.
- Readiness: next to each talk the Programme tab says whether its file has arrived and whether it passed the check (Ready, With warnings, Problem, Missing), always with an icon and a word. The desktop Controller shows the count for each room in its list, for example "Programme: 4 of 6 ready · 2 missing".
- Every presentation that arrives is checked by itself in the background, and the file list shows the result next to the file.
- Laser pointer: the operator holds a finger (or the mouse) on the slide picture and a red dot follows it on the presenter's screen. It works in Waymark's own viewer (PDF, pictures, video); PowerPoint and Impress keep their own pointer.
- Messages: the operator, the secretariat and the supervisor of a laptop can send each other short messages ("the next speaker is here"). They are not kept anywhere: the laptop passes them on and forgets them, and each page forgets them when it closes.
- Agent Lite (the Agent that is only a Chrome or Edge page) now shows pictures, a folder of pictures one by one, and MP4 or WebM videos with play, pause and volume from the Controller.
- The browser Controller (waymarked.site/remote/) opens again without the internet once it has been opened once, which helps on venue networks that reach the laptop but not the internet. It keeps only its own page files.
- Bluetooth on macOS: a Mac can now be the Controller's or the Agent's end of the Bluetooth link, and the Android app's way in, as on Windows and Linux. macOS asks once for permission to use Bluetooth. This part is built and checked by our tests but has never run on a real Mac: treat it as untested.

Tested here: unit and fuzz tests of the new commands, the whole programme on an Agent (CSV, readiness, automatic check, Next speaker, a restart), and the browser Controller and Agent Lite in headless Chromium against a real Agent (laser, messages, programme, pictures, a WebM video, reload without the network). Not yet tested on real devices: the laser on a phone's touch screen, messages between two real devices, a CSV saved by a real Excel, MP4 in Agent Lite on Windows, the offline reload on the Xiaomi phone, and Bluetooth on macOS (never run on a Mac). Everything in 0.3.0-beta.1 about full control still applies.

Something not working, or an idea? Open an issue on GitHub and paste Settings → Diagnostics → Copy text; it holds no names, addresses or keys.

## 0.3.0-beta.1

Waymark Remote can now take full control of the presenter's computer from the Controller: the live screen, the mouse and the keyboard. It is meant for the moments a remote clicker is not enough: a dialog box on the speaker's laptop, a video that needs a click, a file in the wrong place. It is experimental in this beta.

How it works: the presenter turns on "Allow requests for full control" in the Agent (it is off by default). An operator or supervisor who holds the control key opens the Screen tab and presses "Full control"; the presenter is asked every time and can answer Allow, View only or No. While someone has control, a small window stays on top of everything, the slide show included, with who has control and a Stop button; Ctrl+Alt+Q (Ctrl+Option+Q on a Mac) stops it too. If the presenter moves the mouse or types, remote input waits. Letters are sent as text, so Greek typed on the Controller arrives as Greek whatever the laptop's keyboard layout. On a phone, a trackpad mode, a bar of special keys and a text box help. While someone has control, nobody new can connect to the Agent.

Settings → Diagnostics has a "Full control self-test" that checks this computer: the pointer moves for a moment and comes back.

Limits: on Linux it needs X11 (Wayland gives the live picture only); on macOS it needs the Accessibility permission; on Windows it cannot type into administrator windows, UAC prompts or the lock screen, by Windows' design. Agent Lite has no full control.

Tested on real devices: Windows 10 Pro (mouse, keyboard and Greek text into a test window, local account without raised rights). Tested in CI only: the Windows desktop of GitHub's runners, Linux X11 with Greek text, the browser Controller against a real Agent. Not yet tested: macOS on a real Mac (it builds but has never run), two physical computers, display scaling above 100%, a Standard user or a Microsoft account on a real PC, a phone's touch screen.

Something not working, or an idea? Open an issue on GitHub and paste Settings → Diagnostics → Copy text (and the self-test); it holds no names, addresses or keys.

## 0.3.0 (unreleased): full control

Full control of the presenter's computer from the Controller: live screen, mouse and keyboard (Proposal 19, wave 0.3a, approved by Chris on 2026-12-23).

- Off by default. The presenter turns on "Allow requests for full control" in the Agent; only an operator or supervisor who holds the control key can ask, and the presenter is asked every time: Allow, View only or No (no answer in 30 seconds is No).
- While someone has control, a small window stays on top of everything, the slide show included, with who it is and a Stop button; Ctrl+Alt+Q (Ctrl+Option+Q on a Mac) stops it from the keyboard. If the presenter moves the mouse or types, remote input pauses for a second.
- Control ends when the presenter stops it, the Controller lets go, someone else takes the key, the presenter turns the option off, or the link stays down for 10 seconds. Every held key and button is released at once, and the log says who had control and for how long.
- Live picture: only the parts of the screen that changed are sent, as JPEG, at up to 25 pictures a second, smaller on a relay, a phone network or Bluetooth. No video codec, so the builds stay portable.
- Input: Windows through SendInput (Greek and any other text typed as characters, so the keyboard layout does not matter; an administrator window or UAC is reported, not worked around), Linux on X11 through XTest (characters the layout lacks are mapped for a moment; Wayland is not supported and says so), macOS through Quartz events after the presenter allows Accessibility.
- Everything a Controller sends is checked: closed list of commands, role table, sequence numbers, at most 64 events and 120 a second, screen coordinates as fractions, known key names only, text of at most 256 characters without control characters.
- Controller (desktop app, browser and phone): a "Full control" button on the Screen tab asks the presenter, takes the control key first if needed, and then draws the live picture with the pointer on it. Click the picture to use the mouse and keyboard; letters are sent as text, so Greek typed on the Controller arrives as Greek. Full screen, a bar of special keys (Esc, Tab, arrows, F5, Win/⌘, Alt+Tab, Ctrl+C/V/Z), a text box for phones, and a trackpad mode for touch: one finger moves the pointer, a tap clicks, two fingers scroll or right-click, hold then drag to drag. "End control" gives it back.
- While someone has mouse and keyboard, a new connection to the Agent is refused without asking: they could otherwise answer the question on the presenter's screen themselves. End full control first.
- Input and pictures are never sent again after a lost link, so a reconnect does not press keys the operator no longer means.
- Diagnostics has a "Full control self-test": it opens the input API, moves the pointer for a moment and puts it back, sends a key no keyboard has (F24) and measures the live picture.

Wave 0.3b (Proposal 19, approved by Chris on 2026-12-23):

- Laser pointer (Β3): new command `pres.pointer` {x, y, on} for the holder, x and y from 0 to 1 across the slide. The built-in viewer draws a dot over the page, picture or video, allowing for its shape inside the screen; other drivers answer UNSUPPORTED. The Controller sends at most one move every 50 ms and always the release. Pointer moves, like full-control input, are never sent again after a lost link (`proto.Fleeting`).
- Messages (Β6): new command `msg.send` {text} for every role. The Agent checks the text (1 to 500 characters, no control or direction characters except new lines), allows 30 a minute per Controller, and passes it on as an event `msg` with who sent it and when. It keeps no copy and logs only that a message went by. Pages keep the last 100 in memory.
- Programme (11): new commands `prog.get` and `prog.set` for every role and `pres.speaker` {index} for the holder. The programme is kept in `.waymark/programme.json` in the Agent folder (at most 300 talks; times HH:MM on the 24-hour clock; minutes 0 to 600; text up to 200 characters). A row's file is found by its path or else by its name anywhere in the folder, newest version first. `pres.speaker` opens the file and records the talk; Controllers set the timer to its minutes when it changes. The state carries the talk now (`speaker`).
- Readiness (Β5): each programme row has `ready`: nofile, missing, checking, ok, warn or bad. The state carries the counts (`ready`), read again from the folder at most every 5 seconds.
- Automatic check (12): a file that arrives, and every file the programme names, is checked once per version (size and time) in the background, one at a time; the result is an event `file.checked` and the field `check` of the file list. Results stay in memory only.
- Agent Lite: pictures, folders of pictures (name order, at most 1000), MP4/M4V/WebM with `pres.media`, the laser; `prog.get` answers an empty programme and `msg.send` is unsupported (one Controller only).
- Bluetooth on macOS (0.3c, Chris's choice of 2026-12-23 to ship it untested): RFCOMM through IOBluetooth. Listen publishes a serial-port service record (macOS takes RFCOMM only for one) and reads back its channel; Dial opens the channel asynchronously. IOBluetooth runs on the main run loop; data waits in a buffer on the Go side (at most 16 MB, then the link is dropped) and writes go out one MTU at a time, Write returning when the stack has taken all of it. The app's Info.plist now has NSBluetoothAlwaysUsageDescription; a build without it (test binaries) reports no Bluetooth instead of being ended by macOS. Built and vetted on the macOS CI runner, never run on a Mac.
- Fix (after beta.2): an upload whose last answer was lost on a link that dropped no longer leaves a second copy " (2)". The Agent and Agent Lite remember each finished upload for 10 minutes (at most 256): `file.offer` for it answers with the offset at the end, and `file.done` gives the same name again without a second `file.new` event. The same file sent again on purpose within that time is likewise not stored twice. Seen in CI as a folder of 2 pictures showing 3.
- Browser Controller: a service worker keeps the page's own files and serves them when the site does not answer within 4 seconds. It touches no other request, and is not used in the Android app.

Tested here (0.3a): unit and fuzz tests of the protocol, picture encoder and input checks, the whole Agent against fake input, real injection into an X server (Xvfb) with Greek text, and the browser Controller in headless Chromium against a real Agent (ask, live picture, click, typing, Ctrl+C, Greek text, right click, end). Not tested on real hardware yet: Windows desktop (CI only), macOS (the code is compiled by CI but never run), two physical computers, the Xiaomi phone.

## 0.2.3-beta.1

First public beta of Waymark Remote. It lets a speaker's computer (the Agent) be run from another computer, a phone or a browser (the Controller) on the same network: open the presentation, move the slides, black the screen, keep time, send and receive files, see the screen and check a presentation before the talk. It runs without installation, has no accounts or tracking, and keeps presentations inside the local network. The only requests outside it are the update check on GitHub (it asks first) and a relay, if you set up your own.

What it can show: PowerPoint and LibreOffice Impress files (with the program on the Agent), PDF in its own viewer, folders of pictures, and videos (MP4 and WebM with full controls; other kinds in the computer's own player).

How to start: download the file for your system below, read the first-start notes (the builds are not signed yet), start it on the presentation computer as "Agent" and on the second computer as "Controller", and pair them with the code shown. A phone opens waymarked.site/remote/ or the Android app and pairs with the QR code.

Tested on real devices: Windows 10 Pro (local account, administrator and standard user), a Xiaomi Android phone (QR pairing, slides, files), LibreOffice Impress, PDF, pictures and video in the show window. Tested only in virtual machines or not yet: two physical computers, unplugging the cable during a show, a Microsoft account, PowerPoint, macOS (experimental), Linux on real hardware, Bluetooth, Agent Lite, pausing the computer's own video player.

Microsoft accounts: Windows often keeps the Desktop and Documents in OneDrive, so an Agent folder there would send the speakers' files to the cloud. The Agent now warns when its folder is synced by OneDrive, iCloud Drive, Dropbox or Google Drive, and Diagnostics names it; keep the app in a folder such as C:\Waymark.

Something not working, or an idea? Open an issue on GitHub (there are short forms) and paste Settings → Diagnostics → Copy text; it holds no names, addresses or keys.

Every change since 0.1 is listed in app/CHANGELOG.md.

## 0.2.3 (unreleased)

Pictures and videos (Proposal 17; Chris's choice of 2026-12-22, before the first public beta). After the real phone test a speaker asked: what if someone brings a folder of pictures, or has to play a video?

- A folder of pictures is a show: the Controller has a "Show" button on each folder, and opening a picture opens its folder starting at that picture. Pictures (JPEG, PNG, WebP, GIF) are sorted by name with numbers in order (2 before 10); hidden files, office lock files and subfolders are left out. Next, Previous, Go to, black screen and the preview work as with slides.
- Videos play in the built-in player (MP4, M4V, WebM): the Controller gets Play/Pause, −10″, +10″, From the start, Volume −/+ and Mute, and the time ("0:12 / 0:30"). Next and Previous skip 10 seconds; on the presenter's keyboard Space plays or pauses and the arrows skip. The video is served to the show window by a small server inside the app that listens on this computer only (127.0.0.1, a random port and a random address per file) and serves only the open file, so it never leaves the computer.
- Other video kinds (MOV, MKV, AVI, WMV) open in the computer's own player; the Controller can only play or pause (Space) and says so.
- The check covers pictures (unreadable or very large ones, how many) and videos (codecs that may not play: HEVC, ProRes; size and resolution; which player will be used).
- New command `pres.media`; the state says whether slides, pictures or a video are open.
- Folders get a Check button too (found in the Windows test).
- Tested on Chris's Windows 10 PC (two copies of the app, cable): folder show with Next, Previous, Go to, black screen and End; MP4 and WebM in the show window (WebView2) with every media button; MOV opened in the system player (MPC-BE there). Also tested on two Linux machines on a test network and with the phone page in an emulated Android phone. Not yet tested: whether the system player really pauses on Space, the real phone, Agent Lite with pictures or video (it still shows PDFs only).

## 0.2.2 (unreleased)

Fixes from the short test round (Proposal 16, wave B; Chris's approval of 2026-12-22). Found by driving the real windows on Chris's Windows 10 PC and on two Linux machines on a test network.

- LibreOffice Impress: Next, Previous, black screen and End went to whatever window was in front, not to the show, once the presenter had clicked anywhere else (for example on the Waymark window). `soffice` starts `soffice.bin` as a child and the show window belongs to the child, so the window search now covers the started program and its children (Windows, macOS, Linux). On Linux the newest window of the program (the show, not the editor) gets the key. Verified on Windows 10 with LibreOffice: after a click on the Agent window, Next brought the show back to the front.
- LibreOffice Impress: "Close file" left LibreOffice running with the show on screen; it now closes the children too. Verified on Windows 10.
- Windows does not always let a background program bring a window to the front (in one of two runs the show stayed behind after a click on the Agent window). Waymark now checks that the show is in front before it presses a key, tries once more the way Windows allows, and otherwise says so (new error `APP_BEHIND`, "Click the show once") instead of typing into the wrong window. This last step is not yet tested on real Windows.
- When the show window is gone, a key is no longer typed into another program: the Controller says "The presentation window was closed on the presenter's computer. Open the file again." (new error `APP_CLOSED`) instead of "No application for this file".
- The file list hides the lock files that office programs keep next to an open document (`.~lock.name#`, `~$name`).
- Still to test by hand: PowerPoint, the second PC on a real network, the phone, Bluetooth, a Microsoft account and a standard user.

## 0.2.1 (unreleased)

Ready for tests (Proposal 16, wave A; Chris's approval of 2026-12-22).

- Diagnostics in Settings: one button checks what Waymark needs on this computer and lists each finding with an icon and a word ("OK", "Warning", "Will not work", "Note"): the app and system version, an admin or standard account (and on Windows whether it is a Microsoft or a local account), each network by kind and adapter name, a TCP and a UDP port, Windows Firewall per active profile (read through its COM API, no admin; a public network or "block all incoming" is named), PowerPoint, LibreOffice, the displays, the Agent folder and the user font folder (written and removed once), Bluetooth, and whether a relay and the update check are set. "Copy text" puts a plain report on the clipboard to send. Nothing is sent by the app, and the report holds no file names, addresses, keys or user names. The details are in English. New package `internal/diag`.
- Test samples on the Agent: a "Test samples" button puts `Waymark sample.pptx` (6 slides with speaker notes in Greek and English, a missing font "Waymark Test Sans", a hidden slide, an embedded H.264 video) and `Waymark sample.pdf` (5 pages) in the Agent folder, so every test uses the same files; files already there are left as they are. Made by `scripts/make-samples.py`; a test checks that the presentation check finds the missing font, the hidden slide, the video and the pages. New package `internal/samples`.
- First start of the unsigned builds: `app/FIRST-START.md` (English and Greek) for Windows SmartScreen, the "Unblock" box and the firewall question, Smart App Control, macOS Gatekeeper (14 and 15), the Linux AppImage and Android; the release notes link to it.
- Maintenance: golang.org/x/crypto 0.61.0 → 0.62.0. The Linux release build leaves the `ubuntu-22.04` runner, which GitHub is retiring, for `ubuntu-24.04`, but builds inside an Ubuntu 22.04 container, so the AppImage still needs only glibc 2.35 and keeps running on Ubuntu 22.04 and Debian 12 (noted in `app/FIRST-START.md`).
- Untested on real devices yet: the diagnostics on Windows (firewall, account kind, PowerPoint), the samples in PowerPoint.

## 0.2.0 (unreleased)

- Builds use Go 1.26.12 (was 1.26.11), pion/webrtc v4.2.30, pion/ice v4.4.10, golang.org/x/crypto v0.61.0 and golang.org/x/net v0.65.0 (weekly repo health 2026-12-15, findings 1 and 4).
- Agent Lite (Proposal 15, wave 0.2; Chris's choice of 2026-12-05): for a laptop where no program may run, waymarked.site/remote/lite/ in Chrome or Edge becomes an Agent that holds a folder the presenter picks and shows PDFs. The Controller shows a 16-character Lite code (80 bits) under its pairing code once a relay is set, with its own "New code" button. Page and Controller stretch the code with PBKDF2-SHA256 (200,000 rounds) into a relay room, where the Controller waits, and a key that both prove with fresh nonces; then it is a pairing like any other: the same check number on both screens, the presenter accepts and may lower the role, and the page comes back for 24 hours with "resume" in the Controller's own room. The code is used up by one pairing and changes after 5 wrong tries. When both are on one network the page asks, inside the encrypted link, for a direct WebRTC channel (new message `rtc`, no STUN or TURN servers) and moves to it; the relay is the way back when it drops. Files arrive in the browser's private storage and move into the folder only once their SHA-256 matches; deleted files go to `.waymark/deleted` in the folder, since a page cannot reach the Recycle Bin. A page cannot go full screen from a remote command, so it says "F11". It cannot show the screen, check a presentation or open PowerPoint: those answer "not supported". Untested on real devices yet.
- Fix: the phone page and the Android app could not reach a relay on another domain, because the page's content policy allowed connections to its own site only; it now allows WebSocket connections (`wss:`, `ws:`). The browser tests had turned that policy off, so they did not see it.
- Relay address and key fields are styled like the other fields, in Settings, on the phone page and in Agent Lite.

- The phone over Bluetooth (Proposal 14 point 2, wave 0.2): when no network and no relay reach the presentation computer, the Android app opens an RFCOMM stream to it and the page runs the relay's handshake and AES-256-GCM boxes over it, each message with a 4-byte length in front. The Agent opens a Bluetooth door at start when it has an adapter and gives its address ("MAC/channel") to paired pages with its other addresses; a stream must name a page that is away and prove its resume key, or it is closed. The page tries it 10 s after losing the link, after the relay, every 10 s, and moves back to a direct link when one answers. The top bar shows "over Bluetooth". The computer must be paired with the phone in Android's settings once; Android 12+ asks once for "Nearby devices". A browser cannot do this, only the app. Untested on real devices yet.
- Presentation check without AI (Proposal 15, wave 0.2; spec of 21/11/2026): a Check button on the open file and in each presentation's file actions. The Agent checks the file on the laptop that will show it and every role sees the result; each finding says "Will not work", "Warning", "Note" or "OK" in words, worst first. For .pptx: fonts neither installed nor embedded, linked videos that are missing or online, video codecs that will not play (ProRes off a Mac, HEVC on Windows and Linux), features of PowerPoint 2019/365 (Morph, Zoom, 3D models), hidden slides, macros, linked files (Excel, OLE), the slide shape against the displays, the file size. For .odp: fonts. For .pdf: fonts not embedded, page count and size. For .key: export to PPTX or PDF unless on a Mac; old .ppt is named as such. Two fixes for operators and supervisors, from files in the shared folder only: install a missing font for the current user (no admin: %LOCALAPPDATA%\Microsoft\Windows\Fonts with its HKCU value on Windows, ~/Library/Fonts on macOS, ~/.local/share/fonts on Linux), and relink missing videos in a copy "name (Waymark).pptx"; the speaker's file is never changed. New commands `file.check` (every role) and `file.fix` (operator, supervisor). Video conversion (needs ffmpeg) and the per-slide open test stay for later.
- File versions (Proposal 15, Β4): a file sent again under the same name is still kept as "name (2)", nothing is overwritten, and the file list now marks the newest copy "newer version" and the others "older version". When a newer version of the open presentation arrives, the Control tab says so with an "Open it" button.
- Screen view (Proposal 15, wave 0.2): operators and supervisors get a Screen tab that shows the Agent's screen as snapshots, 2, 3 or 5 a second (JPEG, up to 1600 px, scaled to the window), with a choice of display when there are several. It asks only while the tab is open and the page is in view. The Agent names whoever is watching in a banner with a Stop button, and a switch ("Connected operators may see my screen", on by default, kept in the settings) turns it off. Windows needs no admin rights; macOS asks once for Screen Recording; Linux needs an X11 session. New command `screen.shot`, at most 5 pictures a second for each Controller; new error `SCREEN_OFF`. The secretariat cannot see the screen.

## 0.1.2 (unreleased)

- The phone over the relay (planned in 0.1.1): the phone page and the Android app take a relay address and access key in the setup step, and tell the Agent. When the phone and the computer share no network, the page joins the Agent's room on the relay and the two run their own encrypted channel over it (AES-256-GCM, keys from the pairing's resume key and fresh nonces from both sides), so the relay sees only ciphertext and a replayed or reordered message ends the link. The Agent keeps the relay in memory only. While on the relay, the page tries the direct way every 20 s and moves back to it when it answers. The top bar shows "over relay (internet)".
- The relay takes the access key from a browser too, as the WebSocket subprotocol `k.<key in hex>` (a browser cannot set the Authorization header on a WebSocket). Both the Cloudflare Worker and `waymark-relay`; redeploy the Worker to use the phone over it.
- Talk timer on the Controller (Proposal 15, Β1): set the minutes, start, pause, reset. It turns amber with "Time almost up" in the last 5 minutes and red with "Over time" after, counting on as "+m:ss". The phone vibrates at 5 minutes, 1 minute and the end. The timer runs on the Controller only and works without the control.
- The slide now and the next one, with the speaker notes (Proposal 15, Β2): the Controller shows both slides as small pictures and the notes of this slide under them, on the phone and the desktop. PowerPoint gives pictures and notes; the built-in PDF viewer gives pictures; LibreOffice and the system viewer, driven by keystrokes, give neither and the panel stays hidden. The Agent draws a slide once per open file and keeps it, and draws the one after next ahead. New command `slide.preview`, for operators and supervisors, without the control.
- Fixes after the tests of Proposal 15: file actions on the phone are finger-sized, with rename and delete under a "⋯" menu (Δ1); the slide field has a hint, a number keyboard and goes on Enter (Δ2); the Agent folds its code card into one "Connect with a code" button once someone is connected (Δ3); "Close file", "New code", "Refresh", "Disconnect" and the folder buttons look like buttons (Δ4); a link under a millisecond shows "<1 ms" (Δ5); the log folds away, closed by default (Δ6); the camera question on the phone says plainly why it is asked (Δ7).
- Bluetooth as the last way (Proposal 14): when a phone shares its connection over Bluetooth and the computer joins it, Waymark takes that network as a Bluetooth path. The order is cable, Wi-Fi, mobile data, relay, Bluetooth; Bluetooth is tried only when the others fail, and the link moves back as soon as a better path answers. Both ends show "over Bluetooth".
- Bluetooth link between two computers (Proposal 14): the Controller opens a Bluetooth serial channel (RFCOMM) next to its network port, and paired Agents learn its address over the encrypted link. When cable, Wi-Fi, mobile data and the relay all fail, the Agent reconnects over Bluetooth, and moves back as soon as a network answers. Windows and Linux, no admin rights; the two computers must be paired once in the system's Bluetooth settings. About 100 to 250 KB/s within some 10 m: enough for slide commands, slow for large files, which resume where they stopped. macOS and the phone come later.
- Bluetooth clicker in the Android app (Proposal 14): the phone becomes a Bluetooth keyboard for the presentation computer, with Next, Previous, Start, Black screen and End (Page Down, Page Up, F5, B, Esc). It works with any presentation program, with no Agent and no network. While connected, the volume buttons change slides. Pair once from the computer's Bluetooth settings. Android 9 or later, on phones that keep the Bluetooth keyboard profile; it asks for the "Nearby devices" permission.
- Builds use Go 1.26.11 (toolchain line in go.mod; was 1.26.0, eleven security releases behind) and pion/webrtc v4.2.29 (weekly repo health 2026-11-24, findings 1 and 3).
- The update check asks first: on the first start the app asks whether to look for new stable versions, because the check sends one request to GitHub, which sees the IP address. Until the answer, and after a no, nothing is sent. Settings keeps the switch. Earlier versions had it on without asking; they are asked once too (compliance audit 2026-11-23, proposal 5).
- Settings links to the privacy page (waymarked.site/privacy/), and so does the footer of the browser Controller and the Android app (proposal 1).
- The settings file `waymark-remote.json` and the auto-send ledger are written readable by the owner only (0600 on macOS and Linux), since the settings can hold the relay access key. Settings explains that the key is stored unencrypted next to the app (proposal 6).

## 0.1.1 (unreleased)

- Relay for when the computers share no network (Proposal 13): the last path after cable, Wi-Fi and mobile data. Off by default. Set its address and access key once in the Controller's Settings; paired Agents learn it over the encrypted link. The relay joins two WebSockets and sees only the encrypted channel. The link moves back to a network as soon as one answers. Both ends show "over relay (internet)".
- Your own relay in one step: a Cloudflare Worker with a Deploy button (`app/relay-worker`, free plan) or the `waymark-relay` program for your own server, in the Releases.
- The phone does not use the relay yet (planned for 0.1.2).
- Android app: the page no longer draws under the status bar on Android 15 (edge to edge); the first fix padded the WebView, which draws over its own padding, so the padding now goes on a frame around it. The web page also keeps clear of the status bar and home bar on phones that draw edge to edge.

## 0.1.0 (unreleased)

First version: presentation and files.

- One portable app (`WaymarkRemote.exe`, no installer, no admin) that runs as Agent on the presenter laptop or as Controller with the role operator, secretariat or supervisor.
- Pairing with a 12-character code: the Controller listens, the Agent dials out, so the presenter laptop never opens a port. CPace key exchange, 4-digit check number, the presenter accepts and may lower the role. Reconnects on its own for 24 hours.
- Encrypted channel (AES-256-GCM), closed command list, roles checked by the Agent on every command, one holder of the control key, the supervisor can always take it, "Disconnect all" on the Agent.
- Presentation: PowerPoint through COM on Windows (all commands, slide n/N), built-in PDF viewer with pdf.js (all commands, n/N, full screen on the second screen), LibreOffice Impress and the system viewer with keystrokes.
- Files: folder tree, upload of files and folders with drag and drop, resume after a drop, SHA-256 check, never overwrites (" (2)"), delete to the Recycle Bin, download, rename, new folder. The file in use cannot be renamed or deleted.
- Operator auto-send folder per Agent (Proposal 6), one way only.
- Keeps the laptop awake during a show; asks on close whether to delete received files.
- New stable version notice from GitHub Releases, off in Settings; never during a show; no automatic install.
- Controller in any browser (phone, tablet, laptop) at waymarked.site/remote/, nothing to install: the Agent shows a QR, the page shows a return code, they connect over an encrypted WebRTC data channel on the local network. Same roles, control key, presentation pad and files as the desktop Controller. The page loads once from the site; commands and files never pass through it. A browser that loses the link comes back by itself for 24 hours, after a reload too, with no new QR.
- Android app `site.waymarked.app`: the same page bundled in the APK, works offline, scans the QR, saves downloads into Downloads/Waymark, keeps the screen on while connected.
- Linux AppImage (uses the system WebKitGTK 4.1) and macOS universal .app (not notarized: first start with right-click > Open). There the drivers are the built-in PDF viewer, LibreOffice Impress and the system viewer; keystrokes through System Events on macOS (Accessibility permission once) and xdotool on Linux X11. Wayland allows no keystrokes: use the built-in viewer.
- A link that does not drop (Proposal 13): the devices use every network they share, cable first, then Wi-Fi, then mobile data, and move to a better one when it comes back. A 1-second heartbeat finds a lost link in 3 seconds; a slide command made during a drop is sent again on the new link and runs once, or is refused at once on the phone, never late. The phone comes back without a new QR; if the laptop's firewall blocks it, the phone shows a code to type on the Agent. Both ends show the network in use ("over cable", "over Wi-Fi", "over mobile data").
- Greek and English, dark and light theme (pine green palette v1).
