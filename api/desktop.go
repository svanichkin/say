//go:build !ios && !android

package api

import (
	"context"
	"time"
)

// WaitOnline waits until the node has found the network, at most d, or
// until ctx is done (the program quitting); this device, online, known
// to the menu by its address.
func WaitOnline(ctx context.Context, d time.Duration) error {
	t, err := transport()
	if err != nil {
		return err
	}
	if err := t.WaitReady(ctx, d); err != nil {
		return err
	}
	if a, err := app(); err == nil {
		a.SetSelf(t.LocalAddr()) // this device among the contacts' (its own card's)
	}
	return nil
}
