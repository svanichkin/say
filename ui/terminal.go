package ui

import (
	"context"
	"sync"
)

// RunTerminal owns terminal I/O for the lifetime of serve. In particular,
// wait for the final alternate-screen escape sequences before main exits.
func RunTerminal(quit func(), serve func() error) error {
	ctx, cancel := context.WithCancel(context.Background())
	restore := startMouseTracker(ctx)
	defer restore()
	defer cancel()
	StartHome(quit)
	defer DetachGrid()
	if err := startRenderer(ctx); err != nil {
		return err
	}
	return serve()
}

// Terminal input and the window's cell-based controls dispatch to the same
// actions. CSI status replies belong to the output driver.
type terminalInput struct {
	key       func(rune)
	paste     func(string)
	click     func(int, int)
	interrupt func()
	ack       func()
}

func terminalRestore(restore func()) func() {
	return sync.OnceFunc(func() {
		disableMouseReporting()
		stopPaste()
		if restore != nil {
			restore()
		}
	})
}
