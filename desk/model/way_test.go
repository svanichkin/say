package model

import (
	"strings"
	"testing"

	"github.com/svanichkin/saycore/core"
)

// A narrow window's one column: narrowed, the page shown stays; back, the
// parts; a part chosen over them, back to the parts; the other look told the parts' column at the part; told a
// part's page, shown over the parts; wide again, side by side.
func TestWayOneColumn(t *testing.T) {
	core.LoadPrefs("", false, false)
	startMenu(t, t.TempDir())
	m := NewMenu(nil)
	w := NewWay(m)
	w.ChooseTab("settings")
	w.Narrow(OneColumn - 1)
	if s := w.Now(true); s.List || !s.Back {
		t.Fatalf("narrowed: the page not kept: list %v, back %v", s.List, s.Back)
	}
	w.Back()
	if s := w.Now(true); !s.List || s.Back {
		t.Fatalf("back: list %v, back %v", s.List, s.Back)
	}
	w.ChoosePart("interface")
	if s := w.Now(true); s.List || !s.Back {
		t.Fatalf("a part chosen: list %v, back %v", s.List, s.Back)
	}
	if nav := w.Navigation(); strings.Join(nav.Path, "/") != "settings/interface" {
		t.Fatalf("the part's place: %v", nav.Path)
	}
	w.Back()
	s := w.Now(true)
	if !s.List {
		t.Fatal("back from the part: no parts")
	}
	if nav := w.Navigation(); strings.Join(nav.Path, "/") != "settings" || nav.Selected != "interface" {
		t.Fatalf("the parts' place: %v at %q", nav.Path, nav.Selected)
	}
	if !w.Restore(Navigation{Path: []string{"settings", "device"}}) {
		t.Fatal("not restored")
	}
	if s := w.Now(true); s.List || w.Part != "device" {
		t.Fatalf("restored a part: list %v, part %q", s.List, w.Part)
	}
	w.Narrow(OneColumn)
	if s := w.Now(true); s.List || s.Back {
		t.Fatalf("wide: list %v, back %v", s.List, s.Back)
	}
}
