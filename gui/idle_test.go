//go:build uiprobe

package gui_test

import (
	"testing"

	"github.com/svanichkin/say/gui"
	"github.com/svanichkin/say/internal/uiprobe"
	"github.com/svanichkin/say/internal/uitest"
	"github.com/svanichkin/say/ui"
	"github.com/svanichkin/saycore/codec"
)

func TestIdleCounters(t *testing.T) {
	if uitest.Isolate(t, "idle") == "" {
		return
	}
	ui.SetPixelMode()
	want := uiprobe.Read()
	check := func() {
		t.Helper()
		if got := uiprobe.Read(); got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	}
	ui.StartHome(nil)
	ui.ShowHome(true)
	want.Home++
	check()
	grid := ui.Shot(100, 32)
	want.Grid++
	check()
	if _, err := gui.Shot(grid, 100, 32, 8, 16, gui.SayInput(), true); err != nil {
		t.Fatal(err)
	}
	want.Draw++
	check()
	ui.SetRemoteFrame(&codec.TextFrame{})
	ui.SetLocalFrame(&codec.TextFrame{})
	want.Frame += 2
	check()
	ui.StopHome()
	ui.SetWindowHidden(true)
	ui.RequestRedraw()
	check()
}
