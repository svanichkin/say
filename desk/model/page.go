package model

import (
	"encoding/json"
	"slices"

	"github.com/svanichkin/say/menus"
)

// A page is a column as the system's look shows it: what may be chosen or
// turned without going deeper stands on it (Item.InPlace), as every system
// look shows it (Windows', Linux'; desk/pageview: the Mac's, the phones').

// PageLine is a page's line: an item, or a choice among several.
type PageLine struct {
	Keys []string   // the column its item is in (a choice's: the choices are)
	Item menus.Item // a choice's: whose it is, its name (Item.Name, Text)
	// Choices: one of them chosen, the one ticked; Scale: they are values in
	// order, a slider over them; Edit: the one chosen opens a column of its
	// own; More: what can be done besides, beside it (a menu's,
	// RowMenu: what it does, in the menu at its …).
	Choices []menus.Item
	Scale   bool
	Edit    bool
	More    []menus.Item
	Head    string // the section's name, over its first line
	Foot    string // what the section is for, under its last line (menus.Item.Note)
	Apart   bool   // a block of its own begins with it
	Read    bool   // a card's field not being edited: its words alone
}

// Page is column c's lines, from the item that opened it: a section in its
// place where the item is one, else the column, with what is in place in it.
func Page(c Column, from menus.Item) []PageLine { return waysFirst(pageLines(c, from)) }

func pageLines(c Column, from menus.Item) []PageLine {
	if from.InPlace == "section" && len(c.Keys) > 0 {
		own := from
		own.Items = nil
		for _, it := range c.Items {
			if !it.Back && !it.Close {
				own.Items = append(own.Items, it)
			}
		}
		ls := section(own, c.Keys)
		if len(ls) > 0 {
			ls[0].Head, ls[0].Apart = "", false // the page's title names it
		}
		return ls
	}
	var ls []PageLine
	var heading string
	for i := 0; i < len(c.Items); i++ {
		it := c.Items[i]
		if it.Back || it.Close {
			continue
		}
		if it.Role == menus.RoleSection {
			heading = it.Text
			continue
		}
		if heading != "" {
			lines := inPlace(it, c.Keys)
			if len(lines) > 0 {
				lines[0].Head, lines[0].Apart = heading, true
				heading = ""
			}
			ls = append(ls, lines...)
			continue
		}
		if n := chosenAndOpened(c.Items[i:]); n > 0 { // the voices
			ls = append(ls, PageLine{Keys: c.Keys, Item: menus.Item{Key: it.Key, Text: from.Text, Name: from.Name}, Choices: c.Items[i : i+n], Edit: true, Apart: it.Apart})
			i += n - 1
			continue
		}
		ls = append(ls, inPlace(it, c.Keys)...)
	}
	return ls
}

// inPlace is an item's lines in the column at keys.
func inPlace(it menus.Item, keys []string) []PageLine {
	under := append(append([]string(nil), keys...), it.Key)
	switch it.InPlace {
	case "choice", "scale":
		l := PageLine{Keys: under, Item: it, Choices: it.Items, Scale: it.InPlace == "scale", More: it.More, Apart: it.Apart}
		if it.Note != "" { // a choice of a section of its own: its name over it, the note under it
			l.Head, l.Foot, l.Apart = it.Text, it.Note, true
		}
		return []PageLine{l}
	case "section":
		return section(it, under)
	case "menu": // what it does in a menu at its …
		return []PageLine{{Keys: under, Item: it, More: it.Items, Apart: it.Apart}}
	}
	return []PageLine{{Keys: keys, Item: it, Apart: it.Apart}}
}

