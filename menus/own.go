package menus

import (
	"github.com/svanichkin/saycore/api"
	"slices"
	"strconv"

	"github.com/svanichkin/say/menus/menu"
)

// Own is an item of the app's own in the settings (SetSettings): its words
// and what it does are the app's; it is shown, chosen and done as every
// item of the menu. Open: it opens a column of them (< and x are put under
// them); Do: it is done; Slide: a slider. Camera: while the column it
// opens is open, our camera's picture stands over it, as it is (as over ghost
// mode's Appearance, nothing covered).
type Own struct {
	Key   string
	Text  string
	Tick  bool // the one chosen among its column's
	Start bool // chosen as its column opens
	Apart bool // a block of its own begins with it
	Do    func()
	// Hover and Unhover: the cursor came onto it, and left it (menu.Item's).
	Hover, Unhover func()
	Open           func() []Own
	Slide          *Slide
	Camera         bool
	// Name and InPlace (Inline) as an item's (menu.Item): its name alone, where Text
	// tells what is chosen after it; its column shown in its place (a
	// system look's).
	Name    string
	InPlace bool
	// Toggle: a switch, On whether it is on (Do turns it).
	Toggle, On bool
}

// Slide is a number from 0 to Max moved on a slider, Step at a time; Set is
// told each as it moves. The item's Text is its name.
type Slide struct {
	Value, Max, Step int
	Suffix           string // after the number ("%")
	Set              func(v int)
}

// SetAppearance puts the app's own items in Settings → Внешность, before
// ghost mode's (the shape people are shown in: who ""), and in Внешность of
// each contact's card (who: their UID), the contact's picture over them; nil: none.
func SetAppearance(items func(who string) []Own) {
	menuMu.Lock()
	defer menuMu.Unlock()
	menuHooks.Appearance = nil
	if items != nil {
		menuHooks.Appearance = func(who string, head ...menu.Item) []menu.Item { return ownItems(items(who), head...) }
	}
	if menuApp != nil {
		menuApp.SetHooks(menuHooks)
	}
}

// SetSettings puts the app's own items in the settings: items gives them as
// they are each time the settings are shown. An app not in Go has none.
func SetSettings(items func() []Own) {
	menuMu.Lock()
	defer menuMu.Unlock()
	menuHooks.Settings = nil
	if items != nil {
		menuHooks.Settings = func() []menu.Item { return ownItems(items()) }
	}
	if menuApp != nil {
		menuApp.SetHooks(menuHooks)
	}
}

// ownItems are own as the menu's, head over them and over every column they open.
func ownItems(own []Own, head ...menu.Item) []menu.Item {
	out := slices.Clone(head)
	for _, o := range own {
		it := menu.Item{Key: o.Key, Text: o.Text, Tick: o.Tick, Start: o.Start, Apart: o.Apart, Name: o.Name, Inline: o.InPlace,
			Hover: o.Hover, Unhover: o.Unhover}
		if o.Do != nil {
			it.Do = func() { o.Do(); menu.Refresh() }
		}
		if o.Open != nil {
			it.Open = func() []menu.Item { return append(ownItems(o.Open(), head...), menu.BackItem(), menu.CloseItem()) }
		}
		if o.Toggle {
			it.State = menu.SwitchOf(o.On)
		}
		if o.Camera {
			it.Camera, it.Enter, it.Leave = true, func() { api.SelfBare(true) }, func() { api.SelfBare(false) }
		}
		if s := o.Slide; s != nil {
			it.Text = ""
			it.Field = &menu.Field{Placeholder: o.Text, Value: strconv.Itoa(s.Value), Suffix: s.Suffix, Max: s.Max, Step: s.Step, Live: true, Set: func(v string) {
				n, err := strconv.Atoi(v)
				if err != nil || s.Set == nil {
					return
				}
				s.Set(min(max(0, n), s.Max))
				menu.Refresh()
			}}
		}
		out = append(out, it)
	}
	return out
}
