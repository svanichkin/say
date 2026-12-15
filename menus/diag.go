package menus

import (
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/api"
)

// diagItem is the diagnostics: their column, or a section in its place (a
// system look's), checked again as it is shown.
func (a *homeApp) diagItem() menu.Item {
	return menu.Item{Key: "diag", Text: lang.T(lang.HomeDiag), Inline: true, Open: a.diagMenu, Enter: a.CheckDiag}
}

// diagMenu: the lines as they are now: the network's peers (as Say's first
// screen has them), the relay (a build that has one).
func (a *homeApp) diagMenu() []menu.Item {
	rel, _ := a.Diag()
	line := func(key string, text lang.Key, v int) menu.Item { // a dot: green yes, red no, grey being asked
		return menu.Item{Key: key, Text: lang.T(text), Online: v > 0, Offline: v < 0, Asking: v == 0}
	}
	n := a.Peers()
	items := []menu.Item{
		{Key: "peers", Text: lang.T(lang.Peers, n), Online: n > 0, Offline: n == 0},
	}
	if api.HasRelay() { // an official build
		items = append(items, line("relay", lang.HomeDiagRelay, rel))
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}