// section is an item's column at keys in its place: its items under its name
// (those done with a press one after another, one of them ticked: a choice
// of its name), then each section in it.
func section(it menus.Item, keys []string) []PageLine {
	var own, after, run []PageLine
	flush := func() {
		ticked := 0
		for _, l := range run {
			if l.Item.Tick {
				ticked++
			}
		}
		if len(run) > 1 && ticked == 1 {
			l := PageLine{Keys: keys, Item: menus.Item{Key: run[0].Item.Key, Text: it.Text, Name: it.Name}, Apart: run[0].Apart}
			for _, r := range run {
				l.Choices = append(l.Choices, r.Item)
			}
			run = []PageLine{l}
		}
		own, run = append(own, run...), nil
	}
	for _, c := range it.Items {
		if c.Apart {
			flush()
		}
		switch {
		case c.InPlace == "section":
			flush()
			after = append(after, inPlace(c, keys)...)
		case c.InPlace == "" && c.Does && !c.Opens && c.Field == nil && c.State == "" && c.Act == "" && !c.Danger:
			run = append(run, PageLine{Keys: keys, Item: c, Apart: c.Apart})
		default:
			flush()
			own = append(own, inPlace(c, keys)...)
		}
	}
	flush()
	if len(own) > 0 {
		own[0].Apart = true
		// Switches name themselves, and so does a choice of the section's name.
		if it.Note != "" || slices.ContainsFunc(own, func(l PageLine) bool { return l.Item.State == "" && !l.Item.Bottom }) && own[0].Choices == nil {
			own[0].Head = it.Text
			if it.Name != "" && it.Note == "" { // a noted section: its name over it, the shorter one its choice's
				own[0].Head = it.Name
			}
		}
	}
	if len(after) > 0 {
		after[0].Apart = true
	}
	if len(own) > 0 {
		own[len(own)-1].Foot = it.Note
	}
	return append(own, after...)
}

// chosenAndOpened is how many of items, from the first, are a block of those
// each chosen (done) and opened, one of them chosen (0: none).
func chosenAndOpened(items []menus.Item) int {
	n, ticked := 0, 0
	for i, it := range items {
		if i > 0 && it.Apart || !it.Opens || !it.Does || it.Leaf || it.Field != nil || it.Avatar != nil || it.Bottom ||
			it.Online || it.Offline || it.Asking {
			break
		}
		n++
		if it.Tick {
			ticked++
		}
	}
	if n > 1 && ticked == 1 {
		return n
	}
	return 0
}

// Do does item it of the column at keys where it stands on a page, not
// opened: heard as the pointer is on it (a voice), done, its flash shown.
func (m *Menu) Do(keys []string, it menus.Item) {
	m.Use()
	if it.Busy {
		return
	}
	path := pathOf(append(append([]string(nil), keys...), it.Key))
	if it.Hovers {
		m.hovers.add(func() { menus.MenuHover(path) })
	}
	if it.Sound == "" {
		it.Sound = "set"
	}
	menus.MenuReady(path, func() { m.done(path, it) })
	m.refresh()
}

// ShownAt is what item it of the column at keys reads now (Shown).
func (m *Menu) ShownAt(keys []string, it menus.Item) (text string, gone bool) {
	b, _ := json.Marshal(append(append([]string(nil), keys...), it.Key))
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.shownLocked(string(b), it)
}

// waysFirst is a page's lines with the ways to call the person (a block of
// its own: model's menus.wayItems) right under their picture, as a
// phone's contacts have them.
func waysFirst(ls []PageLine) []PageLine {
	if len(ls) == 0 || !ls[0].Item.Picture {
		return ls
	}
	from := 0
	for from < len(ls) && !wayToCall(ls[from]) {
		from++
	}
	if from == len(ls) {
		return ls
	}
	to := from + 1
	for to < len(ls) && !ls[to].Apart {
		to++
	}
	out := append([]PageLine{ls[0]}, ls[from:to]...)
	rest := append(append([]PageLine(nil), ls[1:from]...), ls[to:]...)
	if len(rest) > 0 {
		rest[0].Apart = true
	}
	return append(out, rest...)
}

func wayToCall(l PageLine) bool { return l.Item.Icon == "phone" || l.Item.Icon == "video" }

// IsWay: line i is one of the ways to call, or the switch in the
// same block with them (ghost mode's).
func IsWay(ls []PageLine, i int) bool {
	if wayToCall(ls[i]) {
		return true
	}
	if ls[i].Item.State == "" {
		return false
	}
	for ; i > 0 && !ls[i].Apart; i-- {
		if wayToCall(ls[i-1]) {
			return true
		}
	}
	return false
}

// ColumnAt is the column at keys as the menu has it now, opened or not (a
// page under the one shown, a part's beside a form over it).
func (m *Menu) ColumnAt(keys []string) Column { return m.columnAt(keys, "") }

// ShareAt shares from an inline menu without navigating into its column.
// The preparation can outlive the page that requested it.
func (m *Menu) ShareAt(keys []string) {
	m.Use()
	origin := m.Navigation().Path
	path := pathOf(keys)
	menus.MenuReady(path, func() {
		m.mu.Lock()
		share := m.share
		visible := m.lis != nil && !m.hidden && slices.Equal(origin, m.navigationLocked().Path)
		m.mu.Unlock()
		if visible && share != nil {
			if link, err := menus.MenuShare(path); err == nil {
				share(link)
			}
		}
	})
}
