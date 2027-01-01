// Package pageview is the menu as a system look shows it, for one drawn by
// the system's own elements in another language (desk/apple: a Mac's, an
// iPhone's, an iPad's; mobile: Android's): the tabs, the parts of the tab
// chosen at the left, the pages at the right, each line the control it is,
// all decided here (desk/model: Way, Page, Rows), as Windows' and Linux'
// looks have them. The look draws what Screen gives and tells what is done
// to it; it decides nothing of where things go. Bound with gomobile for a
// phone; on a Mac desk/apple calls it by name.
package pageview

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"sync"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus"
)

// Events is what the menu asks of the look: Changed, show Screen again;
// Show, the menu (true) or a call being dialled (false); Share, the
// system's sharing of a file (a path, "/…") or a link (text); ChooseFile,
// the system's chooser of a kind ("image": pictures), its answer Chosen;
// Ask, a question with yes and no (a form not filled left), its answer
// Answer; Sound, a menu's sound by name (tones.Menu).
type Events interface {
	Changed()
	Sound(name string)
	Show(on bool)
	Share(what string)
	ChooseFile(kind string)
	Ask(question string)
}

// Two locks: mu, the look's events and the answers it owes; wayMu, the
// way (a window's thread's alone: one call at a time), what the menu
// tells while it is held (Changed) going to the look under it: the look
// draws again later, on its own thread, never at once.
var (
	mu     sync.Mutex
	ev     Events
	chosen func(path string) // ChooseFile's answer (nil: none asked)
	asked  func()            // Ask's yes (nil: none asked)
	draft  *typed            // what is being typed in a field, not given yet (Typing)

	wayMu sync.Mutex
	menu  *model.Menu
	way   *model.Way
	pages map[string][]model.PageLine // the lines of the pages last given (Screen), by their place
)

// Start makes the menu's way for the look (once; later calls change
// events), hearing the menu (after menus.StartMenu).
func Start(events Events) {
	mu.Lock()
	ev = events
	mu.Unlock()
	wayMu.Lock()
	defer wayMu.Unlock()
	if menu == nil {
		menu = model.NewMenu(nil)
		menu.NoClose() // no x on the first column: the system's window has its own
		way = model.NewWay(menu)
		menu.Changed = func() { tell(func(e Events) { e.Changed() }) }
		menus.SetSettingsOpener(func() { tell(func(e Events) { e.ChooseFile("settings") }) }) // the system's own way to its settings
		menu.Show = func(on bool) { tell(func(e Events) { e.Show(on) }) }
		menu.Sound = func(name string) { tell(func(e Events) { e.Sound(name) }) }
		menu.SetShare(func(what string) { tell(func(e Events) { e.Share(what) }) })
		menu.ChooseFile = func(kind string, done func(string)) {
			mu.Lock()
			chosen = done
			mu.Unlock()
			tell(func(e Events) { e.ChooseFile(kind) })
		}
		way.Ask = func(yes func()) {
			mu.Lock()
			asked = yes
			mu.Unlock()
			tell(func(e Events) { e.Ask(lang.T(lang.FormLeave)) })
		}
		way.Flush = func() { // the field typed in is given before its page is left
			mu.Lock()
			d := draft
			draft = nil
			mu.Unlock()
			if d != nil {
				menu.SetField(d.keys, d.text, false)
			}
		}
		menu.Listen()
	}
}

// tell gives the look an event, outside the lock.
func tell(do func(Events)) {
	mu.Lock()
	e := ev
	mu.Unlock()
	if e != nil {
		do(e)
	}
}

// Stop: the look shows the menu no more (another look chosen).
func Stop() {
	wayMu.Lock()
	m := menu
	menu, way, pages = nil, nil, nil
	wayMu.Unlock()
	menus.SetSettingsOpener(nil)
	if m != nil {
		m.Stop()
	}
}

// typed is a field's path and what is typed in it.
type typed struct {
	keys []string
	text string
}

// with does do with the way, if there is one, under the lock; what it
// does to the menu is told after (Changed).
func with(do func(w *model.Way, m *model.Menu)) {
	wayMu.Lock()
	defer wayMu.Unlock()
	if way != nil {
		do(way, menu)
	}
}

