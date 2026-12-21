//go:build darwin && !ios

package menus

import (
	"log"
	"os/exec"
)

// systemSettings opens the system's settings at Say's access to the
// contacts (a screen without the system's own way to: Say's window).
func systemSettings() {
	if err := exec.Command("open", "x-apple.systempreferences:com.apple.preference.security?Privacy_Contacts").Start(); err != nil {
		log.Printf("[contacts] the system's settings: %v", err)
	}
}
