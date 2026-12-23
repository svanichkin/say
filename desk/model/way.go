package model

import (
	"slices"
	"strings"

	"github.com/svanichkin/say/menus"
)

// Way is a window's way through the menu, laid out and acting alike in
// every system look, whatever controls show it: the first column's pages as tabs;
// beside them the tab's parts as a list, and + (another); the part chosen as
// a page at the right. A tab always has a part open there: the one chosen
// there last, else its Start, else its first. Used on the window's thread
// alone.
type Way struct {
	m      *Menu
	Tab    string            // the tab chosen
	Part   string            // the part chosen of it
	Add    string            // the key of the tab's + ("": none)
	kept   map[string]string // by tab: its part chosen last
	stuck  string            // a part tried that opens no column
	place  string            // the page shown
	edits  string            // the card being edited, its place ("": none)
	narrow bool              // one column: the parts, or the page over them
	wall   bool              // the first start's steps shown: a page alone, whatever the width
	sized  bool              // the width told once: its next change is the window's
	paged  map[string]bool   // by tab: its page shown over its parts (one column: a part chosen; narrowed: the tab shown)
	// Ask is the window's question before a form not filled is left with
	// what is typed in it (Menu.Unfinished): yes, given up, it leaves
	// (nil: the form's fields blink, as Say's own menus).
	Ask func(yes func())
	// Flush gives the menu what is being typed in the window's field
	// (SetField) before a page is left (nil: the window gives it itself).
	Flush func()
}

// leave does do, which leaves the page shown: a form not filled with
// something typed in it is asked about first (Ask), left only if given up.
func (w *Way) leave(do func()) {
	if w.Flush != nil {
		w.Flush()
	}
	if w.Ask == nil {
		do()
		return
	}
	if !w.m.Unfinished() { // nothing to lose: left at once, unblinking
		w.m.Discard()
		do()
		return
	}
	w.Ask(func() {
		w.m.Discard()
		do()
	})
}

// OneColumn is the width, in points, under which a window shows one column:
// the tab's parts, or the page chosen over them, back going to the parts
// (as a phone's). Wider: side by side. Every system look's.
const OneColumn = 600

// Narrowest is the width, in points, a system look's window can be made: a
// phone's (the Mac's own in desk/apple/mac/Window.swift).
const Narrowest = 360

// Narrow tells the window's width in points: under OneColumn one column;
// changed: it was the other before (the window drawn again).
func (w *Way) Narrow(width int) (changed bool) {
	was, sized := w.narrow, w.sized
	w.narrow, w.sized = width < OneColumn, true
	if w.narrow && !was && sized { // narrowed: the tab shown keeps its page, the others show their parts
		clear(w.paged)
		w.paged[w.Tab] = true
	}
	return was != w.narrow
}

// Plus tells whether the tab's + is shown: over its parts, as the iPhone's
// (one column, a page shown over them: none).
func (w *Way) Plus() bool { return !w.wall && w.Add != "" && (!w.narrow || !w.paged[w.Tab]) }

// Alone: one column shown (the parts or the page; the first start's page).
func (w *Way) Alone() bool { return w.narrow || w.wall }

// A card (its fields: menus.Field.Card) is read until its one edit button, on
// the bar over the page, is pressed; the same button ends it.
const (
	ActEdit = "edit"
	ActDone = "done"
)

// card is a page's lines with that button, if it is a card's: those shown
// only while it is read, or only while edited (menus.Item.View), as it is.
func card(ls []PageLine, edited bool) []PageLine {
	is := false
	for i, l := range ls {
		if f := l.Item.Field; f != nil && f.Card {
			is, ls[i].Read = true, !edited
		}
	}
	if !is {
		return ls
	}
	hidden := "edit" // read: the lines edited alone hidden
	if edited {
		hidden = "read"
	}
	ls = slices.DeleteFunc(ls, func(l PageLine) bool { return l.Item.View == hidden })
	act := ActEdit
	if edited {
		act = ActDone
	}
	at := slices.IndexFunc(ls, func(l PageLine) bool { return l.Item.Bottom })
	if at < 0 {
		at = len(ls)
	}
	return slices.Insert(ls, at, PageLine{Item: menus.Item{Key: act, Act: act, Does: true, Bottom: true}}) // first on the bar
}

// Shown is the page at the right, as the window shows it.
type Shown struct {
	Columns []Column
	From    menus.Item // what the page is of: the item that opened it
	Title   string
	Kind    PageKind
	Lines   []PageLine // (PageDial: none)
	Back    bool       // opened from the part, or over it: back goes to it; one column: to the parts too
	Place   string     // which page it is: another, shown from its top
	List    bool       // one column: the tab's parts shown, not the page
	Tab     string     // the tab it is in
	Wall    bool       // the first start's step: its page alone, no tabs, no parts
	Depth   int        // how deep it is in its tab: the parts 1, a part 2, what it opens 3 on
}