// lineAt is line i of the page at place, as last given.
func lineAt(place string, i int) (model.PageLine, bool) {
	ls := pages[place]
	if i < 0 || i >= len(ls) {
		return model.PageLine{}, false
	}
	return ls[i], true
}

// ---- what is shown ----

// Screen is what the look shows, at width points wide (under
// model.OneColumn one column: the parts or the page), as JSON:
//
//	{"tabs": [{"key", "title", "icon"}], "tab": the one chosen,
//	 "alone": one column, "list": in it the parts shown, not the page,
//	 "parts": [{"key", "name", "icon", "avatar", "avatarStyle"}],
//	 "part": the one chosen, "plus": the tab's + shown,
//	 "pages": [the part's page, those opened over it, the one shown last]}
//
// a page: {"place": its name (lines are told by it and their place),
// "title", "kind": lines|dial|hello (dial: the address to call, its "field":
// placeholder, value; hello: the welcome), "lines": [line]}; a line: {"kind": link|check|field|slider|choice|label|
// picture|bar|round|value|act|menu|title|words|next, "text": as it reads now (a flash, a
// delete pressed once), "item": the menu's item (menus.Item), "keys": the
// column it is in, "choices", "ticked", "more", "head", "apart", "read",
// "further": its … opens what it opens, "blink", "edit": the choice
// chosen opens a column of its own}; "camera", "whole": our camera's
// picture over the page on top.
func Screen(w int) string {
	var out screen
	with(func(way *model.Way, m *model.Menu) {
		way.Narrow(w)
		if menus.Walled() {
			out = wallOf(m)
			return
		}
		s := way.Now(true)
		out = screenOf(way, m, s)
	})
	b, err := json.Marshal(out)
	if err != nil {
		return "{}"
	}
	return string(b)
}

type screen struct {
	Tabs  []tab  `json:"tabs"`
	Tab   string `json:"tab"`
	Alone bool   `json:"alone,omitempty"`
	List  bool   `json:"list,omitempty"`
	Parts []part `json:"parts"`
	Part  string `json:"part,omitempty"`
	Plus  bool   `json:"plus,omitempty"`
	Pages []page `json:"pages"`
	// Camera: our camera's picture over the page on top (ghost mode's
	// look), Whole its whole frame (a picture is taken from it).
	Camera bool `json:"camera,omitempty"`
	Whole  bool `json:"whole,omitempty"`
	// Wall: the first start's steps, the pages of the columns open (the
	// step's, those opened from it): shown in place of the tabs, nothing
	// else to go to until they are done (menus.Walled).
	Wall []page `json:"wall,omitempty"`
}

type tab struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Icon  string `json:"icon"`
}

// A synced contact style changes independently of the photo tag. Keep
// the photo cache and row identity stable when only the style changes.
func avatarStyle(it menus.Item) string {
	if it.Avatar == nil || it.Avatar.UID == "" || it.Avatar.UID == menus.MenuQR {
		return ""
	}
	data := menus.PersonLook(it.Avatar.UID)
	if len(data) == 0 {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:12])
}

type part struct {
	Style  string     `json:"avatarStyle,omitempty"`
	Key    string     `json:"key"`
	Name   string     `json:"name"`
	Icon   string     `json:"icon,omitempty"`
	Avatar any        `json:"avatar,omitempty"`
	About  bool       `json:"about,omitempty"` // pressed it does what it is for (a call back); its i opens what tells about it (PartAbout)
	Item   menus.Item `json:"item"`
}

type dialField struct {
	Placeholder string `json:"placeholder"`
	Value       string `json:"value,omitempty"`
}

type page struct {
	Invitation *invitationPage `json:"invitation,omitempty"`
	Place      string          `json:"place"`
	Title      string          `json:"title"`
	Kind       string          `json:"kind"`
	Field      *dialField      `json:"field,omitempty"`
	Lines      []line          `json:"lines"`
}

