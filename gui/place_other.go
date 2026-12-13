//go:build !darwin && !windows && !(linux && !android && cgo)

package gui

// Place and SetPlace: no other look's window here.
func Place() (x, y, w, h int, ok bool) { return 0, 0, 0, 0, false }
func SetPlace(x, y, w, h int)          {}
