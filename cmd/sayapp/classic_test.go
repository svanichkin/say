//go:build (darwin && !ios) || windows || (((linux && !android) || freebsd || netbsd) && cgo)

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/svanichkin/say/app"
	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/desk/skin"
	"github.com/svanichkin/say/internal/surface"
	"github.com/svanichkin/say/ui"
)

func TestOldClassicExitDoesNotStopNewWindow(t *testing.T) {
	h := &classicHost{view: &classicView{}}
	h.retire(&classicView{})
	if h.view == nil {
		t.Fatal("retired the wrong window")
	}
}

func TestStaleViewEvents(t *testing.T) {
	current := new(classicView)
	h := &classicHost{view: current}
	old := &classicView{grids: make(chan ui.GridFrame, 1), stop: make(chan struct{})}
	for _, kind := range []string{"resize", "key", "click", "hover", "paste", "file", "url", "hidden", "close", "quit"} {
		if h.dispatch(old, surface.Event{Kind: kind, X: 2, Y: 3}) {
			t.Fatalf("accepted stale %s", kind)
		}
	}
	close(old.stop)
	old.push(cells.New(1, 1))
	if len(old.grids) != 0 || h.view != current || h.size.Load() != nil || h.hidden.Load() {
		t.Fatal("stale update reached current view")
	}
}

func TestClassicOpenRouting(t *testing.T) {
	previous := window.opened
	t.Cleanup(func() { window.opened = previous })
	h := new(classicHost)
	old := new(classicView)
	for i := range 100 {
		current := new(classicView)
		h.view = current
		for _, event := range []surface.Event{{Kind: "file", Text: "контакт.vcf"}, {Kind: "url", Text: "say:test"}} {
			calls := 0
			window.opened = func(text string, file bool) {
				calls++
				if text != event.Text || file != (event.Kind == "file") {
					t.Errorf("wrong open event %q file=%t", text, file)
				}
			}
			if h.dispatch(old, event) || !h.dispatch(current, event) || calls != 1 {
				t.Fatalf("switch %d, %s delivered %d times", i, event.Kind, calls)
			}
		}
		old = current
	}
}

func TestInProcessFrames(t *testing.T) {
	// A stalled presenter must neither stall the producer nor encode a
	// grid. The receiving view gets only its own most recent grid.
	var previous *classicView
	for range 100 {
		v := &classicView{stop: make(chan struct{}), grids: make(chan ui.GridFrame, 1)}
		last := cells.New(1, 1)
		sent := make(chan struct{})
		go func() {
			v.push(cells.New(2, 1))
			v.push(last)
			close(sent)
		}()
		select {
		case <-sent:
		case <-time.After(time.Second):
			t.Fatal("producer blocked on presentation")
		}
		if len(v.grids) != 1 || (<-v.grids).Grid != last {
			t.Fatal("frame replaced or copied")
		}
		if previous != nil {
			previous.push(last)
			if len(previous.grids) != 0 || len(v.grids) != 0 {
				t.Fatal("retired view accepted a frame")
			}
		}
		close(v.stop)
		previous = v
	}
}

func TestLegacyWindowSettings(t *testing.T) {
	dir := t.TempDir()
	protected := map[string]string{
		"family.json": `{"address":"demo-node","key":"test-only"}`,
		"family.key":  "fixture key",
		"friend.vcf":  "BEGIN:VCARD\nFN:Demo\nEND:VCARD\n",
	}
	put := func(name, contents string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for name, data := range protected {
		put(name, data)
	}
	// Literal files from the pre-migration schema, including the obsolete Tray flag.
	put("family-tray.json", `{"Tray":true,"Skin":"classic"}`)
	put("family-window.json", `{"X":-1200,"Y":70,"W":890,"H":595,"Max":true}`)
	args := []string{"-config", filepath.Join(dir, "family.json")}
	a := new(trayApp)
	a.tray.path = app.Beside(args, "-tray.json")
	if got := skinKept(a.tray.path); got != skin.Classic {
		t.Fatalf("legacy skin %q", got)
	}
	h := new(classicHost)
	h.placePath = app.Beside(args, "-window.json")
	want := model.Place{X: -1200, Y: 70, W: 890, H: 595, Max: true}
	if got, ok := h.place(); !ok || got != want {
		t.Fatalf("legacy place %+v", got)
	}
	a.setSkin(skin.System)
	want.X, want.Max = 90, false
	h.setPlace(want)
	h.flushPlace()
	if got, ok := h.place(); !ok || got != want || skinKept(a.tray.path) != skin.System {
		t.Fatal("updated settings not retained")
	}
	for name, data := range protected {
		if b, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(b) != data {
			t.Fatalf("profile file changed: %s", name)
		}
	}
}
