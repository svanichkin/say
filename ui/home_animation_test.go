package ui

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestMenuSlideStopsWhenDetached(t *testing.T) {
	for _, tc := range []struct {
		name string
		stop func()
	}{
		{"detach", StopHome},
		{"call", func() { ShowHome(false) }},
		{"hidden", func() { SetWindowHidden(true) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer SetWindowHidden(false)
			synctest.Test(t, func(t *testing.T) {
				consume := func() bool {
					select {
					case <-redrawCh:
						return true
					default:
						return false
					}
				}
				consume()
				home.Lock()
				startAnimLocked(20)
				startAnimLocked(12) // supersedes the previous transition
				home.Unlock()
				time.Sleep(20 * time.Millisecond)
				synctest.Wait()
				if !consume() {
					t.Error("visible slide never requested a redraw")
				}
				tc.stop()
				synctest.Wait()
				consume() // the state change itself
				time.Sleep(250 * time.Millisecond)
				synctest.Wait()
				if consume() {
					t.Error("detached menu requested another redraw")
				}
			})
		})
	}
}
