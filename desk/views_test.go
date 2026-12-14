package desk

import (
	"errors"
	"reflect"
	"testing"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/desk/skin"
)

func TestLazyViewCreation(t *testing.T) {
	started := 0
	d := &Desk{o: Options{StartClassic: func() error { started++; return nil }}, skin: skin.System}
	if err := d.SetSkin(skin.System); err != nil {
		t.Fatal(err)
	}
	// The two adapters are just callbacks until a window is requested.
	_ = d.view(skin.Classic)
	if started != 0 {
		t.Fatal("started classic on system startup")
	}
}

func TestViewSwitchSequence(t *testing.T) {
	nav := model.Navigation{Path: []string{"contacts"}, Selected: "given", Editing: true, Text: "А🙂я", Cursor: 2, Dirty: true}
	active, retired := 1, 0
	view := func() windowView {
		released := false
		return windowView{
			snapshot: func() *model.Navigation { return &nav },
			prepare:  func() error { return nil },
			show:     func() { active++ },
			release: func() {
				if released {
					t.Fatal("released twice")
				}
				released = true
				retired++
				active--
			},
			restore: func(got model.Navigation) {
				if !reflect.DeepEqual(nav, got) {
					t.Fatalf("lost edit: %+v", got)
				}
			},
		}
	}
	current := view()
	for i := range 100 {
		next := view()
		if err := switchView(current, next); err != nil {
			t.Fatal(err)
		}
		current = next
		if active != 1 || retired != i+1 {
			t.Fatalf("switch %d active=%d retired=%d", i, active, retired)
		}
	}
}

func TestViewCreationFailure(t *testing.T) {
	want := errors.New("renderer unavailable")
	nav := model.Navigation{Editing: true, Text: "unsaved"}
	from := windowView{snapshot: func() *model.Navigation { return &nav }, release: func() { t.Fatal("lost previous window") }}
	to := windowView{prepare: func() error { return want }, show: func() { t.Fatal("show after failure") }}
	if err := switchView(from, to); err != want || !nav.Editing || nav.Text != "unsaved" {
		t.Fatal("failure lost")
	}
}

func TestTrayWhileClosed(t *testing.T) {
	opened := 0
	d := &Desk{skin: skin.Classic, o: Options{Window: func() { opened++ }}}
	from := windowView{snapshot: func() *model.Navigation { return nil }, release: func() {}}
	if err := switchView(from, d.view(skin.Classic)); err != nil || opened != 0 {
		t.Fatal("tray created window")
	}
	d.switching = true
	d.Open()
	d.Open()
	if opened != 0 || !d.pendingOpen {
		t.Fatal("lost or duplicated open while switching")
	}
	d.finishSwitch()
	if opened != 1 || d.pendingOpen {
		t.Fatal("expected one deferred open")
	}
}
