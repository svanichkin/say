//go:build !ios && !android

package api

import (
	"context"
	"time"

	"github.com/svanichkin/say/core/home"
)

// UseMenu gives the API the menu Say's own program made (a computer: its
// node, its calls and its window beside): the computer's GUI (desk) reaches
// it through here, as a phone's app reaches the one StartMenu makes. Its
// calls are made as a phone's (ListenOn's calls; Redial by the command line).
// It goes online with the node (Start), given before it or after.
func UseMenu(a *home.App) {
	menuMu.Lock()
	menuApp = a
	menuMu.Unlock()
	useDial(a)
	menuOnline()
}

// WaitOnline waits until the node has found the network, at most d, or
// until ctx is done (the program quitting).
func WaitOnline(ctx context.Context, d time.Duration) error {
	t, err := transport()
	if err != nil {
		return err
	}
	return t.WaitReady(ctx, d)
}
