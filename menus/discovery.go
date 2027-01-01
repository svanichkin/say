package menus

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/api"
	"github.com/svanichkin/saycore/contacts"
)

// Register on the UI thread so an edit can cancel even a queued lookup.
var previews sync.Map

type previewTask struct {
	ctx    context.Context
	cancel context.CancelFunc
	once   sync.Once
}

func BeginPreview(id string) {
	ctx, cancel := context.WithCancel(context.Background())
	previews.Store(id, &previewTask{ctx: ctx, cancel: cancel})
}

func CancelPreview(id string) {
	if t, ok := previews.LoadAndDelete(id); ok {
		t.(*previewTask).cancel()
	}
}

// ServicePreview returns plain, read-only lines. Run off the UI thread.
func ServicePreview(id, address string) (result string) {
	t, ok := previews.Load(id)
	if !ok {
		return ""
	}
	task := t.(*previewTask)
	task.once.Do(func() {
		defer CancelPreview(id)
		if task.ctx.Err() == nil {
			result = servicePreview(task.ctx, address)
		}
	})
	return result
}

func previewLine(s string) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		if unicode.IsSpace(r) {
			r = ' '
		}
		if !unicode.IsPrint(r) {
			continue
		}
		if n == 64 {
			b.WriteRune('…')
			break
		}
		b.WriteRune(r)
		n++
	}
	return strings.TrimSpace(b.String())
}

func servicePreview(ctx context.Context, address string) string {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	m, err := api.LookupService(ctx, address)
	if err != nil {
		return ""
	}
	language := lang.Language()
	lines := []string{previewLine(m.Card.Name.In(language))}
	if lines[0] == "" {
		lines[0] = m.Answer.Name
	}
	if note := previewLine(m.Card.Note.In(language)); note != "" {
		lines = append(lines, note)
	}
	var caps []string
	for name, v := range m.Answer.API {
		caps = append(caps, previewLine(name+" · "+v.State))
	}
	sort.Strings(caps)
	if len(caps) > 5 {
		caps = caps[:5]
	}
	return strings.Join(append(lines, caps...), "\n")
}

// Protected by homeApp.mu. A fresh pointer distinguishes A → B → A.
type serviceResult struct {
	target contacts.Device
	cancel context.CancelFunc
	text   string
}

func (a *homeApp) clearServiceLocked() {
	if a.service != nil {
		a.service.cancel()
		a.service = nil
	}
}

func (a *homeApp) editAddress(v string) {
	if v != "" {
		a.mu.Lock()
		a.clearServiceLocked()
		a.mu.Unlock()
	}
}

func (a *homeApp) serviceItems(d contacts.Device) []menu.Item {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.service == nil || a.service.target != d || a.service.text == "" {
		return nil
	}
	var items []menu.Item
	for i, line := range strings.Split(a.service.text, "\n") {
		items = append(items, menu.Item{Key: "service:" + strconv.Itoa(i), Text: line})
	}
	return items
}

func (a *homeApp) lookupLocked(raw string, d contacts.Device) {
	ctx, cancel := context.WithCancel(context.Background())
	p := &serviceResult{target: d, cancel: cancel}
	a.service = p
	go func() {
		defer cancel()
		text := servicePreview(ctx, raw)
		if text == "" {
			return
		}
		if a.applyPreview(p, text) {
			menu.Refresh()
		}
	}()
}

func (a *homeApp) applyPreview(p *serviceResult, text string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.service != p {
		return false
	}
	p.text = text
	return true
}
