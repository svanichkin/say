//go:build !windows

package app

// Alert: printed already (stderr); no message box here.
func Alert(string) {}
