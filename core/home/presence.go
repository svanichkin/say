package home

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/svanichkin/say/contacts"
	"github.com/svanichkin/say/core/menu"
	"github.com/svanichkin/say/network/relay"
	"github.com/svanichkin/say/network/tcp"
)

// Who is online: every device in the contacts (but this one) is asked
// whether Say runs there (tcp.Probe: PING, no call) now and then,
// while no call is on; the people with one that answers have a green dot
// in the list, and so have their devices to call. A mesh peer cannot tell
// us it came up, so asking is the only way to know. Phones asleep do not
// answer: the relay, asked once about each device, tells which it wakes,
// and those are green for good (a call wakes them first).

const (
	presenceEvery   = 30 * time.Second // between two rounds
	PresenceTimeout = 5 * time.Second  // a device that has not answered by then is not there
	presenceAtOnce  = 8                // devices asked at the same time
	// For presenceStartup after Say starts, the rounds come every
	// presenceStartEvery: the mesh is still finding its routes, and a device
	// not reached at once turns green seconds later, not 30.
	presenceStartup    = time.Minute
	presenceStartEvery = 5 * time.Second
	// The relay is asked once about each device (whether it is a phone it
	// wakes); after no answer, again phonesRetry later (it lets an address
	// ask once in 10 s, and the ask costs work; at Say's start the mesh may
	// have no route to it yet, and a call then must know).
	phonesRetry   = 15 * time.Second
	phonesTimeout = 20 * time.Second
	// wakeAsk bounds asking the relay as a call to an unknown device begins.
	wakeAsk = 8 * time.Second
)

// watchPresence asks round after round until ctx ends (probe: whether Say
// answers at host:port).
func (a *App) WatchPresence(ctx context.Context, probe func(host string, port int) bool) {
	t := time.NewTimer(0) // at once: as soon as the node is up
	defer t.Stop()
	started := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-a.presenceKick: // the contacts came or changed
			if !t.Stop() {
				select {
				case <-t.C:
				default:
				}
			}
		}
		if !tcp.InCall() {
			a.AskPresence(probe)
		}
		if time.Since(started) < presenceStartup {
			t.Reset(presenceStartEvery) // the mesh finds its routes: ask again soon
		} else {
			t.Reset(presenceEvery)
		}
	}
}

// askPresenceSoon makes watchPresence ask now: at start the first round
// came before the contacts were read, and the dots waited 30 s.
func (a *App) askPresenceSoon() {
	select {
	case a.presenceKick <- struct{}{}:
	default:
	}
}

// askPresence asks every device once and keeps who answered; the menu is
// drawn again when that changed.
func (a *App) AskPresence(probe func(host string, port int) bool) {
	sn := a.store.Snapshot()
	seen := map[string]bool{}
	var devs []contacts.Device
	for _, p := range sn.All {
		for _, d := range p.Devices {
			if d.Host == "" || d.Host == sn.Self || seen[d.Host] {
				continue
			}
			seen[d.Host] = true
			if d.Port == 0 {
				d.Port = contacts.DefaultPort
			}
			devs = append(devs, d)
		}
	}
	online := map[string]bool{}
	phones := a.askPhones(sn.Self, devs)
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, presenceAtOnce)
	for _, d := range devs {
		wg.Add(1)
		go func(d contacts.Device) {
			defer wg.Done()
			slots <- struct{}{}
			ok := probe(d.Host, d.Port)
			<-slots
			if ok {
				mu.Lock()
				online[d.Host] = true
				mu.Unlock()
			}
		}(d)
	}
	wg.Wait()
	ph := <-phones
	changed := a.notePhones(ph)
	a.mu.Lock()
	changed = changed || len(online) != len(a.online)
	for h := range online {
		changed = changed || !a.online[h]
	}
	a.online = online
	a.asked = seen
	a.mu.Unlock()
	if changed {
		menu.Get().Refresh()
		a.changed()
	}
}

