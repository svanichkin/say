package model

import (
	"slices"

	"github.com/svanichkin/say/menus"
)

// View is a look's window as the looks' switch sees it, the same on every
// platform (a computer's tray app, a phone): Snapshot, where its menu is
// (nil: the window is not shown: the other opens none); Prepare readies
// the other one while this one still takes input; Release retires it;
// Show and Restore put the other one on the screen at that place.
type View struct {
	Snapshot func() *Navigation
	Prepare  func() error
	Show     func()
	Restore  func(Navigation)
	Release  func()
}

// Switch takes the menu from one look's window to the other's, at the
// place the first one showed (the look chosen on Interface's page: at its
// choice, LookLeft). Preparation failing, the first one is kept as it is.
func Switch(from, to View) error {
	nav := from.Snapshot()
	if nav != nil {
		// Prepare while the source can still accept input. If preparation
		// fails, neither its menu nor its media subscriptions have been retired.
		if err := to.Prepare(); err != nil {
			return err
		}
	}
	from.Release()
	if nav != nil {
		to.Show()
		to.Restore(LookLeft(*nav))
	}
	return nil
}

// LookLeft is where the other look goes on from nav: the look's choice
// is in place on Interface's page (the system's looks), the other look
// shows it as the column of its own it is (Say's window), not the page.
func LookLeft(nav Navigation) Navigation {
	place := menus.LookPlace()
	if !nav.Editing && slices.Equal(nav.Path, PageOf(place)) {
		return Navigation{Path: place}
	}
	return nav
}

// PageOf is keys (a column's, from the first) as the system's lists show
// them: a tab, its part (a page of its own there, one shown in place too:
// Settings' Contacts, Interface), then the columns opened from it, but
// those shown in their place.
func PageOf(keys []string) []string {
	page := menus.InPlaceOf(keys)
	if len(page) < 2 && len(keys) >= 2 {
		page = keys[:2]
	}
	return page
}

// PageAt is the page the system's lists show for nav: a tab or a part
// chosen (not opened) in Say's window is that page (its part at the left).
func PageAt(nav Navigation) []string {
	path := nav.Path
	if !nav.Editing && len(path) < 2 && nav.Selected != "" && menus.Opens(path, nav.Selected) {
		path = append(slices.Clone(path), nav.Selected)
	}
	return PageOf(path)
}
