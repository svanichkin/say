//go:build windows

package win

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// A message-only window per running profile lets a second launch act like
// a click on that profile's tray icon, including when the window is hidden.
func profileTitle(path string) string {
	return fmt.Sprintf("Say-%x", sha256.Sum256([]byte(strings.ToLower(filepath.Clean(path)))))
}

// PublishProfile is called after the configuration is locked and the tray
// click handler is installed.
func PublishProfile(path string) {
	if path != "" {
		do(func() { setText(runner, profileTitle(path)) })
	}
}

func Reopen(path string) bool {
	if path == "" {
		return false
	}
	const messageOnly = ^uintptr(2) // HWND_MESSAGE
	w := call(user32.NewProc("FindWindowExW"), messageOnly, 0, uintptr(unsafe.Pointer(utf16("SayRunner"))), uintptr(unsafe.Pointer(utf16(profileTitle(path)))))
	if w == 0 {
		return false
	}
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(windows.HWND(w), &pid); err == nil && pid != 0 {
		call(user32.NewProc("AllowSetForegroundWindow"), uintptr(pid))
	}
	return call(pPostMessage, w, wmTray, 1, wmLButtonUp) != 0
}
