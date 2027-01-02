package menus

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/svanichkin/say/internal/micron"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/api"
	"github.com/svanichkin/saycore/contacts"
	"github.com/svanichkin/sayproto/discovery"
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

func CanLookupService(raw string) bool { return api.CanLookupService(raw) }
func ServiceLookupNotice() string      { return lang.T(lang.ServiceNotice) }
func ServiceLookupName() string        { return lang.T(lang.ServiceLookup) }

type pinOffer struct {
	Label   string `json:"label"`
	Payload string `json:"payload"`
	On      bool   `json:"on"`
}
type previewDoc struct {
	Pins  []pinOffer    `json:"pins,omitempty"`
	Lines []micron.Line `json:"lines"`
	Rev   int           `json:"rev"`
}

// ServiceDocument is called from the foreground UI after opt-in or an
// explicit preview request. Following a document never resubmits form data.
func ServiceDocument(id, address, path, revision string) (result string) {
	return previewRequest(id, address, path, revision, nil)
}

// ServiceQuery is only called by a native submit control. The rendered page
// is local state. Only selected values go over the wire.
func ServiceQuery(id, address, payload string) string {
	var q struct {
		Page  previewDoc
		At    int
		Edits map[int]string
	}
	if json.Unmarshal([]byte(payload), &q) != nil {
		CancelPreview(id)
		return ""
	}
	form := queryAt(q.Page, q.At, q.Edits)
	if form == nil {
		CancelPreview(id)
		return ""
	}
	return previewRequest(id, address, q.Page.Lines[q.At].Target, strconv.Itoa(q.Page.Rev), form)
}

type serviceForm struct {
	fields map[string][]string
	vars   map[string]string
}

