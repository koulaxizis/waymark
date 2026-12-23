# First start of the unsigned builds / Πρώτη εκκίνηση

Waymark Remote is not signed with a paid certificate yet, so each system warns once. Nothing is installed and no admin rights are needed. Check the file against `SHA256SUMS.txt` of the release before the first start.

Το Waymark Remote δεν έχει ακόμα υπογραφή με πληρωμένο πιστοποιητικό, οπότε κάθε σύστημα προειδοποιεί μία φορά. Δεν εγκαθίσταται τίποτα και δεν χρειάζονται δικαιώματα διαχειριστή.

## Windows 10 and 11

1. Double-click `WaymarkRemote-….exe`.
2. Windows shows "Windows protected your PC" / «Τα Windows προστάτευσαν τον υπολογιστή σας».
3. Click "More info" / «Περισσότερες πληροφορίες», then "Run anyway" / «Εκτέλεση οπωσδήποτε».
4. If that button is missing (some company or school PCs): right-click the file, Properties / Ιδιότητες, tick "Unblock" / «Κατάργηση αποκλεισμού», OK, and start it again.
5. The first time a Controller waits for its Agents, Windows Firewall may ask about the network. Choose "Allow" / «Να επιτρέπεται» for private networks. A Standard user cannot allow it: the Agent then still works, because it only dials out, and Settings → Diagnostics shows what the firewall does.

6. Signed in with a Microsoft account? Windows often keeps the Desktop and Documents in OneDrive. Put the exe in a folder outside OneDrive (for example `C:\Waymark`), or the Agent's files would be synced to the cloud; the Agent says so when its folder is synced. / Με λογαριασμό Microsoft η Επιφάνεια εργασίας και τα Έγγραφα είναι συχνά στο OneDrive. Βάλτε το exe σε φάκελο έξω από το OneDrive (π.χ. `C:\Waymark`), αλλιώς τα αρχεία του Agent ανεβαίνουν στο cloud· το Agent το λέει όταν ο φάκελός του συγχρονίζεται.

Windows 11 with Smart App Control on blocks unsigned programs with no way around it. Use the browser Controller (waymarked.site/remote/) or Agent Lite (waymarked.site/remote/lite/) on that laptop.

## macOS

1. Unzip and move `Waymark Remote.app` where you like.
2. macOS 14 and older: right-click the app, Open / Άνοιγμα, then Open again.
3. macOS 15 and newer: double-click once, close the warning, then System Settings → Privacy & Security / Απόρρητο και ασφάλεια → "Open Anyway" / «Άνοιγμα ούτως ή άλλως», and confirm.
4. Keystrokes to Keynote and other apps need Accessibility once; the screen view needs Screen Recording once.

## Linux

1. `chmod +x WaymarkRemote-….AppImage` (or Properties → Allow executing).
2. It needs WebKitGTK 4.1 and FUSE 2 from the system (`libwebkit2gtk-4.1-0`, and `libfuse2t64` on Ubuntu 24.04 and newer or Debian 13, `libfuse2` on older ones).
3. It runs on Ubuntu 22.04, Debian 12, Fedora 36, Linux Mint 21 or newer (it is built against glibc 2.35).
4. On Wayland there are no keystrokes to other apps: use the built-in PDF viewer.

## Android (Xiaomi and others)

1. Install Koulaxizis Apps and add Waymark from it (or F-Droid, Droid-ify, Obtainium with the same repository).
2. The first time, Android asks to allow "Install unknown apps" / «Εγκατάσταση άγνωστων εφαρμογών» for the store app. On Xiaomi (HyperOS, MIUI) confirm the security scan that follows.
3. Bluetooth (clicker, link to the PC) asks once for "Nearby devices" / «Κοντινές συσκευές».

## When something fails

Settings → Diagnostics checks the networks, the firewall, PowerPoint, Bluetooth and the folder, and gives a text to copy. It sends nothing by itself and holds no file names, addresses or keys.
