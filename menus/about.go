package menus

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/svanichkin/say/internal/micron"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/contacts"
)

// About is stored in the existing profile field and obeys its sharing rule.
// A personal card never supplies service actions, even if it contains links.
func (a *homeApp) aboutItem(uid string) menu.Item {
	return menu.Item{Key: "about", Text: lang.T(lang.HomeAbout), Open: func() []menu.Item {
		p := a.Store().Snapshot().ByUID(uid)
		if p == nil {
			return []menu.Item{menu.BackItem(), menu.CloseItem()}
		}
		items := aboutPreview(p.About)
		items = append(items, menu.Item{Key: "edit", Text: lang.T(lang.InviteEdit) + " · Micron", Icon: "pencil", Open: func() []menu.Item { return a.editAbout(uid) }})
		return append(items, menu.BackItem(), menu.CloseItem())
	}}
}

func aboutPreview(about string) []menu.Item {
	var items []menu.Item
	for _, line := range micron.Lines(about) {
		items = append(items, paragraph("line:"+strconv.Itoa(len(items)), line.Text)...)
	}
	return items
}

func editAboutLine(about string, index int, old, value string) (string, bool) {
	lines := strings.Split(about, "\n")
	value = strings.ReplaceAll(value, "\r", "")
	if index < 0 || index > len(lines) {
		return about, false
	}
	if index == len(lines) {
		if old != "" || value == "" {
			return about, false
		}
		lines = append(lines, value)
	} else {
		if lines[index] != old {
			return about, false
		}
		if value == "" {
			lines = append(lines[:index], lines[index+1:]...)
		} else {
			lines[index] = value
		}
	}
	result := strings.Join(lines, "\n")
	if utf8.RuneCountInString(result) > contacts.AboutMax {
		return about, false
	}
	return result, true
}

// Each edit updates one line only. A blank last field allows keyboard-only
// insertion without a second Save action. A multiline paste splits naturally.
func (a *homeApp) editAbout(uid string) []menu.Item {
	p := a.Store().Snapshot().ByUID(uid)
	if p == nil {
		return []menu.Item{menu.BackItem(), menu.CloseItem()}
	}
	lines := strings.Split(p.About, "\n")
	if lines[len(lines)-1] != "" {
		lines = append(lines, "")
	}
	var items []menu.Item
	for i, v := range lines {
		key := "mu:" + strconv.Itoa(i)
		it := menu.Item{Key: key, Field: &menu.Field{Value: v, Placeholder: fmt.Sprintf("%s · %d", lang.T(lang.HomeAbout), i+1), Set: func(s string) {
			if s == v {
				return
			}
			applied := false
			a.updater(uid)(func(card *contacts.Person) {
				card.About, applied = editAboutLine(card.About, i, v, s)
			})
			if !applied {
				go menu.Get().Blink(key)
			}
		}}}
		items = append(items, it)
	}
	items = append(items, menu.Item{Key: "preview", Text: fmt.Sprintf("Micron · %d/%d", utf8.RuneCountInString(p.About), contacts.AboutMax), Open: func() []menu.Item {
		q := a.Store().Snapshot().ByUID(uid)
		var preview []menu.Item
		if q != nil {
			preview = aboutPreview(q.About)
		}
		return append(preview, menu.BackItem(), menu.CloseItem())
	}})
	return append(items, menu.BackItem(), menu.CloseItem())
}