func queryAt(page previewDoc, i int, edits map[int]string) *serviceForm {
	fields, ok := micron.Values(page.Lines, i, edits)
	if !ok || page.Lines[i].Target == "" {
		return nil
	}
	return &serviceForm{fields, micron.Variables(page.Lines[i].Submit)}
}
func previewRequest(id, address, path, revision string, form *serviceForm) (result string) {
	t, ok := previews.Load(id)
	if !ok {
		return ""
	}
	task := t.(*previewTask)
	task.once.Do(func() {
		defer CancelPreview(id)
		if task.ctx.Err() != nil {
			return
		}
		rev, err := strconv.Atoi(revision)
		if err != nil {
			return
		}
		doc := readDocument(task.ctx, address, path, rev, form)
		if task.ctx.Err() != nil || len(doc.Lines) == 0 {
			return
		}
		b, _ := json.Marshal(doc)
		result = string(b)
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

func readDocument(ctx context.Context, address, path string, rev int, form *serviceForm) previewDoc {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	var m discovery.Metadata
	var body string
	var err error
	if form == nil {
		m, body, err = api.ReadServicePage(ctx, address, rev, path)
	} else {
		m, body, err = api.QueryServicePage(ctx, address, rev, path, form.fields, form.vars)
	}
	if err != nil {
		return previewDoc{}
	}
	language := lang.Language()
	title := previewLine(m.Card.Name.In(language))
	if title == "" {
		title = previewLine(m.Answer.Name)
	}
	doc := previewDoc{Lines: []micron.Line{{Text: title, Heading: true}}}
	if note := previewLine(m.Card.Note.In(language)); note != "" {
		doc.Lines = append(doc.Lines, micron.Line{Text: note})
	}
	if v := m.Answer.API["micron"]; v.Ready(1) && v.UI != nil && v.UI.V == 1 {
		doc.Rev = v.UI.Rev
		if path == "" {
			for _, slot := range v.UI.Slots {
				b := shortcut{strings.TrimSpace(address), slot, v.UI.Rev, v.UI.Entry}
				if b.valid() && api.PublicPageAvailable(m, slot.Path) && len(doc.Pins) < 3 {
					payload, _ := json.Marshal(b)
					doc.Pins = append(doc.Pins, pinOffer{slotTitle(slot.At) + " · " + previewLine(slot.Label), string(payload), pinned(b)})
				}
			}
		}
		if path == "" {
			body = v.UI.Body
		}
		for _, line := range micron.Lines(body) {
			if line.Target != "" && !api.PublicPageAvailable(m, line.Target) {
				line.Target = ""
			}
			doc.Lines = append(doc.Lines, line)
		}
		return doc
	}
	var caps []string
	for name, v := range m.Answer.API {
		caps = append(caps, previewLine(name+" · "+v.State))
	}
	sort.Strings(caps)
	for _, v := range caps[:min(5, len(caps))] {
		doc.Lines = append(doc.Lines, micron.Line{Text: v})
	}
	return doc
}

// Protected by homeApp.mu. Only the current generation may publish a page.
type serviceResult struct {
	pin             shortcut
	edits           map[int]string
	target          contacts.Device
	raw             string
	cancel          context.CancelFunc
	page            previewDoc
	history         []previewDoc
	loading, failed bool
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
	p := a.service
	if p == nil || p.target != d {
		return nil
	}
	if p.loading {
		return []menu.Item{{Key: "service:wait", Text: "…"}}
	}
	var items []menu.Item
	if p.failed {
		items = append(items, menu.Item{Key: "service:error", Text: lang.T(lang.InviteFailed)})
	}
	if len(p.page.Lines) == 0 {
		if !ServiceLookupEnabled() {
			items = append(items, paragraph("service:notice", ServiceLookupNotice())...)
		}
		return append(items, menu.Item{Key: "service:lookup", Text: ServiceLookupName(), Do: func() { a.followService(p, "") }})
	}
	if len(p.history) > 0 {
		items = append(items, menu.Item{Key: "service:previous", Text: "← " + p.history[len(p.history)-1].Lines[0].Text, Do: func() {
			a.mu.Lock()
			if a.service == p {
				prev := len(p.history) - 1
				a.service = &serviceResult{pin: p.pin, target: d, raw: p.raw, page: p.history[prev], history: p.history[:prev], cancel: func() {}}
			}
			a.mu.Unlock()
			menu.Refresh()
		}})
	}
	if p.pin.Address == "" {
		for i, pin := range p.page.Pins {
			items = append(items, slotItem(i, pin.Label, pin.Payload))
		}
	}
	for i, line := range p.page.Lines {
		key := "service:" + strconv.Itoa(i)
		if line.Field != "" {
			val, edited := p.edits[i]
			if line.Kind == "" {
				if !edited {
					val = line.Value
				}
				items = append(items, menu.Item{Key: key, Field: &menu.Field{Placeholder: previewLine(line.Text), Value: val, Typed: true, Live: true, Set: func(v string) { a.setServiceValue(p, i, v) }}})
			} else {
				checked := val == "1" || !edited && line.Checked
				it := menu.Item{Key: key, Text: previewLine(line.Text), Do: func() {
					next := "1"
					if checked && line.Kind != "radio" {
						next = "0"
					}
					a.setServiceValue(p, i, next)
					menu.Refresh()
				}}
				if line.Kind == "radio" {
					it.Tick = checked
				} else {
					it.State = menu.SwitchOf(checked)
				}
				items = append(items, it)
			}
			continue
		}
		if line.Target == "" {
			items = append(items, paragraph(key, line.Text)...)
			continue
		}
		it := menu.Item{Key: key, Text: previewLine(line.Text)}
		if line.Target != "" && len(p.history) < 16 {
			if line.Submit != "" {
				it.Do = func() {
					a.mu.Lock()
					if a.service == p && !p.loading {
						if form := queryAt(p.page, i, p.edits); form != nil {
							a.fetchLocked(p, line.Target, form)
						} else {
							p.failed = true
						}
					}
					a.mu.Unlock()
					menu.Refresh()
				}
			} else {
				it.Do = func() { a.followService(p, line.Target) }
			}
			it.Icon = "ellipsis"
		}
		items = append(items, it)
	}
	return items
}

func (a *homeApp) setServiceValue(p *serviceResult, i int, value string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.service != p || p.loading {
		return
	}
	if p.edits == nil {
		p.edits = map[int]string{}
	}
	l := p.page.Lines[i]
	if l.Kind == "radio" {
		for j, item := range p.page.Lines {
			if item.Field == l.Field {
				p.edits[j] = "0"
			}
		}
	}
	p.edits[i] = value
}

func (a *homeApp) followService(p *serviceResult, path string) {
	a.mu.Lock()
	if a.service == p && !p.loading {
		a.fetchLocked(p, path, nil)
	}
	a.mu.Unlock()
	menu.Refresh()
}

func (a *homeApp) lookupLocked(raw string, d contacts.Device) {
	p := &serviceResult{target: d, raw: raw, cancel: func() {}}
	a.service = p
	if ServiceLookupEnabled() {
		a.fetchLocked(p, "", nil)
	}
}

func (a *homeApp) fetchLocked(previous *serviceResult, path string, form *serviceForm) {
	ctx, cancel := context.WithCancel(context.Background())
	p := &serviceResult{pin: previous.pin, target: previous.target, raw: previous.raw, cancel: cancel, loading: true}
	a.service = p
	go func() {
		defer cancel()
		rev := previous.page.Rev
		if path == "" {
			rev = 0
		}
		doc := readDocument(ctx, p.raw, path, rev, form)
		if p.pin.Address != "" && doc.Rev != p.pin.Rev {
			doc = previewDoc{}
		}
		a.mu.Lock()
		if a.service != p {
			a.mu.Unlock()
			return
		}
		p.loading = false
		p.history = previous.history
		p.failed = len(doc.Lines) == 0
		if p.failed {
			p.page = previous.page
			p.edits = previous.edits
		} else {
			p.page = doc
			if path != "" && len(previous.page.Lines) > 0 {
				p.history = append(p.history, previous.page)
			}
		}
		a.mu.Unlock()
		menu.Refresh()
	}()
}

// The classic view sizes its entire column after the longest line.
func paragraph(key, text string) []menu.Item {
	var items []menu.Item
	base := key
	r := []rune(text)
	for len(r) > 0 {
		n := min(48, len(r))
		if n < len(r) {
			for j := n; j > n/2; j-- {
				if unicode.IsSpace(r[j]) {
					n = j + 1
					break
				}
			}
		}
		items = append(items, menu.Item{Key: key, Text: strings.TrimSpace(string(r[:n]))})
		key = base + "/" + strconv.Itoa(len(items))
		r = r[n:]
	}
	return items
}
