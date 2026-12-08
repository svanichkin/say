//go:build !windows

package clip

import (
	"errors"
	"os/exec"
	"runtime"
	"strings"
)

func setClipboard(string) error { return errors.New("no clipboard API") }

// Read returns the clipboard's text ("" when there is none).
func Read() string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	out, err := exec.Command("pbpaste").Output()
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(out), "\r\n")
}
