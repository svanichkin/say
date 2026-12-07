//go:build !darwin && !windows && !plan9 && !ios

package device

import "errors"

// copyFile puts the file on the clipboard as a URI list (file managers and
// mail clients paste the file): Wayland's or X's.
func copyFile(path string) error {
	uri := fileURI(path) + "\r\n"
	for _, cmd := range [][]string{
		{"wl-copy", "--type", "text/uri-list"},
		{"xclip", "-selection", "clipboard", "-t", "text/uri-list"},
	} {
		if err := runClipboardCommand(uri, cmd[0], cmd[1:]...); err == nil {
			return nil
		}
	}
	return errors.New("no clipboard helper for files")
}
