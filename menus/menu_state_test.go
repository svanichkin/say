package menus

import "testing"

// Background callbacks read the current menu even while tests replace it.
func useTestMenu(t *testing.T, a *homeApp) {
	menuMu.Lock()
	was := menuApp
	menuApp = a
	menuMu.Unlock()
	t.Cleanup(func() {
		menuMu.Lock()
		menuApp = was
		menuMu.Unlock()
	})
}
