//go:build darwin && !ios

package apple

import (
	"slices"
	"testing"
)

func TestMacViewHost(t *testing.T) {
	var host surfaceHost
	var got []SurfaceEvent
	old := 0
	for range 100 {
		got = nil
		id := host.attach(func(e SurfaceEvent) { got = append(got, e) })
		host.detach(old)
		want := []SurfaceEvent{
			{Kind: "resize", X: 890, Y: 560, Scale: 2},
			{Kind: "click", X: 10, Y: 20},
			{Kind: "key", X: 'Ю'},
			{Kind: "painted"},
		}
		for _, e := range want {
			host.deliver(old, e)
			host.deliver(id, e)
		}
		host.detach(id)
		host.deliver(id, SurfaceEvent{Kind: "close"})
		if !slices.Equal(want, got) {
			t.Fatalf("surface %d: %v", id, got)
		}
		old = id
	}
}
