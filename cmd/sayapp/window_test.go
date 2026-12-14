package main

import (
	"slices"
	"testing"
)

func TestWindowIntent(t *testing.T) {
	for _, tc := range []struct {
		name string
		tray bool
		act  func(windowActions)
		want []string
	}{
		{"hide and return", true, func(w windowActions) { w.pause(true); w.pause(false) }, []string{"pause", "resume"}},
		{"switch", true, func(w windowActions) { w.detach() }, []string{"detach"}},
		{"close", true, windowActions.close, []string{"end", "detach"}},
		{"close without tray", false, windowActions.close, []string{"quit"}},
		{"exit", true, func(w windowActions) { w.quit() }, []string{"quit"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			note := func(s string) func() { return func() { got = append(got, s) } }
			tc.act(windowActions{tray: tc.tray, detach: note("detach"), quit: note("quit"), endCall: note("end"), pause: func(hidden bool) {
				if hidden {
					got = append(got, "pause")
				} else {
					got = append(got, "resume")
				}
			}})
			if !slices.Equal(got, tc.want) {
				t.Fatalf("commands %v, want %v", got, tc.want)
			}
		})
	}
}