// Slide is how a window goes from the page was to now: 1 deeper (pushed, in
// from the right), -1 back (popped, out to the right), 0 neither (the same
// page, another part beside it, another tab).
func Slide(was, now Shown) int {
	if was.Tab != now.Tab || was.Place == now.Place && was.List == now.List {
		return 0
	}
	switch {
	case now.Depth > was.Depth:
		return 1
	case now.Depth < was.Depth:
		return -1
	}
	return 0
}

// NewWay is the way through m.
func NewWay(m *Menu) *Way { return &Way{m: m, kept: map[string]string{}, paged: map[string]bool{}} }

// Now is what the window shows; open: it is on the screen (opening a part
// may begin something, the network checked).
func (w *Way) Now(open bool) Shown {
	if w.wall = menus.Walled(); w.wall {
		return w.wallNow()
	}
	cs := w.opened(open)
	if w.m.wentIn() { // the core went to a part (a link, a card): shown over the parts
		w.paged[w.Tab] = true
	}
	s := Shown{Columns: cs}
	page := cs[0].Items[cs[0].Cur]
	var top Column
	switch at := len(cs) - 1; {
	case len(cs) == 1:
		s.From = page
		if page.Field != nil {
			s.Kind = PageDial
		}
	case len(cs) == 2: // a part that opens no column: its row alone
		top = cs[1]
		for i, it := range top.Items {
			if it.Key == w.Part {
				s.From = it
				top.Items = top.Items[i : i+1]
				break
			}
		}
		s.Lines = Page(top, menus.Item{})
		if s.From.Field != nil { // the Call tab's address to call: its own page
			s.Kind, s.Lines = PageDial, nil
		}
	default:
		top = cs[at]
		last := top.Keys[len(top.Keys)-1]
		for _, it := range cs[at-1].Items {
			if it.Key == last {
				s.From = it
			}
		}
		s.Lines = Page(top, s.From)
	}
	s.Title = ItemName(s.From)
	s.Place = strings.Join(top.Keys, "\x00") + "\x00" + s.From.Key
	s.Tab, s.Depth = w.Tab, max(1, min(2, len(cs)), len(cs)-1) // the tab's page 1, a part's 2, on
	if open && s.Place != w.place && top.Keys != nil {         // another page: its sections in place entered, as a column opened is
		enterSections(top.Items, top.Keys)
	}
	if w.place = s.Place; w.edits != s.Place { // another page: read again
		w.edits = ""
	}
	s.Lines = card(s.Lines, w.edits != "")
	s.Back = deeper(cs, s.From)
	if w.narrow && len(cs) > 1 { // a tab of parts in one column
		s.List = !s.Back && !w.paged[w.Tab]
		s.Back = !s.List
		if s.List { // the window's title the tab's, as a phone's
			s.Title, s.Depth = ItemName(page), 1
		}
	}
	return s
}

// wallNow is the first start's step (menus.Walled), or the page opened from
// it.
func (w *Way) wallNow() Shown {
	cs := w.m.Columns()
	s := w.m.Step(cs, len(cs)-1)
	s.Columns, s.Wall, s.Back, s.Depth = cs, true, len(cs) > 1, len(cs)
	step := ""
	if !s.Back && len(s.Lines) > 0 {
		step = s.Lines[0].Item.Key
	}
	s.Place = "wall\x00" + strings.Join(cs[len(cs)-1].Keys, "\x00") + "\x00" + step
	w.place = s.Place
	return s
}

// Step is the page of column i of cs while the first start's steps are not
// done: what it is of, its title, its kind, its lines. The window's own items
// (Own) are no part of a step.
func (m *Menu) Step(cs []Column, i int) Shown {
	var s Shown
	c := cs[i]
	if i > 0 {
		s.From.Key = c.Keys[len(c.Keys)-1]
		for _, it := range cs[i-1].Items {
			if it.Key == s.From.Key {
				s.From = it
			}
		}
		s.Title = ItemName(s.From)
	} else {
		c.Items = slices.DeleteFunc(slices.Clone(c.Items), func(it menus.Item) bool {
			return slices.ContainsFunc(m.own, func(o Own) bool { return o.Key == it.Key })
		})
	}
	s.Lines = Page(c, s.From)
	if slices.ContainsFunc(c.Items, func(it menus.Item) bool { return it.Role == menus.RoleHello }) {
		s.Kind = PageHello
	}
	return s
}

