package menu

import "testing"

type rec struct {
	name  string
	heard *[]string
}

func (r rec) Show(bool)            { *r.heard = append(*r.heard, r.name+" show") }
func (r rec) Refresh()             { *r.heard = append(*r.heard, r.name+" refresh") }
func (r rec) Flash(string, string) { *r.heard = append(*r.heard, r.name+" flash") }
func (r rec) BackTo(string)        {}
func (r rec) Descend([]string)     {}
func (r rec) GoTo([]string)        {}
func (r rec) OpenKey(string)       {}
func (r rec) Blink(string)         {}
func (r rec) DialCancel(func())    {}
func (r rec) Dialled()             {}

// Two screens: what an action asks goes to the one used last (the first
// added before any is used); Refresh to both; one removed hears nothing.
func TestScreens(t *testing.T) {
	var heard []string
	win, tray := rec{"win", &heard}, rec{"tray", &heard}
	rmWin := Add(win)
	rmTray := Add(tray)
	defer rmTray()
	Get().Flash("k", "x")
	Use(tray)
	Get().Flash("k", "x")
	Refresh()
	rmWin()
	Use(win) // gone: not used
	Get().Show(true)
	Refresh()
	want := []string{"win flash", "tray flash", "win refresh", "tray refresh", "tray show", "tray refresh"}
	if len(heard) != len(want) {
		t.Fatalf("heard %q", heard)
	}
	for i := range want {
		if heard[i] != want[i] {
			t.Fatalf("heard %q, want %q", heard, want)
		}
	}
}
