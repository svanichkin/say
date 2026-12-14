//go:build windows || (((linux && !android) || freebsd || netbsd) && cgo)

package gui

import "github.com/hajimehoshi/ebiten/v2"

// On Windows and Linux the window hides itself (Say's icon in the notification area
// brings it back) and is shown again restored.
func hideApp() { ebiten.SetWindowVisible(false) }

func showApp() {
	if ebiten.IsWindowMinimized() {
		ebiten.RestoreWindow()
	}
	ebiten.SetWindowVisible(true)
}

// appHidden reports whether the window is off the screen (minimizing is
// seen by Update itself).
func appHidden() bool { return !ebiten.IsWindowVisible() }

// TakeAway takes Say's window off the screen: the system look shows its
// own. ShowWindow brings it back.
func TakeAway() { ebiten.SetWindowVisible(false) }

// Beside: the system look's window beside Say's changes nothing here (Say's
// window hides itself either way).
func Beside(bool) {}

func desktopTitleHeight() int { return 0 }
