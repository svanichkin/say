//go:build ((linux && !android) || freebsd || netbsd) && cgo

package gtk

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
)

// say: links on Linux: Say's launcher in the user's applications names the
// scheme (MimeType x-scheme-handler/say), its command this Say with the
// link; a Say started so while another runs gives the link to it (Reopen:
// the bus's Open) and ends.

var (
	openMu sync.Mutex
	opened func(string)
)

// OnOpen gives f the say: links another Say started with hands over.
func OnOpen(f func(link string)) {
	openMu.Lock()
	opened = f
	openMu.Unlock()
}

// linkOpened is a link the bus's Open brought, handed to OnOpen's.
func linkOpened(link string) {
	openMu.Lock()
	f := opened
	openMu.Unlock()
	if f != nil {
		go f(link)
	}
}

// ClaimLinks makes say: links this Say's: its launcher (the one packaging/
// linux has, its command this program, written at each start: it may have
// moved) in the user's applications, the scheme's handler.
func ClaimLinks() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		data = filepath.Join(home, ".local", "share")
	}
	dir := filepath.Join(data, "applications")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	icon := "say"
	if p := filepath.Join(filepath.Dir(exe), "say.png"); fileExists(p) { // the archive's, beside Say
		icon = p
	}
	name := baseID + ".desktop"
	launcher := fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=Say
GenericName=Video call
GenericName[ru]=Видеозвонок
Comment=Peer-to-peer video calls over Yggdrasil
Comment[ru]=Видеозвонки напрямую через Yggdrasil
Exec=%q %%u
Icon=%s
Terminal=false
StartupNotify=true
StartupWMClass=%s
Categories=Network;Chat;VideoConference;AudioVideo;
Keywords=call;video;voice;chat;yggdrasil;p2p;
MimeType=x-scheme-handler/say;
`, exe, icon, baseID)
	path := filepath.Join(dir, name)
	if old, err := os.ReadFile(path); err == nil && string(old) == launcher {
		return nil
	}
	if err := os.WriteFile(path, []byte(launcher), 0o644); err != nil {
		return err
	}
	// The desktop's index of handlers, and the scheme's default: where the
	// tools are (they are on most desktops).
	if p, err := exec.LookPath("update-desktop-database"); err == nil {
		_ = exec.Command(p, dir).Run()
	}
	if p, err := exec.LookPath("xdg-mime"); err == nil {
		_ = exec.Command(p, "default", name, "x-scheme-handler/say").Run()
	}
	return nil
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
