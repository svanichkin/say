package device

import (
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
)

// fileClipboard is the app's own clipboard of files (SetFileClipboard): a
// phone's.
var fileClipboard atomic.Pointer[func(string)]

// SetFileClipboard gives a file to copy to the app (nil: the system's own).
func SetFileClipboard(f func(path string)) {
	if f == nil {
		fileClipboard.Store(nil)
		return
	}
	fileClipboard.Store(&f)
}

// CopyFileToClipboard puts the file at path on the clipboard as a file:
// pasted in Finder, Explorer, Mail or Messages it is that file. Where no
// clipboard takes files (Plan 9, a terminal on another machine), its text.
func CopyFileToClipboard(path string) {
	if f := fileClipboard.Load(); f != nil {
		(*f)(path)
		return
	}
	if copyFile(path) == nil {
		return
	}
	if data, err := os.ReadFile(path); err == nil {
		CopyToClipboard(string(data))
	}
}

// fileURI is path as a file:// URI (text/uri-list's).
func fileURI(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(abs)}).String()
}