type line struct {
	Style   string       `json:"avatarStyle,omitempty"`
	Kind    string       `json:"kind"`
	Text    string       `json:"text"`
	Item    menus.Item   `json:"item"`
	Keys    []string     `json:"keys"`
	Choices []menus.Item `json:"choices,omitempty"`
	Ticked  int          `json:"ticked,omitempty"`
	More    []menus.Item `json:"more,omitempty"`
	Head    string       `json:"head,omitempty"`
	Foot    string       `json:"foot,omitempty"` // under the section it ends: what it is for
	Apart   bool         `json:"apart,omitempty"`
	Read    bool         `json:"read,omitempty"`
	Further bool         `json:"further,omitempty"`
	Blink   bool         `json:"blink,omitempty"` // it blinks, and is lit this moment (a field to fill, one not to be done)
	Edit    bool         `json:"edit,omitempty"`  // a choice whose one chosen opens a column of its own (EditChoice)
}

var kinds = map[model.RowKind]string{
	model.RowLink: "link", model.RowCheck: "check", model.RowField: "field", model.RowSlider: "slider",
	model.RowChoice: "choice", model.RowLabel: "label", model.RowPicture: "picture", model.RowBar: "bar",
	model.RowRound: "round", model.RowValue: "value", model.RowAct: "act", model.RowMenu: "menu",
	model.RowTitle: "title", model.RowWords: "words", model.RowNext: "next",
}

var pageKinds = map[model.PageKind]string{model.PageLines: "lines", model.PageDial: "dial", model.PageHello: "hello"}

func screenOf(w *model.Way, m *model.Menu, s model.Shown) screen {
	out := screen{Tab: w.Tab, Alone: w.Alone(), List: s.List, Part: w.Part, Plus: w.Plus(), Camera: m.Camera(), Whole: s.From.Whole}
	for _, it := range model.Tabs(s.Columns[0]) {
		title := it.Short
		if title == "" {
			title = model.ItemName(it)
		}
		out.Tabs = append(out.Tabs, tab{Key: it.Key, Title: title, Icon: model.Icon(it.Key)})
	}
	for _, it := range model.Parts(s.Columns) {
		p := part{Key: it.Key, Name: model.ItemName(it), Item: it, About: it.About}
		if it.Avatar != nil {
			p.Avatar = it.Avatar
			p.Style = avatarStyle(it)
		} else {
			p.Icon = model.Icon(it.Key)
		}
		out.Parts = append(out.Parts, p)
	}
	pages = map[string][]model.PageLine{}
	for _, pg := range stackOf(w, m, s) {
		out.Pages = append(out.Pages, pageOf(m, pg))
	}
	return out
}

// wallOf is the first start's steps: a page for each column open, the
// step's first.
func wallOf(m *model.Menu) screen {
	out := screen{Tabs: []tab{}, Parts: []part{}, Pages: []page{}, Camera: m.Camera()}
	pages = map[string][]model.PageLine{}
	cs := m.Columns()
	for i, c := range cs {
		s := m.Step(cs, i)
		out.Wall = append(out.Wall, pageOf(m, shownPage{
			place: placeOf(append([]string{"wall"}, c.Keys...), s.From.Key),
			title: s.Title,
			from:  s.From,
			kind:  s.Kind,
			lines: s.Lines,
		}))
	}
	return out
}

// shownPage is a page of the stack: what it is of, its lines.
type shownPage struct {
	place, title string
	from         menus.Item
	kind         model.PageKind
	lines        []model.PageLine
}

// The native invitation list already includes the links and their actions.
// Skip the intermediate list and link columns for QR and editing.
func invitationDetail(keys []string) bool {
	return len(keys) >= 5 && keys[0] == "call" && keys[1] == "invite" && keys[2] == "links" && (keys[4] == "show-qr" || keys[4] == "edit")
}

