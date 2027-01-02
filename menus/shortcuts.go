package menus

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/contacts"
	"github.com/svanichkin/saycore/prefs"
	"github.com/svanichkin/sayproto/discovery"
)

// A saved shortcut is a local bookmark, not a grant to run service code.
type shortcut struct {
	Address string
	Slot    discovery.Slot
	Rev     int
	Entry   string
}

func slotTitle(at string) string {
	switch at {
	case "calls":
		return lang.T(lang.HomeDialTab)
	case "contacts":
		return lang.T(lang.HomeContacts)
	case "settings":
		return lang.T(lang.HomeSettings)
	}
	return ""
}
func (b shortcut) valid() bool {
	if slotTitle(b.Slot.At) == "" || len(b.Address) > 128 || strings.ContainsAny(b.Address, "#/%~,🙂") {
		return false
	}
	if _, e := contacts.ParseDevice(b.Address); e != nil {
		return false
	}
	u := discovery.UI{V: 1, Rev: b.Rev, Entry: b.Entry, Body: ".", Slots: []discovery.Slot{b.Slot}}
	return u.Check(true) == nil
}
func (b shortcut) same(c shortcut) bool { return b.Address == c.Address && b.Slot.At == c.Slot.At }
func savedSlots() []shortcut            { sounds.Lock(); defer sounds.Unlock(); return slices.Clone(sounds.Pins) }
func pinned(b shortcut) bool            { return slices.Contains(savedSlots(), b) }

// SetServiceShortcut is only invoked from an explicit local control.
func SetServiceShortcut(payload string, on bool) bool {
	var b shortcut
	if json.Unmarshal([]byte(payload), &b) != nil || !b.valid() {
		return false
	}
	prefs.Lock.Lock()
	sounds.Lock()
	i := slices.IndexFunc(sounds.Pins, b.same)
	if on {
		if i >= 0 {
			sounds.Pins[i] = b
		} else if len(sounds.Pins) < 32 {
			sounds.Pins = append(sounds.Pins, b)
		} else {
			sounds.Unlock()
			prefs.Lock.Unlock()
			return false
		}
	} else if i >= 0 && sounds.Pins[i] == b {
		sounds.Pins = slices.Delete(sounds.Pins, i, i+1)
	}
	saveMenuPrefs("shortcuts")
	return true
}

func (a *homeApp) shortcuts(at string) []menu.Item {
	var out []menu.Item
	for _, b := range savedSlots() {
		if b.Slot.At != at || !b.valid() {
			continue
		}
		d, _ := contacts.ParseDevice(b.Address)
		raw, _ := json.Marshal(b)
		out = append(out, menu.Item{Key: "service-pin:" + at + ":" + b.Address, Text: "↗ " + previewLine(b.Slot.Label), Open: func() []menu.Item {
			items := paragraph("service:origin", b.Address)
			a.mu.Lock()
			show := a.service != nil && a.service.pin == b
			a.mu.Unlock()
			if show {
				items = append(items, a.serviceItems(d)...)
			} else {
				items = append(items, menu.Item{Key: "service:open", Text: previewLine(b.Slot.Label), Icon: "ellipsis", Do: func() {
					if !pinned(b) {
						return
					}
					a.mu.Lock()
					a.clearServiceLocked()
					path := b.Slot.Path
					if path == b.Entry {
						path = ""
					}
					a.fetchLocked(&serviceResult{target: d, raw: b.Address, pin: b, page: previewDoc{Rev: b.Rev}}, path, nil)
					a.mu.Unlock()
					menu.Refresh()
				}})
			}
			items = append(items, menu.Item{Key: "service:unpin", Text: slotTitle(at) + " · " + previewLine(b.Slot.Label), State: menu.SwitchOf(true), Do: func() { SetServiceShortcut(string(raw), false) }})
			return append(items, menu.BackItem(), menu.CloseItem())
		}, Leave: func() {
			a.mu.Lock()
			if a.service != nil && a.service.pin == b {
				a.clearServiceLocked()
			}
			a.mu.Unlock()
		}})
	}
	return out
}

func slotItem(i int, lTitle, payload string) menu.Item {
	var b shortcut
	_ = json.Unmarshal([]byte(payload), &b)
	on := pinned(b)
	return menu.Item{Key: "service:slot:" + strconv.Itoa(i), Text: lTitle, State: menu.SwitchOf(on), Do: func() { SetServiceShortcut(payload, !on) }}
}
