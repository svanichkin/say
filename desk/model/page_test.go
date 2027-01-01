package model

import (
	"strings"
	"testing"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus"
)

// What stands on a page: choices as one line, a section's lines under its
// name, the voices' list with the one chosen to open.
func TestPage(t *testing.T) {
	do := func(key string, tick bool) menus.Item { return menus.Item{Key: key, Text: key, Does: true, Tick: tick} }
	reads := func(ls []PageLine) string {
		var out []string
		for _, l := range ls {
			s := strings.Join(l.Keys, "/") + ":" + l.Item.Key
			if l.Head != "" {
				s = "[" + l.Head + "] " + s
			}
			if len(l.Choices) > 0 {
				s += "(" + keysOf(Column{Items: l.Choices}) + ")"
			}
			if l.Edit {
				s += " edit"
			}
			out = append(out, s)
		}
		return strings.Join(out, ", ")
	}
	show := menus.Item{Key: "display", Text: "Show", InPlace: "choice", Items: []menus.Item{do("a", true), do("b", false)}}
	net := menus.Item{Key: "net", Text: "Network", InPlace: "section", Items: []menus.Item{{Key: "label", Text: "Label", Opens: true}, {Key: "lan", State: menus.SwitchOn, Does: true}}}
	voice := func(key string, tick bool) menus.Item { it := do(key, tick); it.Opens = true; return it }
	for _, c := range []struct {
		name string
		col  Column
		from menus.Item
		want string
	}{
		{"a section", Column{Keys: []string{"s", "c"}, Items: []menus.Item{do("os", false), do("dir", true), show, net, {Key: "<", Back: true}}}, menus.Item{Key: "c", Text: "Contacts", InPlace: "section"},
			"s/c:os(os dir), s/c/display:display(a b), [Network] s/c/net:label, s/c/net:lan"},
		{"a column", Column{Keys: []string{"v"}, Items: []menus.Item{voice("low", true), voice("high", false), {Key: "+", Act: menus.ActAdd, Bottom: true}}}, menus.Item{Key: "v", Text: "Voice"},
			"v:low(low high) edit, v:+"},
		{"nothing chosen", Column{Keys: []string{"me"}, Items: []menus.Item{do("a", false), do("b", false)}}, menus.Item{}, "me:a, me:b"},
	} {
		if got := reads(Page(c.col, c.from)); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

// A person's card has one edit button, first on the bar: its fields are words
// until it is pressed.
func TestCard(t *testing.T) {
	lines := func() []PageLine {
		return []PageLine{
			{Item: menus.Item{Key: "given", Field: &menus.Field{Value: "Bob", Card: true}}},
			{Item: menus.Item{Key: "share", Act: menus.ActShare, Bottom: true}},
			{Item: menus.Item{Key: "del", Act: menus.ActDelete, Bottom: true}},
		}
	}
	for _, c := range []struct {
		edited bool
		act    string
		field  RowKind
	}{{false, ActEdit, RowValue}, {true, ActDone, RowField}} {
		ls := card(lines(), c.edited)
		kinds, _ := Rows(ls)
		if len(ls) != 4 || ls[1].Item.Act != c.act || kinds[0] != c.field || kinds[1] != RowBar {
			t.Errorf("edited %v: %+v %v", c.edited, ls, kinds)
		}
	}
	if ls := card(lines()[1:], false); len(ls) != 2 {
		t.Errorf("no card's field, and a button: %+v", ls)
	}
	// A device's: only its label can be edited.
	device := func() []PageLine {
		return []PageLine{
			{Item: menus.Item{Key: "label", Field: &menus.Field{Value: "phone", Card: true}}},
			{Item: menus.Item{Key: "link", View: "read", Icon: "copy", Does: true}},
			{Item: menus.Item{Key: "braille", View: "read", Icon: "copy", Does: true}},
		}
	}
	keys := func(ls []PageLine) (s string) {
		for _, l := range ls {
			s += l.Item.Key + " "
		}
		return s
	}
	if got := keys(card(device(), false)); got != "label link braille edit " {
		t.Errorf("read: %s", got)
	}
	if got := keys(card(device(), true)); got != "label done " {
		t.Errorf("edited: %s", got)
	}
}

func TestSyncHeadings(t *testing.T) {
	c := Column{Items: []menus.Item{
		{Role: menus.RoleSection, Text: "Devices"}, {Key: "self", Text: "Mac"},
		{Role: menus.RoleSection, Text: "Sync"}, {Key: "cards", State: "on"}, {Key: "voice", State: "off"},
		{Role: menus.RoleSection, Text: "Link"}, {Key: "qr", Does: true},
	}}
	lines := Page(c, menus.Item{})
	if len(lines) != 4 || lines[0].Head != "Devices" || lines[1].Head != "Sync" || lines[2].Head != "" || lines[3].Head != "Link" {
		t.Fatalf("%+v", lines)
	}
}

func TestSyncNavigationButtons(t *testing.T) {
	for _, key := range []string{"device:phone", "scan", "invite"} {
		it := menus.Item{Key: key, Opens: true}
		if key == "scan" {
			it.Icon = "scan-qr"
		}
		if !OpensFurther(it) || rowOf(PageLine{Item: it}) != RowLink {
			t.Fatalf("%s needs a separate navigation button", key)
		}
		// Pressing the label must return without accessing the menu.
		new(Way).Press(PageLine{Item: it})
		it.Direct = true
		if OpensFurther(it) {
			t.Fatal("direct rows should not have an extra button")
		}
	}
}

func TestPairingControls(t *testing.T) {
	copyCode := menus.Item{Key: "copy-code", Icon: "copy", Does: true}
	if rowOf(PageLine{Item: copyCode}) != RowAct || OpensFurther(copyCode) {
		t.Fatal("copy should be an inline action")
	}
	c := Column{Keys: []string{"settings", "sync", "+", "invite"}, Items: []menus.Item{
		{Key: "qr", Picture: true},
		{Key: "<", Back: true},
		{Key: "x", Close: true},
	}}
	if lines := Page(c, menus.Item{}); len(lines) != 1 || lines[0].Item.Key != "qr" {
		t.Fatalf("unexpected QR page: %+v", lines)
	}
}

func TestPairingShareAvailability(t *testing.T) {
	m := new(Menu)
	row := func() menus.Item {
		return m.visibleItems([]menus.Item{{Key: "copy-code", Text: lang.T(lang.SyncCopyCode), Flash: lang.T(lang.HomeCopied), Icon: "copy", Does: true, Share: true}})[0]
	}
	copyRow := row()
	if copyRow.Share || copyRow.Icon != "copy" || copyRow.Text != lang.T(lang.SyncCopyCode) || copyRow.Flash == "" || rowOf(PageLine{Item: copyRow}) != RowAct {
		t.Fatal("missing clipboard fallback")
	}
	m.SetShare(func(string) {})
	shareRow := row()
	if !shareRow.Share || shareRow.Text != lang.T(lang.SyncShareCode) || shareRow.Icon != "share" || shareRow.Flash != "" || rowOf(PageLine{Item: shareRow}) != RowAct || OpensFurther(shareRow) {
		t.Fatal("expected inline system share without a copied flash")
	}
	m.SetShare(nil)
	if row().Share {
		t.Fatal("stale share action")
	}
}