// stackOf is the pages of the tab shown, the part's first, the one on top
// last (s's): those under it kept by a look that pushes pages (a Mac's,
// an iPhone's stack).
func stackOf(w *model.Way, m *model.Menu, s model.Shown) []shownPage {
	top := shownPage{place: s.Place, title: s.Title, from: s.From, kind: s.Kind, lines: s.Lines}
	cs := s.Columns
	if len(cs) < 3 { // the part's page is the one shown
		return []shownPage{top}
	}
	// Keep the same identity when a visible page moves under another.
	top.place = placeOf(cs[len(cs)-1].Keys, s.From.Key)
	var under []shownPage
	if keys := cs[2].Keys; len(keys) > 1 && keys[1] != w.Part { // a form over the part (its +): the part's page under it
		if pg, ok := partPage(w, m, cs); ok {
			under = append(under, pg)
		}
	}
	end := len(cs) - 1
	for i := 2; i < end; i++ {
		if invitationDetail(cs[end].Keys) && (i == 3 || i == 4) {
			continue
		}
		from := opener(cs[i-1], cs[i].Keys)
		under = append(under, shownPage{
			place: placeOf(cs[i].Keys, from.Key),
			title: model.ItemName(from),
			from:  from,
			lines: model.Page(cs[i], from),
		})
	}
	return append(under, top)
}

// partPage is the page of the part chosen, not open (a form over it).
func partPage(w *model.Way, m *model.Menu, cs []model.Column) (shownPage, bool) {
	var from menus.Item
	ok := false
	for _, it := range model.Parts(cs[:2]) {
		if it.Key == w.Part {
			from, ok = it, true
		}
	}
	if !ok {
		return shownPage{}, false
	}
	pg := shownPage{place: placeOf([]string{w.Tab, w.Part}, from.Key), title: model.ItemName(from), from: from}
	switch {
	case from.Field != nil:
		pg.kind = model.PageDial
	case from.Opens:
		pg.lines = model.Page(m.ColumnAt([]string{w.Tab, w.Part}), from)
	default:
		pg.lines = model.Page(model.Column{Keys: []string{w.Tab}, Items: []menus.Item{from}}, menus.Item{})
	}
	return pg, true
}

// opener is the item of column c that opened the column at keys.
func opener(c model.Column, keys []string) menus.Item {
	last := keys[len(keys)-1]
	for _, it := range c.Items {
		if it.Key == last {
			return it
		}
	}
	return menus.Item{Key: last}
}

func placeOf(keys []string, key string) string {
	b, _ := json.Marshal(append(slices.Clone(keys), key))
	return string(b)
}

func pageOf(m *model.Menu, pg shownPage) page {
	out := page{Place: pg.place, Title: pg.title, Kind: pageKinds[pg.kind], Lines: []line{}}
	if pg.kind == model.PageDial && pg.from.Field != nil {
		out.Field = &dialField{Placeholder: pg.from.Field.Placeholder, Value: pg.from.Field.Value}
	}
	if len(pg.lines) > 0 && slices.Equal(pg.lines[0].Keys, []string{"call", "invite"}) {
		out.Invitation = invitationOf(m, pg.lines[0])
	}
	pages[pg.place] = pg.lines
	ks, _ := model.Rows(pg.lines)
	for i, l := range pg.lines {
		text, blink := m.ShownAt(l.Keys, l.Item)
		out.Lines = append(out.Lines, line{
			Kind: kinds[ks[i]], Text: text, Item: l.Item, Keys: l.Keys, Style: avatarStyle(l.Item),
			Choices: l.Choices, Ticked: model.Ticked(l.Choices), More: l.More,
			Head: l.Head, Foot: l.Foot, Apart: l.Apart, Read: l.Read, Further: model.OpensFurther(l.Item), Blink: blink, Edit: l.Edit,
		})
	}
	return out
}

// ---- what is done ----

// Tab: a tab chosen.
func Tab(key string) { with(func(w *model.Way, _ *model.Menu) { w.ChooseTab(key) }) }

// Part: a part chosen at the left.
func Part(key string) { with(func(w *model.Way, _ *model.Menu) { w.ChoosePart(key) }) }

// PartAbout: a part's i pressed (one About: a call in the history): what
// tells about it (the contact).
func PartAbout(key string) { with(func(w *model.Way, _ *model.Menu) { w.AboutPart(key) }) }

// Back: the page's back (the system's, or a swipe): the page under it.
func Back() {
	with(func(w *model.Way, m *model.Menu) {
		if menus.Walled() { // the steps' pages: the menu's own back
			m.Back()
			return
		}
		if path := m.Navigation().Path; len(path) == 5 && invitationDetail(path) {
			m.Open(path[:2], false)
			return
		}
		w.Back()
	})
}

