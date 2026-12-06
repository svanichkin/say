package home

import (
	"context"
	"path/filepath"
	"testing"
)

// A call to a device: a phone the relay answered for is woken; one it was
// not asked about, with no relay to ask, is not.
func TestToWake(t *testing.T) {
	a := New(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	a.notePhones(map[string]bool{"200::2": true, "200::3": false})
	if !a.ToWake(context.Background(), "200::2") {
		t.Fatal("a phone is not woken")
	}
	if a.ToWake(context.Background(), "200::3") {
		t.Fatal("no phone: woken")
	}
	if a.ToWake(context.Background(), "200::4") {
		t.Fatal("no relay to ask (no dial): woken")
	}
}
