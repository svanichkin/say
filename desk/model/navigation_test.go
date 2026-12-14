package model

import (
	"reflect"
	"testing"

	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"
)

func TestNavigationRoundTrip(t *testing.T) {
	startMenu(t, t.TempDir())
	a := NewMenu(nil)
	a.Go([]string{"contacts", "+"})
	at(t, a, "given")
	a.Paste("А🙂я")
	nav := a.Navigation()
	a.Stop()
	if !nav.Editing || !nav.Dirty || nav.Cursor != 3 || nav.Selected != "given" || nav.Text != "А🙂я" {
		t.Fatalf("first view: %+v", nav)
	}
	nav.Cursor = 2
	b := NewMenu(nil)
	defer b.Stop()
	if !b.Restore(nav) || !reflect.DeepEqual(b.Navigation(), nav) {
		t.Fatalf("second view: %+v", b.Navigation())
	}
	b.Backspace()
	b.Type('н')
	b.Paste("ь")
	b.refresh()
	got := b.Navigation()
	if got.Text != "Анья" {
		t.Fatalf("cursor edit: %+v", got)
	}
	if got.Cursor != 3 || !got.Dirty {
		t.Fatalf("cursor: %+v", got)
	}
	c := NewMenu(nil)
	defer c.Stop()
	if !c.Restore(got) || !reflect.DeepEqual(c.Navigation(), got) {
		t.Fatalf("return: %+v", c.Navigation())
	}
	stale := got
	stale.Selected = "missing"
	if c.Restore(stale) || !reflect.DeepEqual(c.Navigation(), got) {
		t.Fatal("stale field replaced current edit")
	}
	stale = got
	stale.Path = []string{"contacts", "p:removed"}
	if c.Restore(stale) || !reflect.DeepEqual(c.Navigation(), got) {
		t.Fatal("stale path replaced current edit")
	}
}

func TestSnapshotIsolation(t *testing.T) {
	m := &Menu{cols: []Column{{Keys: []string{"contacts"}, Items: []menus.Item{{
		Key: "given", Field: &menus.Field{Value: "A"}, Avatar: &api.Avatar{UID: "1"},
		Items: []menus.Item{{Key: "nested", Field: &menus.Field{Value: "B"}}},
		More:  []menus.Item{{Key: "more", Avatar: &api.Avatar{Tag: "C"}}},
	}}}}, editing: true, edit: "ABC", cursor: 1}
	a, b := m.Snapshot(), m.Snapshot()
	a.Navigation.Path[0] = "changed"
	a.Columns[0].Keys[0] = "changed"
	it := &a.Columns[0].Items[0]
	it.Key = "changed"
	it.Field.Value = "changed"
	it.Avatar.UID = "changed"
	it.Items[0].Field.Value = "changed"
	it.More[0].Avatar.Tag = "changed"
	if !reflect.DeepEqual(m.Snapshot(), b) || b.Navigation.Path[0] != "contacts" || b.Columns[0].Keys[0] != "contacts" {
		t.Fatal("mutated shared column")
	}
	other := b.Columns[0].Items[0]
	if other.Key != "given" || other.Field.Value != "A" || other.Avatar.UID != "1" || other.Items[0].Field.Value != "B" || other.More[0].Avatar.Tag != "C" {
		t.Fatal("leaked item mutation")
	}
	seen := map[reflect.Type]bool{}
	var check func(reflect.Type)
	check = func(typ reflect.Type) {
		if seen[typ] {
			return
		}
		seen[typ] = true
		switch typ.Kind() {
		case reflect.Struct:
			for i := 0; i < typ.NumField(); i++ {
				check(typ.Field(i).Type)
			}
		case reflect.Pointer:
			check(typ.Elem())
		case reflect.Slice:
			if typ.Elem().Kind() == reflect.Uint8 {
				t.Fatalf("pixel buffer: %s", typ)
			}
			check(typ.Elem())
		case reflect.String, reflect.Bool, reflect.Int, reflect.Uint64:
		default:
			t.Fatalf("unexpected snapshot field: %s", typ)
		}
	}
	check(reflect.TypeOf(b))
}