// enterSections enters the sections shown in their place among items, in
// the column at keys, and those in them (MenuEnter: the diagnostics checked
// again as they are shown).
func enterSections(items []menus.Item, keys []string) {
	for _, it := range items {
		if it.InPlace != "section" {
			continue
		}
		under := append(append([]string(nil), keys...), it.Key)
		if it.Enters {
			menus.MenuEnter(pathOf(under))
		}
		enterSections(it.Items, under)
	}
}

// deeper: the page shown stands over the part (opened from it, or its +).
func deeper(cs []Column, from menus.Item) bool {
	return len(cs) > 3 || len(cs) == 3 && from.Act == menus.ActAdd
}

// Back is the page's back pressed: the page it was opened from; in one
// column, the part's own page leaves for the parts.
func (w *Way) Back() { w.leave(w.back) }

func (w *Way) back() {
	if menus.Walled() { // the menu's own back
		w.m.Back()
		return
	}
	if s := w.Now(true); deeper(s.Columns, s.From) || !w.narrow {
		w.m.Back()
		return
	}
	w.paged[w.Tab] = false
	w.m.refresh()
}

// Navigation is the place shown, for the other look to go on from: in one
// column with the parts shown, the tab's column at the part chosen.
func (w *Way) Navigation() Navigation {
	if s := w.Now(true); s.List {
		return Navigation{Path: []string{w.Tab}, Selected: w.Part}
	}
	return w.m.Navigation()
}

// opened is the menu's columns with the tab's part open.
func (w *Way) opened(open bool) []Column {
	cs := w.m.Columns()
	if cur := cs[0].Items[cs[0].Cur]; open && len(cs) == 1 && cur.Field == nil {
		for _, it := range append([]menus.Item{cur}, cs[0].Items...) { // the one chosen; none of the pages: the first
			if isTab(it) {
				w.m.Open([]string{it.Key}, false)
				cs = w.m.Columns()
				break
			}
		}
	}
	w.Tab, w.Add = cs[0].Items[cs[0].Cur].Key, ""
	if len(cs) == 1 {
		w.Part = w.Tab // the address to call: a part of itself
		return cs
	}
	var parts []menus.Item
	parts, w.Add = partsOf(cs[1])
	if len(cs) > 2 {
		if key := cs[2].Keys[1]; key != w.Add { // + is over the part chosen
			w.kept[w.Tab] = key
		}
	}
	if len(cs) > 3 { // a column that stands on the page before it: that page
		top := cs[len(cs)-1].Keys
		if page := menus.InPlaceOf(top); len(page) < len(top) {
			w.m.Open(top[:max(2, len(page))], false)
			cs = w.m.Columns()
		}
	}
	w.Part = ""
	for _, it := range parts {
		if it.Key == w.kept[w.Tab] || w.Part == "" && it.Start {
			w.Part = it.Key
		}
	}
	if len(parts) > 0 && !slices.ContainsFunc(parts, func(it menus.Item) bool { return it.Key == w.Part }) {
		w.Part = parts[0].Key
	}
	about := slices.ContainsFunc(parts, func(it menus.Item) bool { return it.Key == w.Part && it.About })
	// A part About (a call in the history) is not opened with its tab: its
	// row alone is its page, pressed it does what it is for (ChoosePart).
	if at := w.Tab + "\x00" + w.Part; open && len(cs) == 2 && w.Part != "" && at != w.stuck && !about {
		w.stuck = ""
		if !w.m.Open([]string{w.Tab, w.Part}, false) {
			w.stuck = at
		}
		cs = w.m.Columns()
	}
	return cs
}

// ChooseTab: a tab clicked: its part chosen last opened with it.
func (w *Way) ChooseTab(key string) {
	if key != w.Tab {
		w.leave(func() {
			w.stuck = ""
			w.m.Open([]string{key}, true)
		})
	}
}

// ChoosePart: a part chosen in the list: in place of the one open, or of what
// was opened from it (a form to fill is left at the second try).
func (w *Way) ChoosePart(key string) {
	if key == w.Tab { // the address to call
		return
	}
	if cs := w.m.Columns(); len(cs) > 1 {
		for _, it := range cs[1].Items {
			if it.Key == key && it.About && !it.Off { // a call in the history: called back, its row kept chosen
				w.kept[w.Tab] = key
				w.m.Do([]string{w.Tab}, it)
				return
			}
		}
	}
	w.leave(func() { w.choosePart(key) })
}

