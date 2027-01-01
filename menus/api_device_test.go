package menus

import (
	"github.com/svanichkin/saycore/api"
	"path/filepath"
	"testing"
)

func TestNoManualAddresses(t *testing.T) {
	dir := t.TempDir()
	writeCard(t, filepath.Join(dir, "bob.vcf"), "BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nFN:Bob\nitem1.URL:say:[201::1]\nEND:VCARD\n")
	startMenu(t, dir)
	for _, path := range []string{`["contacts"]`, `["contacts","p:BOB"]`} {
		if _, ok := items(t, path)["+"]; ok {
			t.Fatalf("manual addition at %s", path)
		}
	}
	for _, path := range []string{`["contacts","+","addr:0"]`, `["contacts","p:BOB","+","addr"]`, `["contacts","p:BOB","dev:0","addr"]`} {
		if MenuSet(path, "201::9") == nil {
			t.Fatalf("accepted manual address at %s", path)
		}
	}
}

// startMenu makes the menu anew, its cards in dir.
func startMenu(t *testing.T, dir string) {
	t.Helper()
	if err := api.Configure(&api.Settings{AudioCodec: "opus", Menu: filepath.Join(t.TempDir(), "c.json"), Contacts: dir, Port: 7777}); err != nil {
		t.Fatal(err)
	}
	if err := StartMenu(); err != nil {
		t.Fatal(err)
	}
	if a, err := theMenu(); err == nil {
		a.Store().Welcome() // the first start's steps done
	}
}