// Plus: the tab's + pressed.
func Plus() { with(func(w *model.Way, _ *model.Menu) { w.Another() }) }

// Press: line i of the page at place pressed (a link, a switch, a bar's
// button, a round one, an act's button).
func Press(place string, i int) {
	with(func(w *model.Way, _ *model.Menu) {
		if l, ok := lineAt(place, i); ok {
			w.Press(l)
		}
	})
}

// Further: line i's … pressed: the column it opens.
func Further(place string, i int) {
	with(func(w *model.Way, _ *model.Menu) {
		if l, ok := lineAt(place, i); ok {
			w.Open(l)
		}
	})
}

// Choose: choice k of line i chosen (a picker's, a slider's value).
func Choose(place string, i, k int) {
	with(func(_ *model.Way, m *model.Menu) {
		if l, ok := lineAt(place, i); ok && k >= 0 && k < len(l.Choices) && !l.Choices[k].Tick {
			m.Do(l.Keys, l.Choices[k])
		}
	})
}

// EditChoice: line i's choice chosen opened (a voice's own column).
func EditChoice(place string, i int) {
	with(func(_ *model.Way, m *model.Menu) {
		if l, ok := lineAt(place, i); ok && len(l.Choices) > 0 {
			m.Open(append(slices.Clone(l.Keys), l.Choices[model.Ticked(l.Choices)].Key), true)
		}
	})
}

// Confirm: line i, which deletes, done after the system's question was
// answered yes (not pressed twice, as Say's own menus have it).
func Confirm(place string, i int) {
	with(func(_ *model.Way, m *model.Menu) {
		if l, ok := lineAt(place, i); ok {
			m.Do(l.Keys, l.Item)
		}
	})
}

// ConfirmMore: what line i does besides, its k-th, which deletes, done
// after the system's question was answered yes.
func ConfirmMore(place string, i, k int) { More(place, i, k) }

// More: what line i does besides, its k-th (a menu's at its …).
func More(place string, i, k int) {
	with(func(_ *model.Way, m *model.Menu) {
		if l, ok := lineAt(place, i); ok && k >= 0 && k < len(l.More) {
			m.Do(l.Keys, l.More[k])
		}
	})
}

// Set: line i's field typed (done: Enter, or left; else as it is typed,
// a field Live's).
func Set(place string, i int, value string, done bool) {
	with(func(_ *model.Way, m *model.Menu) {
		if l, ok := lineAt(place, i); ok && l.Item.Field != nil {
			m.SetField(append(slices.Clone(l.Keys), l.Item.Key), value, done)
		}
	})
}

// SetField: the field at path (JSON: its column's keys and its own) set
// to value (done: Enter, or left; else as it is typed, a field Live's).
// By its path, not its place: a field left gives its value as the page
// changes under it.
func SetField(path, value string, done bool) {
	var keys []string
	if json.Unmarshal([]byte(path), &keys) != nil || len(keys) == 0 {
		return
	}
	mu.Lock()
	if draft != nil && slices.Equal(draft.keys, keys) {
		draft = nil
	}
	mu.Unlock()
	with(func(_ *model.Way, m *model.Menu) { m.SetField(keys, value, done) })
}

// Typing: text is being typed in the field at path (JSON), not given yet:
// given before its page is left, a form not filled asked about.
func Typing(path, text string) {
	var keys []string
	if json.Unmarshal([]byte(path), &keys) != nil || len(keys) == 0 {
		return
	}
	mu.Lock()
	draft = &typed{keys, text}
	mu.Unlock()
}

// Chosen is the file chosen in the system's chooser (ChooseFile; "":
// none).
func Chosen(path string) {
	mu.Lock()
	done := chosen
	chosen = nil
	mu.Unlock()
	if done != nil && path != "" {
		done(path)
	}
}

// Answer is the question's answer (Ask): yes, the form given up and left.
func Answer(yes bool) {
	mu.Lock()
	do := asked
	asked = nil
	mu.Unlock()
	if do != nil && yes {
		with(func(*model.Way, *model.Menu) { do() })
	}
}

