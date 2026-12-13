//go:build (!darwin && !windows && !(linux && !android && cgo)) || ios

package gui

// TakeAway and Beside: no window but Say's own here.
func TakeAway()   {}
func Beside(bool) {}
