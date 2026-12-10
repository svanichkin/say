package menus

import (
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
)

func (a *homeApp) diagItem() menu.Item {
	return menu.Item{Key: "diag", Text: lang.T(lang.HomeDiag), Open: a.diagMenu, Enter: a.CheckDiag}
}

// diagMenu: the lines as they are.
func (a *homeApp) diagMenu() []menu.Item {
	net, rel, push := a.Diag()
	line := func(key string, text lang.Key, v int) menu.Item { // a dot: green yes, red no, grey being asked
		return menu.Item{Key: key, Text: lang.T(text), Online: v > 0, Offline: v < 0, Asking: v == 0}
	}
	items := []menu.Item{line("net", lang.HomeDiagNet, net), line("relay", lang.HomeDiagRelay, rel)}
	if push != 0 {
		items = append(items, line("push", lang.HomeDiagPush, push))
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}
