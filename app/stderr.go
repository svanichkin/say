package app

import (
	"os"
	"runtime/debug"

	"golang.org/x/term"
)

// keepStderr sends what is printed to the standard error (the system's
// camera and sound libraries, a crash) to the crash log while Say's screen
// is on the terminal: the screen is sent only what changes in it, and would
// not wipe it off. Redirected by whoever started Say, it is left so. The
// function returned puts it back.
func keepStderr() func() {
	path := crashLog()
	if path == "" || !term.IsTerminal(int(os.Stderr.Fd())) {
		return func() {}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return func() {}
	}
	defer f.Close()
	back, err := redirectStderr(f)
	if err != nil {
		return func() {}
	}
	debug.SetCrashOutput(nil, debug.CrashOptions{}) // a crash is in it once
	return func() {
		back()
		KeepCrashes()
	}
}
