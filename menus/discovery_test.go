package menus

import (
	"context"
	"encoding/json"
	"github.com/svanichkin/sayproto/discovery"
	"strings"
	"testing"
	"time"

	"github.com/svanichkin/say/internal/micron"
	"github.com/svanichkin/saycore/contacts"
)

func TestPreviewGeneration(t *testing.T) {
	d := contacts.Device{Host: "200::1"}
	a := new(homeApp)
	ctx, cancel := context.WithCancel(t.Context())
	old := &serviceResult{target: d, cancel: cancel}
	a.service = old
	a.editAddress("200::2")
	if ctx.Err() == nil {
		t.Fatal("edit left discovery running")
	}
	a.service = &serviceResult{target: d, cancel: func() {}}
	a.followService(old, "/page/stale.mu")
	if a.service == old || a.service.loading {
		t.Fatal("stale action")
	}
	a.service.page.Lines = []micron.Line{{Text: "Example"}, {Text: "voice"}}
	if got := a.serviceItems(d); len(got) != 2 || got[0].Text != "Example" || got[0].Do != nil {
		t.Fatal(got)
	}
	if got := a.serviceItems(contacts.Device{Host: "200::2"}); len(got) > 0 {
		t.Fatal(got)
	}
}
func TestPreviewCancellation(t *testing.T) {
	BeginPreview("A")
	task, _ := previews.Load("A")
	CancelPreview("A")
	if task.(*previewTask).ctx.Err() == nil || ServiceDocument("A", "200::1", "", "0") != "" {
		t.Fatal("queued preview survived cancellation")
	}
	if got := previewLine("a\nb\u202ec"); got != "a bc" {
		t.Fatal(got)
	}
	if len([]rune(previewLine(strings.Repeat("я", 100)))) != 65 {
		t.Fatal("long name")
	}
}

func TestOptInDiscovery(t *testing.T) {
	sounds.Lock()
	path, loaded, off, lookup, pins := sounds.path, sounds.loaded, sounds.Off, sounds.Lookup, sounds.Pins
	sounds.Unlock()
	t.Cleanup(func() {
		sounds.Lock()
		sounds.path, sounds.loaded, sounds.Off, sounds.Lookup, sounds.Pins = path, loaded, off, lookup, pins
		sounds.Unlock()
	})
	cfg := t.TempDir() + "/config.json"
	loadSounds(cfg)
	if ServiceLookupEnabled() {
		t.Fatal("auto lookup must be opt-in")
	}
	a := new(homeApp)
	d := contacts.Device{Host: "202::11"}
	a.lookupLocked(d.Host, d)
	if a.service.loading {
		t.Fatal("lookup started without permission")
	}
	items := a.serviceItems(d)
	if len(items) < 2 || items[0].Key != "service:notice" || items[len(items)-1].Do == nil {
		t.Fatal(items)
	}
	setServiceLookup(true)
	SetMenuSounds(false)
	loadSounds(t.TempDir() + "/other.json")
	if ServiceLookupEnabled() {
		t.Fatal("permission followed another profile")
	}
	loadSounds(cfg)
	if !ServiceLookupEnabled() || MenuSounds() {
		t.Fatal("lost preference")
	}
}

func TestServiceFormMenu(t *testing.T) {
	d := contacts.Device{Host: "200::1"}
	a := new(homeApp)
	p := &serviceResult{target: d, page: previewDoc{Lines: micron.Lines("`<topic`>\n`<^|pick|a|*`A>\n`<^|pick|b`B>\n`[Search`:/page/q.mu`topic|pick]")}}
	a.service = p
	items := a.serviceItems(d)
	if len(items) != 4 || items[0].Field == nil || items[3].Do == nil || !items[1].Tick {
		t.Fatal(items)
	}
	items[0].Field.Set("text")
	a.setServiceValue(p, 2, "1")
	form := queryAt(p.page, 3, p.edits)
	if form == nil || form.fields["topic"][0] != "text" || form.fields["pick"][0] != "b" {
		t.Fatal(form)
	}
	a.service = nil
	items[0].Field.Set("stale")
	if p.edits[0] != "text" {
		t.Fatal("stale field updated")
	}
}

