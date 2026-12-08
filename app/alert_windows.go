//go:build windows

package app

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// Alert shows text in a message box: a program with no console to print it
// in (the window, or the terminal utility started from Explorer).
func Alert(text string) {
	proc := windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW")
	if proc.Find() != nil {
		return
	}
	t, err1 := windows.UTF16PtrFromString("Say")
	m, err2 := windows.UTF16PtrFromString(text)
	if err1 != nil || err2 != nil {
		return
	}
	const iconError = 0x10
	proc.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), iconError)
}
