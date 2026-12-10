// Package clip is the system's clipboard, for Say's programs: what the
// core's menu copies (given to it as menus.SetClipboard's), what the window
// pastes.
package clip

import (
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"golang.org/x/term"
)

const osc52MaxClipboardBytes = 4096

// Copy puts text on the system's clipboard (its command or API), and a
// terminal's too (OSC 52: the one Say runs in, over SSH as well).
func Copy(text string) {
	if text == "" {
		return
	}
	_ = copyViaPlatformClipboard(text)
	copyViaOSC52(text)
}

func copyViaOSC52(text string) bool {
	if text == "" || !term.IsTerminal(int(os.Stdout.Fd())) {
		return false
	}

	payload := []byte(text)
	if len(payload) > osc52MaxClipboardBytes {
		payload = payload[:osc52MaxClipboardBytes]
	}
	encoded := base64.StdEncoding.EncodeToString(payload)

	fmt.Printf("\x1b]52;c;%s\x07", encoded)
	return true
}

func copyViaPlatformClipboard(text string) error {
	switch runtime.GOOS {
	case "darwin":
		return runClipboardCommand(text, "pbcopy")
	case "windows":
		return setClipboard(text)
	case "plan9":
		return os.WriteFile("/dev/snarf", []byte(text), 0)
	default:
		commands := [][]string{
			{"wl-copy"},
			{"xclip", "-selection", "clipboard"},
			{"xsel", "--clipboard", "--input"},
			{"termux-clipboard-set"},
		}
		for _, cmd := range commands {
			if err := runClipboardCommand(text, cmd[0], cmd[1:]...); err == nil {
				return nil
			}
		}
		return fmt.Errorf("no clipboard helper found")
	}
}

func runClipboardCommand(text, name string, args ...string) error {
	if _, err := exec.LookPath(name); err != nil {
		return err
	}
	return runClipboardCommandWithArgs(text, name, args...)
}

func runClipboardCommandWithArgs(text, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin = strings.NewReader(text)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	return cmd.Run()
}