// askPhones asks the relay, alongside the round, about the devices it was
// not asked about yet: which are phones it wakes. On the channel: each
// asked host, true for a phone; nil: nothing asked now (or no answer).
func (a *App) askPhones(self string, devs []contacts.Device) <-chan map[string]bool {
	out := make(chan map[string]bool, 1)
	a.mu.Lock()
	dial := a.relayDial
	var hosts []string
	for _, d := range devs {
		if !a.phonesKnown[d.Host] {
			hosts = append(hosts, d.Host)
		}
	}
	due := dial != nil && self != "" && len(hosts) > 0 && time.Since(a.phonesAt) >= phonesRetry
	if due {
		a.phonesAt = time.Now()
	}
	a.mu.Unlock()
	if !due {
		out <- nil
		return out
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), phonesTimeout)
		defer cancel()
		got, err := relay.Which(ctx, dial, self, hosts)
		if err != nil {
			if !errors.Is(err, relay.ErrUnavailable) {
				log.Printf("[relay] which: %v", err)
			}
			out <- nil
			return
		}
		m := map[string]bool{}
		for _, h := range hosts {
			m[h] = false
		}
		for _, h := range got {
			m[h] = true
		}
		a.mu.Lock()
		a.phonesAt = time.Time{} // answered: a device added later is asked at once
		a.mu.Unlock()
		out <- m
	}()
	return out
}

// setRelayDial is how the relay is reached, once the node is up.
func (a *App) SetRelayDial(dial relay.DialFunc) {
	a.mu.Lock()
	a.relayDial = dial
	a.mu.Unlock()
}

// deviceOnline reports whether the device's Say answered last time, or it
// is a phone the relay wakes: green either way, and called.
func (a *App) deviceOnline(host string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.online[host] || a.phones[host]
}

// deviceOffline reports whether the device was asked and did not answer,
// and is no phone to wake: it is not called (one not asked yet may be).
func (a *App) deviceOffline(host string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.asked[host] && !a.online[host] && !a.phones[host]
}

// ToWake reports whether the device is a phone asleep: woken by the relay
// before it is called (and dialled while it wakes). One the relay was not
// asked about yet (Say just started, the mesh not yet routed to the relay)
// is asked now; with no answer, it is woken all the same: a phone not
// woken never answers, and a computer's Say is only dialled longer.
func (a *App) ToWake(ctx context.Context, host string) bool {
	a.mu.Lock()
	known, phone, online, dial := a.phonesKnown[host], a.phones[host], a.online[host], a.relayDial
	a.mu.Unlock()
	switch {
	case online:
		return false
	case known || dial == nil:
		return phone
	}
	ctx, cancel := context.WithTimeout(ctx, wakeAsk)
	defer cancel()
	got, err := relay.Which(ctx, dial, a.store.Snapshot().Self, []string{host})
	switch {
	case errors.Is(err, relay.ErrUnavailable):
		return false
	case err != nil:
		log.Printf("[relay] which %s: %v; woken all the same", host, err)
		return true
	}
	phone = len(got) > 0
	a.notePhones(map[string]bool{host: phone})
	return phone
}

// notePhones keeps what the relay answered: true for a phone it wakes. The
// phones are kept beside the configuration (config.json:
// config-phones.json), known at once at the next start.
func (a *App) notePhones(ph map[string]bool) (changed bool) {
	a.mu.Lock()
	for h, phone := range ph {
		if a.phonesKnown == nil {
			a.phonesKnown = map[string]bool{}
		}
		a.phonesKnown[h] = true
		if phone {
			if a.phones == nil {
				a.phones = map[string]bool{}
			}
			changed = changed || !a.phones[h]
			a.phones[h] = true
		}
	}
	path := a.phonesPath
	var hosts []string
	for h := range a.phones {
		hosts = append(hosts, h)
	}
	a.mu.Unlock()
	if changed && path != "" {
		sort.Strings(hosts)
		data, _ := json.Marshal(hosts)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			log.Printf("[relay] the phones not kept: %v", err)
		}
	}
	return changed
}

// loadPhones reads the phones kept (notePhones).
func (a *App) loadPhones(path string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.phonesPath = path
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var hosts []string
	if err := json.Unmarshal(data, &hosts); err != nil {
		log.Printf("[relay] %s: %v", path, err)
		return
	}
	a.phones, a.phonesKnown = map[string]bool{}, map[string]bool{}
	for _, h := range hosts {
		a.phones[h], a.phonesKnown[h] = true, true
	}
}

// personOffline reports whether none of the person's devices (but this
// one) answered: a red ● from the start, green once one answers.
func (a *App) personOffline(p *contacts.Person, self string) bool {
	if p == nil {
		return false
	}
	has := false
	for _, d := range p.Devices {
		if d.Host == self {
			continue
		}
		if a.deviceOnline(d.Host) {
			return false
		}
		has = true
	}
	return has
}

// personOnline reports whether any of the person's devices (but this one)
// answered last time.
func (a *App) personOnline(p *contacts.Person, self string) bool {
	if p == nil {
		return false
	}
	for _, d := range p.Devices {
		if d.Host != self && a.deviceOnline(d.Host) {
			return true
		}
	}
	return false
}
