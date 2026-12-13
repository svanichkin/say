package model

import (
	"strings"
	"testing"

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
