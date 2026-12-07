//go:build plan9 || ios

package device

import "errors"

// copyFile: no clipboard of files here (Plan 9's snarf is text; a phone's
// is the app's, SetFileClipboard).
func copyFile(string) error { return errors.New("no clipboard of files") }
