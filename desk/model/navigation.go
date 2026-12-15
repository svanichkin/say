package model

import (
	"slices"
	"unicode/utf8"

	"github.com/svanichkin/say/menus"
)

// Navigation can outlive a view. Cursor counts Unicode code points, not
// bytes or platform text offsets. No control, callback or video is retained.
type Navigation struct {
	Path     []string
	Selected string
	Editing  bool
	Text     string
	Cursor   int
	Dirty    bool
}

func (m *Menu) Navigation() Navigation {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.navigationLocked()
}

func (m *Menu) navigationLocked() Navigation {
	if len(m.cols) == 0 {
		return Navigation{}
	}
	nav := Navigation{Path: slices.Clone(m.cols[len(m.cols)-1].Keys)}
	if it, ok := m.currentLocked(); ok {
		nav.Selected = it.Key
		if m.editing && it.Field != nil {
			nav.Editing, nav.Text, nav.Cursor = true, m.edit, m.cursor
			nav.Dirty = m.edit != it.Field.Value
		}
	}
	return nav
}

// Restore enters no forms and commits no fields. If the target disappeared,
// keep the old view intact rather than apply an edit to a neighbouring row.
func (m *Menu) Restore(nav Navigation) bool {
	m.mu.Lock()
	cols := m.columnsFor(nav.Path, nav.Selected)
	for i, key := range nav.Path {
		if !hasOpener(cols[i].Items, key) {
			m.mu.Unlock()
			return false
		}
	}
	top := cols[len(cols)-1]
	var it menus.Item
	if top.Cur >= 0 && top.Cur < len(top.Items) {
		it = top.Items[top.Cur]
	}
	if (nav.Selected != "" && it.Key != nav.Selected) || (nav.Editing && (nav.Selected == "" || !Types(it))) {
		m.mu.Unlock()
		return false
	}
	m.cols = cols
	m.editing, m.edit, m.cursor, m.armed = nav.Editing, "", 0, ""
	if nav.Editing {
		m.edit = nav.Text
		m.cursor = max(0, min(nav.Cursor, utf8.RuneCountInString(nav.Text)))
	}
	m.mu.Unlock()
	m.shown(pathOf(nav.Path))
	m.hover()
	m.changed()
	return true
}

// columnsFor builds the columns at keys, the last at selected; a path's
// last key that opens no column of its own (a field, the address to call)
// is the item chosen in the column before it.
func (m *Menu) columnsFor(keys []string, selected string) []Column {
	if n := len(keys); n > 0 && selected == "" {
		parent := m.columnAt(keys[:n-1], "")
		for _, it := range parent.Items {
			if it.Key == keys[n-1] && (it.Field != nil || !it.Opens) {
				keys, selected = keys[:n-1], it.Key
				break
			}
		}
	}
	cols := make([]Column, 0, len(keys)+1)
	for i := 0; i <= len(keys); i++ {
		next := selected
		if i < len(keys) {
			next = keys[i]
		}
		cols = append(cols, m.columnAt(keys[:i], next))
	}
	return cols
}

// editLocked replaces the selection at the insertion point. Terminal input
// starts at the end. A restored editor may start in the middle.
func (m *Menu) editLocked(it menus.Item, insert string, back bool) bool {
	if !m.editing {
		m.editing, m.edit = true, it.Field.Value
		m.cursor = utf8.RuneCountInString(m.edit)
	}
	rs := []rune(m.edit)
	if back {
		if m.cursor == 0 {
			return false
		}
		m.edit = string(rs[:m.cursor-1]) + string(rs[m.cursor:])
		m.cursor--
	} else {
		m.edit = string(rs[:m.cursor]) + insert + string(rs[m.cursor:])
		m.cursor += utf8.RuneCountInString(insert)
	}
	return true
}

// MenuSnapshot is a single read of the columns and the in-progress edit.
type MenuSnapshot struct {
	Columns    []Column
	Navigation Navigation
}

func (m *Menu) Snapshot() MenuSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return MenuSnapshot{Columns: m.columnsLocked(), Navigation: m.navigationLocked()}
}

func cloneItems(items []menus.Item) []menus.Item {
	copyItems := slices.Clone(items)
	for i := range copyItems {
		it := &copyItems[i]
		if it.Field != nil {
			v := *it.Field
			it.Field = &v
		}
		if it.Avatar != nil {
			v := *it.Avatar
			it.Avatar = &v
		}
		it.Items = cloneItems(it.Items)
		it.More = cloneItems(it.More)
	}
	return copyItems
}
