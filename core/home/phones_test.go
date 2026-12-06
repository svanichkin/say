package home

import (
	"context"
	"path/filepath"
	"testing"
)

// The phones the relay wakes are kept: at the next start a call to one
// wakes it at once, before the relay can be asked again.
func TestPhonesKept(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "c.json")
	a := New(cfg, t.TempDir(), "200::1", 7777)
	a.notePhones(map[string]bool{"200::2": true, "200::3": false})
	b := New(cfg, t.TempDir(), "200::1", 7777)
	if !b.ToWake(context.Background(), "200::2") {
		t.Fatal("a phone kept is not woken")
	}
	b.mu.Lock()
	known := b.phonesKnown["200::3"]
	b.mu.Unlock()
	if known {
		t.Fatal("a device that is no phone kept: it is asked again at each start")
	}
	if b.ToWake(context.Background(), "200::3") {
		t.Fatal("no relay to ask (no dial): woken")
	}
}
