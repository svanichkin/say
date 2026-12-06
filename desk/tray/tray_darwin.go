//go:build darwin && !ios

// Package tray is the desk's tray, a skin's look aside: a panel under Say's
// icon showing the menu's column on top (one column, changed in place, the
// frame staying), what the user does there handed to the menu's model the
// same way whatever the skin; a skin gives only the View.
package tray

import (
	"sync"
	"unicode"

	"github.com/svanichkin/say/desk/mac"
	"github.com/svanichkin/say/desk/model"
)

// View is how a skin shows the menu: Show draws the model's column on top
// (scale: device pixels a point; room: the points it may take down from
// the icon; place: put under the icon afresh), Hide
// takes it away; ItemAt is the item under a pixel of what it showed (-1:
// none; a view whose rows tell their own clicks need not know).
type View interface {
	Show(m *model.Menu, scale, room float64, place bool)
	Hide()
	ItemAt(x, y int) int
}

// Tray is a skin's tray: the model, the view, whether it is open.
type Tray struct {
	m    *model.Menu
	view View

	mu     sync.Mutex
	shown  bool
	scale  float64
	room   float64
	placed bool
	wheel  int
}

// New is the tray of m shown by view.
func New(m *model.Menu, view View) *Tray { return &Tray{m: m, view: view} }

func (t *Tray) Start() {
	mac.Handle(mac.Handlers{
		Icon: t.icon, Mouse: t.mouse, Row: t.row, Key: t.key, Field: t.field,
		Paste: func(s string) { t.m.Paste(s) }, Outside: t.Close,
	})
}

func (t *Tray) Stop() { t.Close() }

func (t *Tray) Changed() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.shown {
		t.view.Show(t.m, t.scale, t.room, false)
	}
}

func (t *Tray) Close() {
	t.mu.Lock()
	was := t.shown
	t.shown, t.placed = false, false
	t.mu.Unlock()
	if was {
		t.view.Hide()
		t.m.ToFirst()
	}
}

// icon: the icon clicked opens the panel at the first column, or closes
// it.
func (t *Tray) icon(scale, room float64) {
	t.mu.Lock()
	if t.shown {
		t.mu.Unlock()
		t.Close()
		return
	}
	t.shown, t.scale, t.room = true, scale, room
	t.view.Show(t.m, scale, room, true)
	t.mu.Unlock()
}

// mouse: at a pixel of the view (the classic's picture).
func (t *Tray) mouse(kind mac.MouseKind, x, y, delta int) {
	i := -1
	if kind != mac.MouseScroll && kind != mac.MouseRight {
		i = t.view.ItemAt(x, y)
	}
	switch kind {
	case mac.MouseScroll:
		t.mu.Lock()
		t.wheel += delta
		steps := t.wheel / 20
		t.wheel -= steps * 20
		t.mu.Unlock()
		for ; steps > 0; steps-- {
			t.m.Up()
		}
		for ; steps < 0; steps++ {
			t.m.Down()
		}
	default:
		t.row(kind, i)
	}
}

// row: the pointer on item i (-1: none) of the column shown.
func (t *Tray) row(kind mac.MouseKind, i int) {
	switch kind {
	case mac.MouseMove:
		if i >= 0 {
			t.m.Choose(i)
		}
	case mac.MouseDown:
		if i >= 0 {
			t.m.Choose(i)
			t.m.Enter()
		}
	case mac.MouseRight:
		t.back()
	}
}

// macOS's key codes.
const (
	keyReturn = 36
	keyTab    = 48
	keyDelete = 51
	keyEsc    = 53
	keyEnter  = 76
	keyLeft   = 123
	keyRight  = 124
	keyDown   = 125
	keyUp     = 126
)

func (t *Tray) key(code int, text string) {
	switch code {
	case keyUp:
		t.m.Up()
	case keyDown, keyTab:
		t.m.Down()
	case keyReturn, keyEnter:
		t.m.Enter()
	case keyRight:
		if !t.onField() {
			t.m.Enter()
		}
	case keyLeft, keyEsc:
		t.back()
	case keyDelete:
		t.m.Backspace() // not in a field: back, as the window's
	default:
		for _, r := range text {
			if r >= 0x20 && !unicode.IsControl(r) && !(r >= 0xf700 && r <= 0xf8ff) { // macOS's function keys
				t.m.Type(r)
			}
		}
	}
}

// field: a native field of the column shown (item i) was typed in and
// left (done: with Return: on to the next line).
func (t *Tray) field(i int, value string, done bool) {
	cs := t.m.Columns()
	c := cs[len(cs)-1]
	if i < 0 || i >= len(c.Items) {
		return
	}
	t.m.SetField(append(append([]string(nil), c.Keys...), c.Items[i].Key), value, done)
	if done && !c.Items[i].Field.Submit {
		t.m.Down()
	}
}

func (t *Tray) onField() bool {
	cs := t.m.Columns()
	c := cs[len(cs)-1]
	return c.Cur < len(c.Items) && c.Items[c.Cur].Field != nil
}

// back leaves the column on top; on the first, closes the panel.
func (t *Tray) back() {
	if len(t.m.Columns()) == 1 {
		t.Close()
		return
	}
	t.m.Back()
}
