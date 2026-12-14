//go:build !darwin || ios

package gui

func catchQuit() {}

func quitAsked() bool { return false }

// NativeLoop runs Say. The native toolkit owns a separate thread.
func NativeLoop(run func() error) error { return run() }
