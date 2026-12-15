//go:build ios || android

package window

// The app's view that Say's window is drawn on (view_ios.go,
// view_android.go): its size, the fingers on it.

// Layout is the view's size, w x h pixels, scale pixels to a point.
func Layout(w, h int, scale float64) {
	mu.Lock()
	p := madeLocked()
	mu.Unlock()
	p.Layout(w, h, scale)
}

// Touch is a finger on the view: "down", "move" or "up" at pixel x, y.
func Touch(kind string, x, y int) {
	mu.Lock()
	w := window
	mu.Unlock()
	if w != nil {
		w.Touch(kind, x, y)
	}
}

// Hold is a finger kept down, as the display's frames go (a swipe held
// repeats).
func Hold() {
	mu.Lock()
	w := window
	mu.Unlock()
	if w != nil {
		w.Hold()
	}
}
