//go:build !ios && !android

package api

import "github.com/svanichkin/say/core/home"

// UseMenu gives the API the menu Say's own program made (a computer: its
// node, its calls and its window beside): the computer's GUI (desk) reaches
// it through here, as a phone's app reaches the one StartMenu makes.
func UseMenu(a *home.App) {
	menuMu.Lock()
	defer menuMu.Unlock()
	menuApp = a
}
