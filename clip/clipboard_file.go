package clip

import (
	"net/url"
	"os"
	"path/filepath"
)

// CopyFile puts the file at path on the clipboard as a file: pasted in
// Finder, Explorer, Mail or Messages it is that file. Where no clipboard
// takes files (Plan 9, a terminal on another machine), its text.
func CopyFile(path string) {
	if copyFile(path) == nil {
		return
	}
	if data, err := os.ReadFile(path); err == nil {
		Copy(string(data))
	}
}

// System is the system's clipboard as the core takes one
// (menus.SetClipboard).
type System struct{}

func (System) Copy(text string)     { Copy(text) }
func (System) CopyFile(path string) { CopyFile(path) }

// fileURI is path as a file:// URI (text/uri-list's).
func fileURI(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(abs)}).String()
}