// AboutPart: a part's i pressed (one About: a call in the history): the
// column it opens (the contact), over the parts.
func (w *Way) AboutPart(key string) { w.leave(func() { w.choosePart(key) }) }

func (w *Way) choosePart(key string) {
	w.stuck = ""
	w.paged[w.Tab] = true // one column: the part over the parts
	if w.m.Open([]string{w.Tab, key}, true) || len(w.m.Columns()) == 2 {
		w.kept[w.Tab] = key
	}
	w.m.refresh() // the same part chosen again: shown over the parts all the same
}

// Another is the tab's + pressed.
func (w *Way) Another() {
	w.leave(func() {
		w.paged[w.Tab] = true
		w.m.Open([]string{w.Tab, w.Add}, true)
	})
}

// Press does line l of the page shown, pressed: an item of the column on top
// as in any menu; one of a section in its place, by its path.
func (w *Way) Press(l PageLine) {
	switch l.Item.Act {
	case ActEdit:
		w.edits = w.place
		w.m.refresh()
		return
	case ActDone:
		w.edits = ""
		w.m.refresh()
		return
	}
	if OpensFurther(l.Item) { // its … opens it (Open); the row does what it does, if anything (a voice chosen), as the Mac's
		if l.Item.Does && !l.Item.Off {
			w.m.Do(l.Keys, l.Item)
		}
		return
	}
	cs := w.m.Columns()
	if top := cs[len(cs)-1]; slices.Equal(top.Keys, l.Keys) {
		for k, it := range top.Items {
			if it.Key == l.Item.Key {
				w.m.Click(k)
			}
		}
		return
	}
	if l.Item.Opens { // another page's: the one shown left
		w.leave(func() { w.m.Open(append(slices.Clone(l.Keys), l.Item.Key), true) })
	} else if l.Item.Does && !l.Item.Off {
		w.m.Do(l.Keys, l.Item)
	}
}

// Open is line l's … pressed: the column it opens (OpensFurther).
func (w *Way) Open(l PageLine) {
	open := func() { w.m.Open(append(slices.Clone(l.Keys), l.Item.Key), true) }
	if cs := w.m.Columns(); slices.Equal(cs[len(cs)-1].Keys, l.Keys) { // from the page shown: over it
		open()
		return
	}
	w.leave(open)
}

// Tabs are the first column's pages (not Open Say and Quit, the icon's; nor x).
func Tabs(c Column) []menus.Item {
	var out []menus.Item
	for _, it := range c.Items {
		if isTab(it) {
			out = append(out, it)
		}
	}
	return out
}

func isTab(it menus.Item) bool { return it.Opens || it.Field != nil }

// Parts are the list's: the tab's column, or the address to call alone.
func Parts(cs []Column) []menus.Item {
	if len(cs) == 1 {
		return []menus.Item{cs[0].Items[cs[0].Cur]}
	}
	parts, _ := partsOf(cs[1])
	return parts
}

// partsOf is a tab's column as its parts: without <, x and +, those under
// the line last; add: its +.
func partsOf(c Column) (parts []menus.Item, add string) {
	var last []menus.Item
	for _, it := range c.Items {
		switch {
		case it.Back || it.Close:
		case it.Act == menus.ActAdd:
			add = it.Key
		case it.Bottom:
			last = append(last, it)
		default:
			parts = append(parts, it)
		}
	}
	return append(parts, last...), add
}

// ItemName is an item's name in the tabs, the list and the title: its name
// alone where its text tells what is chosen after it, its text, a field's
// placeholder.
func ItemName(it menus.Item) string {
	switch {
	case it.Name != "":
		return it.Name
	case it.Text == "" && it.Field != nil:
		return it.Field.Placeholder
	}
	return it.Text
}

// Restore positions a native page. The control owns the live text and
// selection, so the menu must not also hold a second, stale draft.
func (w *Way) Restore(nav Navigation) bool {
	selection := nav
	selection.Editing = false
	if !w.m.Restore(selection) {
		return false
	}
	if len(nav.Path) > 0 {
		w.paged[nav.Path[0]] = len(nav.Path) > 1 // the tab's column: its parts; a part's page: that page
		if len(nav.Path) == 1 && nav.Selected != "" {
			w.kept[nav.Path[0]] = nav.Selected // the part chosen in it: the one at the right
		}
	}
	if nav.Editing {
		page := w.Now(true)
		for _, line := range page.Lines {
			if line.Item.Key == nav.Selected && line.Item.Field != nil && line.Item.Field.Card && slices.Equal(line.Keys, nav.Path) {
				w.edits = w.place
				break
			}
		}
	}
	return true
}
