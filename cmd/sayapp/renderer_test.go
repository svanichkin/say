//go:build darwin || windows

package main

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/internal/uiprobe"
	"github.com/svanichkin/say/term"
	"github.com/svanichkin/say/ui"
)

// The drawing loop of a window closed draws nothing more, and draws again
// once the window is opened again (a phone's looks changed and changed back).
func TestRendererStopsAndStarts(t *testing.T) {
	ui.SetPixelMode()
	term.SetWindow(func() (int, int) { return 80, 30 })
	var drawn atomic.Int32
	ui.SetWindow(func(*cells.Grid) { drawn.Add(1) })
	draws := func() bool {
		from := drawn.Load()
		for range 40 {
			ui.RequestRedraw()
			time.Sleep(10 * time.Millisecond)
			if drawn.Load() > from {
				return true
			}
		}
		return false
	}
	for range 3 {
		ui.EnsureRenderer(context.Background())
		if !draws() {
			t.Fatal("started, it draws nothing")
		}
		ui.StopRenderer()
		if draws() {
			t.Fatal("stopped, it still draws")
		}
	}
}

// Hidden windows ignore redraw requests and resume without waiting for input.
func TestHiddenRenderer(t *testing.T) {
	ui.SetPixelMode()
	term.SetWindow(func() (int, int) { return 80, 30 })
	frames := make(chan struct{}, 1)
	ui.SetWindow(func(*cells.Grid) {
		select {
		case frames <- struct{}{}:
		default:
		}
	})
	ui.SetWindowHidden(true)
	defer ui.SetWindowHidden(false)
	before := uiprobe.Read()
	ui.EnsureRenderer(context.Background())
	defer ui.StopRenderer()
	ui.RequestRedraw()
	select {
	case <-frames:
		t.Fatal("drew a hidden screen")
	case <-time.After(150 * time.Millisecond):
	}
	if got := uiprobe.Read(); got != before {
		t.Fatalf("work behind a hidden window: before %+v, after %+v", before, got)
	}
	ui.SetWindowHidden(false)
	select {
	case <-frames:
	case <-time.After(time.Second):
		t.Fatal("no redraw on return")
	}
}
