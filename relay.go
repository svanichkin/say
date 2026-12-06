package main

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/svanichkin/say/network/relay"
)

// A phone asleep (the relay wakes it: presence.go) is woken by the relay
// as it is called, and dialled until wakeFor has passed, a try at most
// every wakeGap: a phone takes some seconds to wake, start Say and find
// its routes.
const (
	wakeFor     = 45 * time.Second
	wakeGap     = 3 * time.Second
	wakeTimeout = 25 * time.Second // the relay's answer, a token signed with it included
)

// wakePhone asks the relay to wake host for our call (self: our address).
func wakePhone(ctx context.Context, dial relay.DialFunc, self, host string) {
	ctx, cancel := context.WithTimeout(ctx, wakeTimeout)
	defer cancel()
	start := time.Now()
	if err := relay.Wake(ctx, dial, self, host); err != nil {
		if !errors.Is(err, relay.ErrUnavailable) && ctx.Err() == nil {
			log.Printf("[relay] wake of %s: %v", host, err)
		}
		return
	}
	log.Printf("[relay] %s woken in %v", host, time.Since(start).Round(time.Millisecond))
}