// At is the page the look shows, its path as JSON, for the other look to
// go on from (model.Switch: a phone's look changed).
func At() string {
	page := []string{}
	with(func(w *model.Way, _ *model.Menu) {
		if p := model.PageAt(w.Navigation()); p != nil {
			page = p
		}
	})
	b, _ := json.Marshal(page)
	return string(b)
}

// GoTo shows the page at path (JSON), where the other look left the menu.
func GoTo(path string) {
	var keys []string
	if json.Unmarshal([]byte(path), &keys) != nil {
		return
	}
	with(func(w *model.Way, _ *model.Menu) { w.Restore(model.Navigation{Path: keys}) })
}

// Navigation is where the look is, for the other look to go on from (Go
// alone: gomobile leaves it out).
func Navigation() model.Navigation {
	var nav model.Navigation
	with(func(w *model.Way, _ *model.Menu) { nav = w.Navigation() })
	return nav
}

// Restore shows where the other look left the menu (Go alone): false, not
// there.
func Restore(nav model.Navigation) (ok bool) {
	with(func(w *model.Way, _ *model.Menu) { ok = w.Restore(nav) })
	return ok
}

// Use: the user acts in this look: the menu's answers come to it.
func Use() { with(func(_ *model.Way, m *model.Menu) { m.Use() }) }

type invitationPage struct {
	Links    []menus.InviteCard `json:"links"`
	Heading  string             `json:"heading"`
	Add      string             `json:"add"`
	Expires  string             `json:"expires"`
	Language string             `json:"language"`
	Copy     string             `json:"copy"`
	Copied   string             `json:"copied"`
	Share    string             `json:"share"`
	QR       string             `json:"qr"`
	Edit     string             `json:"edit"`
	Delete   string             `json:"delete"`
	Confirm  string             `json:"confirm"`
	Failed   string             `json:"failed"`
	Busy     bool               `json:"busy"`
}

func invitationOf(m *model.Menu, l model.PageLine) *invitationPage {
	links := menus.InviteCards()
	if links == nil {
		return nil
	}
	copied := lang.T(lang.HomeCopied)
	for i := range links {
		keys := append(slices.Clone(l.Keys), "links", links[i].Key)
		text, _ := m.ShownAt(keys, menus.Item{Key: "copy", Busy: l.Item.Busy})
		links[i].Copied = text == copied
	}
	return &invitationPage{
		Links: links, Heading: lang.T(lang.InviteHeading), Add: lang.T(lang.HomeInvite),
		Expires: lang.T(lang.InviteExpires, "%@"), Language: lang.Language(),
		Copy: lang.T(lang.Copy), Copied: copied, Share: lang.T(lang.InviteShare), QR: lang.T(lang.SyncShowQR), Edit: lang.T(lang.InviteEdit),
		Delete: lang.T(lang.HomeDelete), Confirm: lang.T(lang.HomeDeleteForever), Failed: lang.T(lang.InviteFailed), Busy: l.Item.Busy,
	}
}

// Invitation acts on a stable row key. QR opens the selected link’s page.
func Invitation(place, key, action string) (result string) {
	with(func(_ *model.Way, m *model.Menu) {
		l, ok := lineAt(place, 0)
		if !ok || !slices.Equal(l.Keys, []string{"call", "invite"}) || !slices.Equal(m.Navigation().Path, l.Keys) {
			return
		}
		m.Use()
		switch action {
		case "add", "delete":
			if menus.ChangeInvitation(key, action == "add") {
				result = "ok"
			}
			return
		}
		keys := append(slices.Clone(l.Keys), "links", key)
		b, _ := json.Marshal(keys)
		js, err := menus.Menu(string(b))
		var items []menus.Item
		if err != nil || json.Unmarshal([]byte(js), &items) != nil {
			return
		}
		for _, it := range items {
			if it.Key != action || it.Off || it.Busy {
				continue
			}
			switch action {
			case "show-qr", "edit":
				if !m.Open(append(keys, it.Key), true) {
					m.Open(l.Keys, false)
					return
				}
			case "share":
				m.ShareAt(append(keys, it.Key))
			case "copy":
				m.Do(keys, it)
			default:
				return
			}
			result = "ok"
			return
		}
	})
	return result
}
