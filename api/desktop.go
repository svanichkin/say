//go:build !ios && !android

package api

import "github.com/svanichkin/say/core/home"

// UseMenu gives the API the menu Say's own program made (a computer: its
// node, its calls and its window beside): the computer's GUI (desk) reaches
// it through here, as a phone's app reaches the one StartMenu makes. Its
// calls are made as a phone's (ListenOn's calls; Redial by the command line).
func UseMenu(a *home.App) {
	menuMu.Lock()
	menuApp = a
	menuMu.Unlock()
	useDial(a)
}
