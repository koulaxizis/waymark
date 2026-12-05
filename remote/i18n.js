// Greek and English strings. Greek is the default.
const S = {
  el: {
    settings: "Ρυθμίσεις", disconnectAll: "Αποσύνδεση όλων", updateGet: "Λήψη", later: "Αργότερα",
    updateAvail: "Νέα σταθερή έκδοση {0} διαθέσιμη.", upToDate: "Έχεις την πιο πρόσφατη έκδοση.", noInternet: "Δεν υπάρχει σύνδεση στο ίντερνετ.",
    setupTitle: "Τι είναι αυτός ο υπολογιστής;", setupLead: "Το επιλέγεις μία φορά. Αλλάζει από τις Ρυθμίσεις.",
    modeAgent: "Agent", modeAgentText: "Ο υπολογιστής του ομιλητή. Δέχεται αρχεία και παίζει την παρουσίαση.",
    modeController: "Controller", modeControllerText: "Ο υπολογιστής του χειριστή, της γραμματείας ή της εποπτείας.",
    roleLead: "Ρόλος:", role_operator: "Χειριστής", role_secretariat: "Γραμματεία", role_supervisor: "Εποπτεία",
    nameLabel: "Όνομα που βλέπουν οι άλλοι", start: "Έναρξη",
    phone: "Κινητό ή browser", phoneLead: "Για Controller σε κινητό, tablet ή άλλο υπολογιστή χωρίς εγκατάσταση.",
    phoneShow: "Δείξε QR", phoneCopy: "Αντιγραφή συνδέσμου", phoneCopied: "Ο σύνδεσμος αντιγράφηκε. Ισχύει για μία σύνδεση.", phoneStep2: "Σκάναρε το QR, πάτα «Σύνδεση» στη σελίδα και γράψε εδώ τον κωδικό που δείχνει.",
    phoneValid: "Ισχύει ακόμα {0}′.", phoneExpired: "Το QR έληξε. Δείξε νέο.",
    phoneWaiting: "Περιμένω τη σελίδα…", errReturnCode: "Ο κωδικός δεν ταιριάζει με αυτό το QR. Έλεγξε τα γράμματα.",
    errPhoneReach: "Δεν ήρθε τίποτα από το κινητό. Είναι στο ίδιο δίκτυο; Πάτησε «Σύνδεση» στη σελίδα;",
    errPhoneQR: "Η σελίδα δεν έχει αυτό το QR. Σκάναρε ξανά.",
    w_scanLead: "Σκάναρε με την κάμερα του κινητού το QR που δείχνει ο Agent στην κάρτα «Κινητό ή browser».",
    w_scan: "Σάρωση QR", w_paste: "Ή επικόλλησε εδώ τον σύνδεσμο του QR", w_badQR: "Αυτό δεν είναι QR του Waymark.",
    w_you: "Αυτή η συσκευή", w_continue: "Συνέχεια",
    c_title: "Clicker μέσω Bluetooth", c_open: "Άνοιγμα clicker", c_host: "Υπολογιστής", c_back: "Πίσω",
    c_lead: "Το κινητό γίνεται πληκτρολόγιο Bluetooth για τον υπολογιστή της παρουσίασης. Δουλεύει με κάθε πρόγραμμα παρουσίασης, χωρίς Agent και χωρίς δίκτυο.",
    c_visible: "Ορατό για σύζευξη", c_noHosts: "Δεν υπάρχει ακόμα συζευγμένος υπολογιστής.",
    c_pairHint: "Πρώτη φορά: πάτα «Ορατό για σύζευξη» και στον υπολογιστή Ρυθμίσεις → Bluetooth → Προσθήκη συσκευής. Μετά διάλεξέ τον εδώ και πάτα «Σύνδεση».",
    c_volHint: "Όσο είναι συνδεδεμένο, τα κουμπιά έντασης αλλάζουν διαφάνεια: πάνω η επόμενη, κάτω η προηγούμενη.",
    c_st_off: "Ανενεργό.", c_st_starting: "Ενεργοποίηση…", c_st_ready: "Έτοιμο. Διάλεξε υπολογιστή και πάτα «Σύνδεση».", c_st_connecting: "Σύνδεση…",
    c_st_connected: "Συνδέθηκε με {0}.", c_st_btoff: "Το Bluetooth είναι κλειστό. Άνοιξέ το και ξαναδοκίμασε.",
    c_st_denied: "Χρειάζεται η άδεια «Κοντινές συσκευές».", c_st_unsupported: "Αυτό το κινητό δεν μπορεί να γίνει πληκτρολόγιο Bluetooth.",
    w_cameraWhy: "Ο browser θα ζητήσει άδεια κάμερας. Χωρίς αυτήν κρύβει τη διεύθυνση της συσκευής στο τοπικό δίκτυο, που χρειάζεται για τη σύνδεση. Η κάμερα δεν ανοίγει και δεν καταγράφει.",
    w_codeTitle: "Κωδικός για τον Agent", w_code1: "Γράψε αυτόν τον κωδικό στον Agent, στην κάρτα «Κινητό ή browser».",
    w_code2: "Μετά πάτα «Σύνδεση» εδώ.", w_ipLead: "Ο browser κρύβει τη διεύθυνση της συσκευής. Γράψε την IP της στο Wi-Fi (π.χ. 192.168.1.23).",
    w_ipBtn: "Φτιάξε κωδικό", w_notOpen: "Δεν άνοιξε σύνδεση σε 20″. Γράφτηκε ο κωδικός στον Agent; Είστε στο ίδιο δίκτυο; Ξαναπάτα «Σύνδεση».",
    w_sasHint: "Ο παρουσιαστής βλέπει τον ίδιο αριθμό στον Agent και πατά «Αποδοχή».",
    w_badAgent: "Ο Agent δεν απέδειξε ότι έδειξε αυτό το QR. Η σύνδεση έκλεισε.",
    w_rejected: "Ο παρουσιαστής δεν δέχτηκε τη σύνδεση.", w_ended: "Η σύνδεση έκλεισε.",
    w_endedLead: "Για νέα σύνδεση, πάτα «Δείξε QR» στον Agent και σκάναρέ το ξανά.", w_lost: "Χάθηκε η επαφή με τον Agent…",
    w_back: "Επανασύνδεση…", w_backCode: "Αν δεν επανέλθει μόνο του, γράψε αυτόν τον κωδικό στον υπολογιστή του ομιλητή:",
    w_waitLink: "Η σύνδεση επανέρχεται, η εντολή δεν στάλθηκε.", path_wired: "καλώδιο", path_wifi: "Wi-Fi", path_cell: "κινητά δεδομένα", path_relay: "relay (internet)", path_bluetooth: "Bluetooth", path_other: "δίκτυο",
    relayTitle: "Relay (όταν δεν υπάρχει κοινό δίκτυο)", relayLead: "Κλειστό αν μείνει κενό. Αν οι υπολογιστές δεν βρίσκουν ο ένας τον άλλο σε κανένα δίκτυο, η σύνδεση συνεχίζει μέσω του relay σου στο internet. Το relay βλέπει μόνο κρυπτογραφημένα δεδομένα. Οι Agents το μαθαίνουν αυτόματα από εδώ.",
    relayUrl: "Διεύθυνση relay", relayKey: "Κλειδί πρόσβασης",
    w_relayLead: "Προαιρετικό. Αν το κινητό και ο υπολογιστής δεν βρίσκονται σε κανένα κοινό δίκτυο, η σύνδεση συνεχίζει μέσω του relay σου (π.χ. με 4G). Το relay βλέπει μόνο κρυπτογραφημένα δεδομένα. Ο Agent το μαθαίνει από εδώ και δεν το αποθηκεύει.",
    relayKeyNote: "Το κλειδί αποθηκεύεται χωρίς κρυπτογράφηση στο waymark-remote.json, δίπλα στην εφαρμογή. Κράτα αυτόν τον φάκελο ή το USB μόνο για σένα· αν χαθεί, άλλαξε το κλειδί στο relay.",
    pathNote: "μέσω {0}", resumeLead: "Ένα κινητό προσπαθεί να επανέλθει. Αν δείχνει κωδικό, γράψ' τον εδώ:",
    w_noScan: "Αυτός ο browser δεν διαβάζει QR. Άνοιξε το QR με την εφαρμογή κάμερας ή επικόλλησε τον σύνδεσμο.",
    w_noWebRTC: "Αυτός ο browser δεν υποστηρίζει WebRTC. Δοκίμασε Chrome, Edge, Firefox ή Safari.",
    w_dlDir: "Οι φάκελοι κατεβαίνουν μόνο στον Controller για υπολογιστή. Κατέβασε τα αρχεία ένα ένα.",
    w_privacy: "Η σελίδα φορτώνει μία φορά από το waymarked.site. Εντολές και αρχεία πάνε κατευθείαν στον Agent στο τοπικό δίκτυο, ή μέσω του relay σου αν το ορίσεις, πάντα κρυπτογραφημένα.",
    connect: "Σύνδεση", connectLead: "Γράψε τον κωδικό που δείχνει ο Controller.", connectBtn: "Σύνδεση",
    connecting: "Σύνδεση…", connectedOk: "Συνδέθηκε.", connected: "Συνδεδεμένοι", nobody: "Κανείς ακόμη.",
    disconnect: "Αποσύνδεση", hasControl: "έχει τον έλεγχο", folder: "Φάκελος αρχείων", openFolder: "Άνοιγμα φακέλου",
    changeFolder: "Αλλαγή φακέλου", folderNext: "Ο νέος φάκελος ισχύει από την επόμενη εκκίνηση.",
    presentation: "Παρουσίαση", files: "Αρχεία", log: "Καταγραφή", noFile: "Κανένα ανοιχτό αρχείο", emptyFolder: "Ο φάκελος είναι άδειος.",
    statusConnected: "Συνδεδεμένο ({0})", statusWaiting: "Αναμονή σύνδεσης",
    st_idle: "Αδρανές", st_open: "Έτοιμο", st_showing: "Σε προβολή", st_black: "Μαύρη οθόνη",
    app_powerpoint: "PowerPoint", app_impress: "LibreOffice Impress", app_viewer: "Ενσωματωμένος PDF viewer", app_system: "Εφαρμογή του συστήματος",
    errCodeFormat: "Ο κωδικός έχει 12 ή 16 χαρακτήρες.", errReach: "Δεν βρέθηκε ο Controller. Είστε στο ίδιο δίκτυο; Δοκίμασε τον μεγάλο κωδικό ή καλώδιο.",
    errWrongCode: "Λάθος κωδικός. Έλεγξε τον κωδικό στην οθόνη του Controller.", errRejected: "Η σύνδεση δεν έγινε δεκτή.",
    errVersion: "Ο Agent και ο Controller χρειάζονται την ίδια έκδοση. Ενημέρωσε και τα δύο.",
    promptTitle: "Αίτημα σύνδεσης", promptWho: "{0} ζητά σύνδεση ως {1}.", promptHint: "Ο αριθμός πρέπει να είναι ίδιος με την οθόνη του Controller.",
    promptRole: "Δικαιώματα", accept: "Αποδοχή", reject: "Άρνηση",
    yourCode: "Ο κωδικός σου", yourCodeLead: "Ο ομιλητής τον γράφει στο Agent.", otherCodes: "Άλλα δίκτυα και μεγάλος κωδικός",
    newCode: "Νέος κωδικός", sasLead: "Αριθμός επιβεβαίωσης", sasHint: "Ο ομιλητής βλέπει τον ίδιο αριθμό και πατάει Αποδοχή.",
    agents: "Agents", noAgents: "Κανένα Agent ακόμη.", noNetwork: "Χωρίς δίκτυο",
    take: "Ανάληψη ελέγχου", release: "Επιστροφή ελέγχου", tabPres: "Χειρισμός", tabFiles: "Αρχεία",
    prev: "◀ Προηγ.", next: "Επόμ. ▶", startShow: "Έναρξη προβολής", black: "Μαύρη οθόνη", unblack: "Επαναφορά εικόνας",
    goto: "Μετάβαση", slideNo: "Διαφάνεια", pairAnother: "Σύνδεση με κωδικό", more: "Περισσότερα", endShow: "Τέλος προβολής", closeFile: "Κλείσιμο αρχείου",
    keysHint: "Πλήκτρα: ← → PageUp PageDown (και USB clicker), B μαύρη οθόνη, F5 έναρξη, Esc τέλος.",
    upload: "Αποστολή αρχείων", uploadDir: "Αποστολή φακέλου", mkdir: "Νέος φάκελος", refresh: "Ανανέωση",
    opFolder: "Φάκελος αυτόματης αποστολής", dropHere: "Σύρε εδώ αρχεία ή φακέλους για αποστολή",
    up: "Πάνω", openPres: "Άνοιγμα", download: "Λήψη", rename: "Μετονομασία", delete: "Διαγραφή", inUse: "σε χρήση",
    mkdirName: "Όνομα νέου φακέλου:", renameTo: "Νέο όνομα:", deleteConfirm: "Το «{0}» θα πάει στον Κάδο του ομιλητή. Συνέχεια;",
    hashOk: "ελέγχθηκε", online: "Συνδεδεμένο", offline: "Εκτός σύνδεσης", controlBy: "έλεγχος: {0}",
    takenBySupervisor: "Τον έλεγχο πήρε η εποπτεία ({0}).",
    language: "Γλώσσα", theme: "Θέμα", dark: "Σκούρο", light: "Ανοιχτό", updateCheck: "Ειδοποίηση για νέα σταθερή έκδοση",
    checkNow: "Έλεγχος τώρα", version: "Έκδοση", privacy: "Απόρρητο", resetMode: "Αλλαγή ρόλου στην επόμενη εκκίνηση", resetDone: "Στην επόμενη εκκίνηση θα ρωτήσει ξανά.",
    save: "Αποθήκευση", cancel: "Άκυρο", ok: "OK", yes: "Ναι", no: "Όχι",
    updateAsk: "Να ελέγχει το Waymark για νέες σταθερές εκδόσεις κάθε φορά που ανοίγει; Στέλνει ένα αίτημα στο GitHub, που βλέπει τη διεύθυνση IP σου. Δεν στέλνει τίποτα άλλο για σένα και δεν εγκαθιστά τίποτα μόνο του. Αλλάζει από τις Ρυθμίσεις.", viewerHint: "Esc: τέλος προβολής",
    e_APP_NOT_FOUND: "Δεν υπάρχει εφαρμογή για αυτό το αρχείο στον υπολογιστή του ομιλητή. Δοκίμασε PDF στον ενσωματωμένο viewer.",
    e_PERMISSION_NEEDED: "Χρειάζεται άδεια στον υπολογιστή του ομιλητή.",
    e_UNSUPPORTED: "Αυτή η εφαρμογή δεν το κάνει. Άνοιξε το αρχείο με PowerPoint ή ως PDF.",
    e_HASH_MISMATCH: "Το αρχείο χάλασε στη μεταφορά. Στείλ' το ξανά.",
    e_NOT_HOLDER: "Πάτησε πρώτα «Ανάληψη ελέγχου».", e_NOT_ALLOWED: "Ο ρόλος σου δεν επιτρέπει αυτή την ενέργεια.",
    e_FILE_TYPE: "Ανοίγουν μόνο .pptx .ppt .key .odp .pdf.", e_BUSY: "Τον έλεγχο τον έχει άλλος.",
    e_IN_USE: "Το αρχείο παίζει τώρα. Κλείσ' το πρώτα.", e_NOT_FOUND: "Δεν βρέθηκε.", e_BAD_REQUEST: "Δεν έγινε:",
    e_STALE: "", e_LINK: "Η σύνδεση έπεσε, γίνεται επανασύνδεση.", e_IO: "Σφάλμα στον υπολογιστή του ομιλητή:",
  },
  en: {
    settings: "Settings", disconnectAll: "Disconnect all", updateGet: "Download", later: "Later",
    updateAvail: "New stable version {0} available.", upToDate: "You have the latest version.", noInternet: "No internet connection.",
    setupTitle: "What is this computer?", setupLead: "You choose once. Change it in Settings.",
    modeAgent: "Agent", modeAgentText: "The presenter's computer. Receives files and plays the presentation.",
    modeController: "Controller", modeControllerText: "The computer of the operator, the secretariat or the supervisor.",
    roleLead: "Role:", role_operator: "Operator", role_secretariat: "Secretariat", role_supervisor: "Supervisor",
    nameLabel: "Name others see", start: "Start",
    phone: "Phone or browser", phoneLead: "For a Controller on a phone, tablet or another computer, with nothing to install.",
    phoneShow: "Show QR", phoneCopy: "Copy link", phoneCopied: "Link copied. It works for one connection.", phoneStep2: "Scan the QR, press Connect on the page and type here the code it shows.",
    phoneValid: "Valid for {0} more min.", phoneExpired: "The QR expired. Show a new one.",
    phoneWaiting: "Waiting for the page…", errReturnCode: "The code does not match this QR. Check the letters.",
    errPhoneReach: "Nothing came from the phone. Same network? Did you press Connect on the page?",
    errPhoneQR: "The page does not hold this QR. Scan again.",
    w_scanLead: "With the phone camera, scan the QR the Agent shows in its Phone or browser card.",
    w_scan: "Scan QR", w_paste: "Or paste the QR link here", w_badQR: "This is not a Waymark QR.",
    w_you: "This device", w_continue: "Continue",
    c_title: "Bluetooth clicker", c_open: "Open the clicker", c_host: "Computer", c_back: "Back",
    c_lead: "The phone becomes a Bluetooth keyboard for the presentation computer. Works with any presentation program, with no Agent and no network.",
    c_visible: "Visible for pairing", c_noHosts: "No paired computer yet.",
    c_pairHint: "First time: tap “Visible for pairing”, then on the computer open Settings → Bluetooth → Add device. Then pick it here and tap “Connect”.",
    c_volHint: "While connected, the volume buttons change slides: up for next, down for previous.",
    c_st_off: "Off.", c_st_starting: "Starting…", c_st_ready: "Ready. Pick the computer and tap “Connect”.", c_st_connecting: "Connecting…",
    c_st_connected: "Connected to {0}.", c_st_btoff: "Bluetooth is off. Turn it on and try again.",
    c_st_denied: "The “Nearby devices” permission is needed.", c_st_unsupported: "This phone cannot act as a Bluetooth keyboard.",
    w_cameraWhy: "The browser will ask for camera permission. Without it, it hides this device's local network address, which the link needs. The camera does not turn on and records nothing.",
    w_codeTitle: "Code for the Agent", w_code1: "Type this code on the Agent, in its Phone or browser card.",
    w_code2: "Then press Connect here.", w_ipLead: "The browser hides this device's address. Type its Wi-Fi IP (e.g. 192.168.1.23).",
    w_ipBtn: "Make code", w_notOpen: "No connection after 20 s. Was the code typed on the Agent? Same network? Press Connect again.",
    w_sasHint: "The presenter sees the same number on the Agent and presses Accept.",
    w_badAgent: "The Agent did not prove it showed this QR. The connection was closed.",
    w_rejected: "The presenter did not accept the connection.", w_ended: "The connection closed.",
    w_endedLead: "To connect again, press Show QR on the Agent and scan it again.", w_lost: "Lost contact with the Agent…",
    w_back: "Reconnecting…", w_backCode: "If it does not come back by itself, type this code on the presenter's laptop:",
    w_waitLink: "The connection is coming back; the command was not sent.", path_wired: "cable", path_wifi: "Wi-Fi", path_cell: "mobile data", path_relay: "relay (internet)", path_bluetooth: "Bluetooth", path_other: "network",
    relayTitle: "Relay (when there is no shared network)", relayLead: "Off when empty. When the computers cannot reach each other on any network, the link goes on through your relay on the internet. The relay sees only encrypted data. Agents learn it from here automatically.",
    relayUrl: "Relay address", relayKey: "Access key",
    w_relayLead: "Optional. When the phone and the computer share no network, the link goes on through your relay (over 4G, say). The relay sees only encrypted data. The Agent learns it from here and does not save it.",
    relayKeyNote: "The key is saved unencrypted in waymark-remote.json, next to the app. Keep that folder or USB stick to yourself; if it is lost, change the key on the relay.",
    pathNote: "over {0}", resumeLead: "A phone is trying to come back. If it shows a code, type it here:",
    w_noScan: "This browser cannot read QR codes. Open the QR with the camera app or paste the link.",
    w_noWebRTC: "This browser has no WebRTC. Try Chrome, Edge, Firefox or Safari.",
    w_dlDir: "Folders download only in the desktop Controller. Download the files one by one.",
    w_privacy: "The page loads once from waymarked.site. Commands and files go straight to the Agent on the local network, or through your relay if you set one, always encrypted.",
    connect: "Connect", connectLead: "Type the code the Controller shows.", connectBtn: "Connect",
    connecting: "Connecting…", connectedOk: "Connected.", connected: "Connected", nobody: "Nobody yet.",
    disconnect: "Disconnect", hasControl: "has control", folder: "Files folder", openFolder: "Open folder",
    changeFolder: "Change folder", folderNext: "The new folder applies from the next start.",
    presentation: "Presentation", files: "Files", log: "Log", noFile: "No file open", emptyFolder: "The folder is empty.",
    statusConnected: "Connected ({0})", statusWaiting: "Waiting for a connection",
    st_idle: "Idle", st_open: "Ready", st_showing: "Showing", st_black: "Black screen",
    app_powerpoint: "PowerPoint", app_impress: "LibreOffice Impress", app_viewer: "Built-in PDF viewer", app_system: "System application",
    errCodeFormat: "The code has 12 or 16 characters.", errReach: "Controller not found. Same network? Try the long code or a cable.",
    errWrongCode: "Wrong code. Check the code on the Controller screen.", errRejected: "The connection was not accepted.",
    errVersion: "Agent and Controller need the same version. Update both.",
    promptTitle: "Connection request", promptWho: "{0} asks to connect as {1}.", promptHint: "The number must match the Controller screen.",
    promptRole: "Permissions", accept: "Accept", reject: "Reject",
    yourCode: "Your code", yourCodeLead: "The presenter types it on the Agent.", otherCodes: "Other networks and long code",
    newCode: "New code", sasLead: "Check number", sasHint: "The presenter sees the same number and presses Accept.",
    agents: "Agents", noAgents: "No Agent yet.", noNetwork: "No network",
    take: "Take control", release: "Release control", tabPres: "Control", tabFiles: "Files",
    prev: "◀ Prev", next: "Next ▶", startShow: "Start show", black: "Black screen", unblack: "Restore picture",
    goto: "Go to", slideNo: "Slide", pairAnother: "Connect with a code", more: "More", endShow: "End show", closeFile: "Close file",
    keysHint: "Keys: ← → PageUp PageDown (and a USB clicker), B black screen, F5 start, Esc end.",
    upload: "Send files", uploadDir: "Send folder", mkdir: "New folder", refresh: "Refresh",
    opFolder: "Auto-send folder", dropHere: "Drop files or folders here to send them",
    up: "Up", openPres: "Open", download: "Download", rename: "Rename", delete: "Delete", inUse: "in use",
    mkdirName: "New folder name:", renameTo: "New name:", deleteConfirm: "“{0}” goes to the presenter's Recycle Bin. Continue?",
    hashOk: "verified", online: "Online", offline: "Offline", controlBy: "control: {0}",
    takenBySupervisor: "The supervisor ({0}) took control.",
    language: "Language", theme: "Theme", dark: "Dark", light: "Light", updateCheck: "Tell me about a new stable version",
    checkNow: "Check now", version: "Version", privacy: "Privacy", resetMode: "Change role at next start", resetDone: "It will ask again at the next start.",
    save: "Save", cancel: "Cancel", ok: "OK", yes: "Yes", no: "No",
    updateAsk: "Should Waymark look for new stable versions each time it starts? It sends one request to GitHub, which sees your IP address. Nothing else about you is sent and nothing is installed on its own. You can change this in Settings.", viewerHint: "Esc: end show",
    e_APP_NOT_FOUND: "No application for this file on the presenter's computer. Try a PDF in the built-in viewer.",
    e_PERMISSION_NEEDED: "A permission is needed on the presenter's computer.",
    e_UNSUPPORTED: "This application cannot do that. Open the file with PowerPoint or as a PDF.",
    e_HASH_MISMATCH: "The file was damaged in transfer. Send it again.",
    e_NOT_HOLDER: "Press “Take control” first.", e_NOT_ALLOWED: "Your role cannot do this.",
    e_FILE_TYPE: "Only .pptx .ppt .key .odp .pdf open.", e_BUSY: "Someone else has control.",
    e_IN_USE: "This file is playing. Close it first.", e_NOT_FOUND: "Not found.", e_BAD_REQUEST: "Not done:",
    e_STALE: "", e_LINK: "The connection dropped, reconnecting.", e_IO: "Error on the presenter's computer:",
  },
};

let cur = "el";
export const lang = () => cur;
export function setLang(l) {
  cur = S[l] ? l : "el";
  document.documentElement.lang = cur;
}

export function T(key, ...args) {
  let s = S[cur][key] ?? S.el[key] ?? key;
  args.forEach((a, i) => (s = s.replace("{" + i + "}", a)));
  return s;
}

// errText turns an error code into a sentence and what to do.
export function errText(code, detail) {
  const k = "e_" + code;
  if (code === "STALE") return "";
  const base = S[cur][k] ?? S.el[k];
  if (!base) return detail || code;
  if (base.endsWith(":")) return base + " " + (detail || "");
  return base;
}

export function applyI18n() {
  document.querySelectorAll("[data-i18n]").forEach((el) => (el.textContent = T(el.dataset.i18n)));
  document.querySelectorAll("[data-i18n-title]").forEach((el) => {
    el.title = T(el.dataset.i18nTitle);
    el.setAttribute("aria-label", T(el.dataset.i18nTitle));
  });
  document.querySelectorAll("[data-i18n-placeholder]").forEach((el) => {
    el.placeholder = T(el.dataset.i18nPlaceholder);
    el.setAttribute("aria-label", T(el.dataset.i18nPlaceholder));
  });
}
