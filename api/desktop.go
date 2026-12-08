//go:build !ios && !android

package api

import (
	"context"
	"time"

	"github.com/svanichkin/say/core/home"
)

// MenuApp is the menu StartMenu made (nil before), for Say's own program
// on a computer: its window and tray draw it, the command line's call looks
// a name up in it.
func MenuApp() *home.App {
	menuMu.Lock()
	defer menuMu.Unlock()
	return menuApp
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
