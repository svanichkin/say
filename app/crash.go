package app

import (
	"os"
	"path/filepath"
	"runtime/debug"
)

// KeepCrashes sends what the Go runtime prints when Say crashes to a file
// too (say-crash.log in the configuration directory): started from
// Explorer with the window there is no console to show it. It returns the
// file's path.
func KeepCrashes() string {
	path := crashLog()
	if path == "" {
		return ""
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return ""
	}
	if debug.SetCrashOutput(f, debug.CrashOptions{}) != nil {
		f.Close()
		return ""
	}
	f.Close() // SetCrashOutput keeps its own handle
	return path
}

// crashLog is the crash log's path, its folder made ("": none).
func crashLog() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	path := filepath.Join(dir, "say", "say-crash.log")
	if os.MkdirAll(filepath.Dir(path), 0o755) != nil {
		return ""
	}
	return path
}
