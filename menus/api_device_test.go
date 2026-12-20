package menus

import (
	"encoding/json"
	"github.com/svanichkin/saycore/api"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A new person's form: each device a label and an address in the form,
// one pair empty at the end; an address typed in it, another pair comes;
// erased, its pair goes.
func TestNewPersonPairs(t *testing.T) {
	startMenu(t, t.TempDir())
	l := ListenMenu(&menuEvents{})
	defer l.Stop()
	form := `["contacts","+"]`
	MenuEnter(`["contacts"]`)
	MenuEnter(form)
	l.Shown(form)
	keys := func() string {
		js, _ := Menu(form)
		var col []Item
		json.Unmarshal([]byte(js), &col)
		var ks []string
		for _, it := range col {
			ks = append(ks, it.Key)
		}
		return strings.Join(ks, " ")
	}
	wait := func(want string) {
		t.Helper()
		for end := time.Now().Add(time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if keys() == want {
				return
			}
		}
		t.Fatalf("the form: %s, not %s", keys(), want)
	}
	wait("photo given family middle nick label:0 addr:0 < x")
	MenuSet(`["contacts","+","label:0"]`, "home")
	MenuSet(`["contacts","+","addr:0"]`, "[201::5]")
	wait("photo given family middle nick label:0 addr:0 label:1 addr:1 < x")
	MenuSet(`["contacts","+","addr:1"]`, "[201::6]")
	wait("photo given family middle nick label:0 addr:0 label:1 addr:1 label:2 addr:2 < x")
	MenuSet(`["contacts","+","addr:0"]`, "") // erased: its pair goes
	wait("photo given family middle nick label:0 addr:0 label:1 addr:1 < x")
	if c := items(t, form); c["addr:0"].Field.Value != "201::6" {
		t.Fatalf("the first pair now: %q", c["addr:0"].Field.Value)
	}
	MenuLeave(form)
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
