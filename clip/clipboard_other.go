//go:build !windows && !(darwin && !ios)

package clip

import "errors"

func setClipboard(string) error { return errors.New("no clipboard API") }

// Read returns the clipboard's text ("" when there is none).
func Read() string { return "" }
