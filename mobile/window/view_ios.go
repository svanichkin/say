//go:build ios

package window

// The app's view that Say's window is drawn on (ClassicWindow.swift): its
// layer, its size, the fingers on it.

// View is the view's layer (a CALayer's address, kept by the view).
func View(layer int64) {
	mu.Lock()
	w := madeLocked()
	mu.Unlock()
	w.View(uintptr(layer))
}
