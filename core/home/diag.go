package home

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/svanichkin/say/core/menu"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/network/relay"
)

// Diagnostics: the settings' lines of how Say is connected, asked again
// each time they are opened: the network (this node up), the relay (it
// answers), and on a phone its registration to be woken for calls (as the
// app last told it). A line's dot: green yes, red no, grey being asked.

// The checks' waits: the network's; the relay's as a wake's (its work, a
// phone's seconds, included).
const (
	diagTimeout      = 10 * time.Second
	diagRelayTimeout = 25 * time.Second
)

type diagState struct {
	mu         sync.Mutex
	net, relay int // 0 being asked, 1 yes, -1 no
	push       int // 0 not registered here (a computer), 1 yes, -1 no
	netCheck   func(ctx context.Context) error
}

// SetNetCheck is how the network is checked (the node up within ctx).
func (a *App) SetNetCheck(f func(ctx context.Context) error) {
	a.diag.mu.Lock()
	a.diag.netCheck = f
	a.diag.mu.Unlock()
}

// NotePush records the phone's registration with the relay (nil: done).
func (a *App) NotePush(err error) {
	a.diag.mu.Lock()
	a.diag.push = 1
	if err != nil {
		a.diag.push = -1
	}
	a.diag.mu.Unlock()
	menu.Refresh()
}

func (a *App) diagItem() menu.Item {
	return menu.Item{Key: "diag", Text: lang.T(lang.HomeDiag), Open: a.diagMenu, Enter: a.checkDiag}
}

// checkDiag asks again, aside: the network, then the relay.
func (a *App) checkDiag() {
	a.diag.mu.Lock()
	a.diag.net, a.diag.relay = 0, 0
	check := a.diag.netCheck
	a.diag.mu.Unlock()
	a.mu.Lock()
	dial := a.relayDial
	a.mu.Unlock()
	self := a.store.Snapshot().Self
	go func() {
		set := func(v *int, err error) {
			a.diag.mu.Lock()
			*v = 1
			if err != nil {
				*v = -1
			}
			a.diag.mu.Unlock()
			menu.Refresh()
		}
		ctx, cancel := context.WithTimeout(context.Background(), diagTimeout)
		var err error = context.DeadlineExceeded
		if check != nil {
			err = check(ctx)
		}
		cancel()
		if err != nil {
			log.Printf("[diag] the network: %v", err)
		}
		set(&a.diag.net, err)
		ctx, cancel = context.WithTimeout(context.Background(), diagRelayTimeout)
		defer cancel()
		start := time.Now()
		err = relay.ErrUnavailable
		if dial != nil && self != "" {
			_, err = relay.Which(ctx, dial, self, []string{self})
		}
		if err != nil {
			log.Printf("[diag] the relay (%v): %v", time.Since(start).Round(time.Millisecond), err)
		}
		set(&a.diag.relay, err)
	}()
}

// diagMenu: the lines as they are.
func (a *App) diagMenu() []menu.Item {
	a.diag.mu.Lock()
	net, rel, push := a.diag.net, a.diag.relay, a.diag.push
	a.diag.mu.Unlock()
	line := func(key string, text lang.Key, v int) menu.Item { // a dot: green yes, red no, grey being asked
		return menu.Item{Key: key, Text: lang.T(text), Online: v > 0, Offline: v < 0, Here: v == 0}
	}
	items := []menu.Item{line("net", lang.HomeDiagNet, net), line("relay", lang.HomeDiagRelay, rel)}
	if push != 0 {
		items = append(items, line("push", lang.HomeDiagPush, push))
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}
