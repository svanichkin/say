package menus

import (
	"testing"

	"github.com/svanichkin/say/menus/menu"
)

// A column shown in its item's place: one of its choices (one ticked), or
// its items under its name; not one unmarked or empty.
func TestInline(t *testing.T) {
	do := func() {}
	col := func(items ...menu.Item) func() []menu.Item {
		return func() []menu.Item { return append(items, menu.BackItem(), menu.CloseItem()) }
	}
	choice := col(menu.Item{Key: "a", Tick: true, Do: do}, menu.Item{Key: "b", Do: do}, menu.Item{Key: "+", Act: menu.ActAdd, Bottom: true, Do: do}) // + the column's own
	switches := col(menu.Item{Key: "lan", State: menu.On, Do: do}, menu.Item{Key: "p2p", State: menu.Off, Do: do})
	for _, c := range []struct {
		it   menu.Item
		want string
	}{
		{menu.Item{Key: "x", Inline: true, Open: choice}, "choice"},
		{menu.Item{Key: "x", Inline: true, Open: switches}, "section"},
		{menu.Item{Key: "x", Scale: true, Open: choice}, "scale"},
		{menu.Item{Key: "x", Open: choice}, ""},
		{menu.Item{Key: "x", Inline: true}, ""},
		{menu.Item{Key: "x", Inline: true, Open: col()}, ""},
		{menu.Item{Key: "x", Inline: true, Open: col(menu.Item{Key: "a", Do: do}, menu.Item{Key: "b", Do: do})}, "section"},                   // none ticked
		{menu.Item{Key: "x", Inline: true, Open: col(menu.Item{Key: "a", Tick: true, Do: do}, menu.Item{Key: "b", Open: choice})}, "section"}, // a column in it
		{menu.Item{Key: "x", Inline: true, Open: col(menu.Item{Key: "a", Tick: true, Do: do}, menu.Item{Key: "s", State: menu.On, Do: do})}, "section"},
		{menu.Item{Key: "x", Scale: true, Open: switches}, ""},
	} {
		got := itemOf(c.it)
		if got.InPlace != c.want || c.want != "" && len(got.Items) != 2 {
			t.Errorf("%+v: %q, %d items", c.it, got.InPlace, len(got.Items))
		}
	}
}
