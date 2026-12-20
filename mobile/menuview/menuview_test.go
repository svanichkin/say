package menuview

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/svanichkin/say/menus"
	sayapi "github.com/svanichkin/saycore/api"
)

type rec struct {
	skins []bool
	went  []string
	at    string // the lists' page
}

func (r *rec) Skin(on bool) { r.skins = append(r.skins, on) }
func (r *rec) At() string {
	if r.at == "" {
		return "[]"
	}
	return r.at
}
func (r *rec) Navigate(path string) { r.went = append(r.went, path) }

// The look kept is read at the start; chosen in the settings, it is kept
// and the app told.
func TestChoice(t *testing.T) {
	dir := t.TempDir()
	if Chosen(dir) {
		t.Fatal("none kept: Say's own look")
	}
	if err := os.WriteFile(filepath.Join(dir, "skin.json"), []byte(`{"Classic":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	r := &rec{}
	Start(dir, r)
	if !Classic() {
		t.Fatal("Say's own look kept, not read")
	}
	setSkin(false)
	if Classic() || Chosen(dir) {
		t.Fatal("the system's look chosen, not kept")
	}
	if len(r.skins) != 1 || r.skins[0] {
		t.Fatalf("the app told %v", r.skins)
	}
	if len(r.went) != 1 || r.went[0] != "[]" { // Say's window at its first column: the lists at theirs
		t.Fatalf("the lists sent to %v", r.went)
	}
}

// The looks change places on a phone as on a computer (model.Switch): the
// lists on Interface's page, Say's window at the look's choice; from
// there, the lists at that page again.
func TestSwitchPlaces(t *testing.T) {
	if err := sayapi.Configure(&sayapi.Settings{AudioCodec: "opus", Menu: welcomedConf(t), Contacts: t.TempDir(), Port: 7777}); err != nil {
		t.Fatal(err)
	}
	if err := menus.StartMenu(); err != nil {
		t.Fatal(err)
	}
	r := &rec{at: `["settings","interface"]`}
	Start(t.TempDir(), r) // none kept: the system's look
	setSkin(true)
	if got := strings.Join(windowAt.Path, "/"); got != "settings/interface/skin" {
		t.Fatalf("Say's window at %s, not the look's choice", got)
	}
	setSkin(false)
	if got := r.went[len(r.went)-1]; got != `["settings","interface"]` {
		t.Fatalf("the lists sent to %s, not Interface's page", got)
	}
}

// welcomedConf is a configuration's path whose contacts' settings have the
// first start's steps done.
func welcomedConf(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "c-contacts.json"), []byte(`{"welcomed":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(d, "c.json")
}