func TestApprovedShortcut(t *testing.T) {
	sounds.Lock()
	path, loaded, off, lookup, pins := sounds.path, sounds.loaded, sounds.Off, sounds.Lookup, sounds.Pins
	sounds.Unlock()
	t.Cleanup(func() {
		sounds.Lock()
		sounds.path, sounds.loaded, sounds.Off, sounds.Lookup, sounds.Pins = path, loaded, off, lookup, pins
		sounds.Unlock()
	})
	cfg := t.TempDir() + "/main.json"
	loadSounds(cfg)
	b := shortcut{"202::11", discovery.Slot{At: "calls", Path: "/page/index.mu", Label: "Help"}, 1, "/page/index.mu"}
	raw, _ := json.Marshal(b)
	a := new(homeApp)
	if len(a.shortcuts("calls")) != 0 || !SetServiceShortcut(string(raw), true) || !pinned(b) {
		t.Fatal("approval")
	}
	if !SetServiceShortcut(string(raw), true) || len(a.shortcuts("calls")) != 1 || len(a.shortcuts("settings")) != 0 {
		t.Fatal("duplicate or misplaced shortcut")
	}
	_ = a.shortcuts("calls")[0].Open()
	if a.service != nil {
		t.Fatal("passive navigation started lookup")
	}
	loadSounds(t.TempDir() + "/second.json")
	if pinned(b) {
		t.Fatal("cross-profile pin")
	}
	loadSounds(cfg)
	if !pinned(b) || !SetServiceShortcut(string(raw), false) || pinned(b) {
		t.Fatal("save/remove")
	}
	b.Slot.At = "unknown"
	raw, _ = json.Marshal(b)
	if SetServiceShortcut(string(raw), true) {
		t.Fatal("unknown placement")
	}
}

func TestSharedMenuPreferences(t *testing.T) {
	sounds.Lock()
	path, loaded, off, lookup, pins, classic, edited := sounds.path, sounds.loaded, sounds.Off, sounds.Lookup, sounds.Pins, sounds.Classic, sounds.Edited
	sounds.Unlock()
	defer func() {
		sounds.Lock()
		sounds.path, sounds.loaded, sounds.Off, sounds.Lookup, sounds.Pins, sounds.Classic, sounds.Edited = path, loaded, off, lookup, pins, classic, edited
		sounds.Unlock()
	}()
	a, b := t.TempDir()+"/a.json", t.TempDir()+"/b.json"
	loadSounds(a)
	SetMenuSounds(false)
	setServiceLookup(true)
	chooseLook(func(bool) {}, true)
	slot := shortcut{"202::11", discovery.Slot{At: "calls", Path: "/page/index.mu", Label: "Help"}, 1, "/page/index.mu"}
	raw, _ := json.Marshal(slot)
	if !SetServiceShortcut(string(raw), true) {
		t.Fatal("pin")
	}
	store := menuPreferences()
	for _, k := range []string{"sounds", "lookup", "shortcuts"} {
		loadSounds(a)
		value, at, e := store.Groups[k].Read()
		if e != nil || at.IsZero() {
			t.Fatal(k, e)
		}
		loadSounds(b)
		if err := store.SetAt(k, value, at); err != nil {
			t.Fatal(err)
		}
	}
	loadSounds(a)
	value, at, e := store.Groups["classic"].Read()
	if e != nil || at.IsZero() || string(value) != "true" {
		t.Fatal("missing interface preference")
	}
	loadSounds(b)
	if MenuSounds() || !ServiceLookupEnabled() || !pinned(slot) {
		t.Fatal("lost remote settings on restart")
	}
	if err := store.SetAt("shortcuts", []byte(`[{"Address":"invalid"}]`), at); err == nil || !pinned(slot) {
		t.Fatal("bad shortcut replaced saved data")
	}
	SetMenuSounds(true)
	if err := store.SetAt("sounds", []byte("false"), at.Add(-time.Hour)); err != nil || !MenuSounds() {
		t.Fatal("old update")
	}
}
