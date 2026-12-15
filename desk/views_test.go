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
	view := func() model.View {
		released := false
		return model.View{
			Snapshot: func() *model.Navigation { return &nav },
			Prepare:  func() error { return nil },
			Show:     func() { active++ },
			Release: func() {
				if released {
					t.Fatal("released twice")
				}
				released = true
				retired++
				active--
			},
			Restore: func(got model.Navigation) {
				if !reflect.DeepEqual(nav, got) {
					t.Fatalf("lost edit: %+v", got)
				}
			},
		}
	}
	current := view()
	for i := range 100 {
		next := view()
		if err := model.Switch(current, next); err != nil {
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
	from := model.View{Snapshot: func() *model.Navigation { return &nav }, Release: func() { t.Fatal("lost previous window") }}
	to := model.View{Prepare: func() error { return want }, Show: func() { t.Fatal("show after failure") }}
	if err := model.Switch(from, to); err != want || !nav.Editing || nav.Text != "unsaved" {
		t.Fatal("failure lost")
	}
}

func TestTrayWhileClosed(t *testing.T) {
	opened := 0
	d := &Desk{skin: skin.Classic, o: Options{Window: func() { opened++ }}}
	from := model.View{Snapshot: func() *model.Navigation { return nil }, Release: func() {}}
	if err := model.Switch(from, d.view(skin.Classic)); err != nil || opened != 0 {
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
