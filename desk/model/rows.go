package model

import (
	"fmt"
	"slices"
	"strings"

	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"
)

// PageKind is which page a system look shows (Shown).
type PageKind int

const (
	PageLines PageKind = iota // its lines
	PageDial                  // an address to call: From is its field
	PageHello                 // the welcome: Say's icon, its name (RowTitle), what is said under it (RowWords) in the middle, its button (RowNext) at the bottom
)

// Every kind of page and of row is drawn by every system look: Apple's,
// Android's, Windows', Linux' (desk/pageview's TestEveryLook, in check.sh).

// RowKind is which control of the system's a page's line is (PageLine).
type RowKind int

const (
	RowLink    RowKind = iota // opens a column or does something, pressed
	RowCheck                  // a switch
	RowField                  // a field to type in
	RowSlider                 // a slider
	RowChoice                 // one of several, chosen in its place
	RowLabel                  // only tells: not pressed
	RowPicture                // a person's picture alone
	RowBar                    // what is done with the page: its bar's button (+, delete, copy, share)
	RowRound                  // a way to call, the switch with them: a round button
	RowValue                  // a card's field read: its name, its words (PageLine.Read)
	RowAct                    // tells, a button at its end does it (a file chosen, a text copied)
	RowMenu                   // tells, a … at its end shows what it does in a menu (PageLine.More: done by Keys); the row pressed does nothing
	RowTitle                  // the page's own name, large, in the middle over its lines
	RowWords                  // what is said under it, in the middle
	RowNext                   // the page's one button, wide, at its end; Enter presses it; off: grey, not see-through
)

// Rows is which control each of a page's lines is; like: pages alike in it
// have the same controls, only what they show may differ.
func Rows(ls []PageLine) (kinds []RowKind, like string) {
	kinds = make([]RowKind, len(ls))
	var b strings.Builder
	for i, l := range ls {
		kinds[i] = rowOf(l)
		if IsWay(ls, i) {
			kinds[i] = RowRound
		}
		fmt.Fprintln(&b, kinds[i], l.Item.Key, l.Head, l.Foot, l.Edit, len(l.Choices) > 0, len(l.More), OpensFurther(l.Item), l.Item.Does) // a row's … and its press made with it
		if l.Scale {
			fmt.Fprintln(&b, len(l.Choices))
		}
	}
	return kinds, b.String()
}

// SameRow is the place among ls of the line a row of that kind shows (l, as
// it was): -1: no longer there.
func SameRow(ls []PageLine, kinds []RowKind, l PageLine, kind RowKind) int {
	for i := range ls {
		if kinds[i] == kind && ls[i].Item.Key == l.Item.Key && slices.Equal(ls[i].Keys, l.Keys) && len(ls[i].More) == len(l.More) {
			return i
		}
	}
	return -1
}

func rowOf(l PageLine) RowKind {
	it := l.Item
	switch it.Role {
	case menus.RoleHello, menus.RoleTitle:
		return RowTitle
	case menus.RoleWords:
		return RowWords
	case menus.RoleNext:
		return RowNext
	}
	switch {
	case l.Read:
		return RowValue
	case l.Scale:
		return RowSlider
	case l.Choices != nil:
		return RowChoice
	case it.Bottom || it.Act != "" && it.Text == "":
		return RowBar
	case it.Picture:
		return RowPicture
	case it.InPlace == "menu":
		return RowMenu
	case it.Field != nil && it.Field.Choose != "", it.Icon == "copy" && it.Does, it.Key == "copy-code" && it.Share:
		return RowAct
	case Slides(it):
		return RowSlider
	case Types(it):
		return RowField
	case it.State != "":
		return RowCheck
	case Acts(it) || it.Off:
		return RowLink
	}
	return RowLabel
}

// Ticked is the place of the choice chosen.
func Ticked(choices []menus.Item) int {
	return max(0, slices.IndexFunc(choices, func(c menus.Item) bool { return c.Tick }))
}

// FieldName is a field's name beside it, its unit with it.
func FieldName(f *menus.Field) string {
	if f.Suffix == "" {
		return f.Placeholder
	}
	return f.Placeholder + ", " + strings.TrimSpace(f.Suffix)
}

// SameFace: a and b show the same person.
func SameFace(a, b menus.Item) bool {
	if a.Avatar == nil || b.Avatar == nil {
		return false
	}
	return *a.Avatar == *b.Avatar
}

// PeerName is who a call is with, in a window's title.
func PeerName(who api.Peer) string {
	name := who.Name
	if name == "" {
		name = who.Host
	}
	if name == "" {
		name = "Say"
	}
	if who.Label != "" && who.Label != name {
		name += " · " + who.Label
	}
	return name
}

// Route is the call's way and its ping, as a view's figures have them.
func (p Ping) Route() string { return strings.TrimSpace(p.Path + " " + p.Latency) }
