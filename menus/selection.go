package menus

import (
	"strconv"
	"sync"

	"github.com/svanichkin/saycore/contacts"
)

// Device has no persistent ID. Keep the menu's opaque keys for the lifetime
// of the book, even when the devices change order. A label is not unique.
type deviceKeys struct {
	mu    sync.Mutex
	cards map[string]*cardKeys
}
type cardKeys struct {
	next  int
	hosts map[string]string
}

func (k *deviceKeys) keys(p *contacts.Person) []string {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.cards == nil {
		k.cards = make(map[string]*cardKeys)
	}
	card := k.cards[p.UID]
	if card == nil {
		card = &cardKeys{hosts: make(map[string]string)}
		k.cards[p.UID] = card
	}
	hosts := card.hosts
	keys := make([]string, len(p.Devices))
	for i, d := range p.Devices {
		if hosts[d.Host] == "" {
			hosts[d.Host] = "dev:" + strconv.Itoa(card.next)
			card.next++
		}
		keys[i] = hosts[d.Host]
	}
	return keys
}

// Carry the key over only when the address was edited explicitly. A
// replacement device with the same label must not inherit an open editor.
func (k *deviceKeys) moved(uid, from, to string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	hosts := k.cards[uid].hosts
	if key := hosts[from]; key != "" && from != to {
		delete(hosts, from)
		hosts[to] = key
	}
}
