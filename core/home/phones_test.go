package home

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/svanichkin/say/contacts"
)

// A call to a device: a phone the relay answered for is woken; one it was
// not asked about, with no relay to ask, is not.
func TestToWake(t *testing.T) {
	a := New(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	a.notePhones(map[string]bool{"200::2": true, "200::3": false})
	got := a.ToWake(context.Background(), []contacts.Device{{Host: "200::2"}, {Host: "200::3"}, {Host: "200::4"}})
	if !slices.Equal(got, []bool{true, false, false}) {
		t.Fatalf("woken %v, want a phone only (no phone, no relay to ask: not)", got)
	}
}
