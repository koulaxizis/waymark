package files

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// CloudSynced names the cloud service that copies dir off this computer
// ("OneDrive", "iCloud Drive", "Dropbox", "Google Drive"), or "" when none
// is known to. A Windows sign-in with a Microsoft account often moves the
// Desktop and Documents into OneDrive, and macOS can keep them in iCloud
// Drive: an Agent folder there would send the speakers' files to the
// cloud, which Waymark promises not to do. Found by reading the path and
// the services' own folders; nothing is asked of the network.
func CloudSynced(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	}
	under := func(root string) bool {
		if root == "" {
			return false
		}
		if real, err := filepath.EvalSymlinks(root); err == nil {
			root = real
		}
		r, err := filepath.Rel(root, abs)
		if err != nil {
			return false
		}
		if runtime.GOOS == "windows" {
			r, err = filepath.Rel(strings.ToLower(root), strings.ToLower(abs))
			if err != nil {
				return false
			}
		}
		return r == "." || (r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)) && !filepath.IsAbs(r))
	}
	// OneDrive on Windows says where it syncs.
	for _, v := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial"} {
		if under(os.Getenv(v)) {
			return "OneDrive"
		}
	}
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "darwin" && home != "" {
		if under(filepath.Join(home, "Library", "Mobile Documents")) {
			return "iCloud Drive"
		}
		// "Desktop & Documents Folders" in iCloud keeps these two there.
		icloud := filepath.Join(home, "Library", "Mobile Documents", "com~apple~CloudDocs")
		for _, d := range []string{"Desktop", "Documents"} {
			if st, err := os.Stat(filepath.Join(icloud, d)); err == nil && st.IsDir() && under(filepath.Join(home, d)) {
				return "iCloud Drive"
			}
		}
		if under(filepath.Join(home, "Library", "CloudStorage")) {
			return cloudByName(abs)
		}
	}
	return cloudByName(abs)
}

// cloudByName knows the services by the folder names they create.
func cloudByName(p string) string {
	for _, part := range strings.Split(filepath.ToSlash(p), "/") {
		l := strings.ToLower(part)
		switch {
		case l == "onedrive" || strings.HasPrefix(l, "onedrive -") || strings.HasPrefix(l, "onedrive-"):
			return "OneDrive"
		case l == "dropbox" || strings.HasPrefix(l, "dropbox ("):
			return "Dropbox"
		case l == "google drive" || l == "my drive" || strings.HasPrefix(l, "googledrive-"):
			return "Google Drive"
		case l == "icloud drive" || l == "icloud~":
			return "iCloud Drive"
		}
	}
	return ""
}
