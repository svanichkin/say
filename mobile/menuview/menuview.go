// Package menuview is the choice of the menu's look on a phone: Say's own
// (Say's window, as on a computer: window.Show, say/ui drawing the
// menu and the calls) or the app's native lists; the choice kept, offered
// in the settings («Interface»). Bound with gomobile beside saycore/api.
package menuview

import (
	"encoding/json"
	"github.com/svanichkin/say/menus"
	"os"
	"path/filepath"
	"sync"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/tones"
	sayapi "github.com/svanichkin/saycore/api"
)

// pushRelay is the address of the relay that wakes phones, sealed with
// pushKey into the build (say's cmd/sealpart -relay: part_gen.go, never in
// git; "": no relay).
var pushRelay, pushKey string

// Settings are the phone's for sayapi.Configure: the core's for one
// (sayapi.PhoneSettings), and the relay.
func Settings(dir, contactsDir string) *sayapi.Settings {
	s := sayapi.PhoneSettings(dir, contactsDir)
	s.PushRelay, s.PushKey = pushRelay, pushKey
	return s
}

// Events is what the choice asks of the app: Skin, show the look chosen
// in the settings (classic: Say's own, its window; else the app's native
// lists, hearing the menu); At, the column the native lists show (its
// path, JSON); Navigate, the native lists at a page (its path, JSON). The
// looks change places as on a computer (model.Switch: Say decides where).
type Events interface {
	Skin(classic bool)
	At() string
	Navigate(path string)
}

var (
	mu      sync.Mutex
	ev      Events
	path    string // where the look chosen is kept
	isClass = true
)

// Start readies the choice (after menus.StartMenu): the look chosen read
// from dir (Say's own until the system's is chosen), its choice in the
// settings («Interface», menus.SetLook: Say's menu builds it).
func Start(dir string, events Events) {
	mu.Lock()
	ev = events
	path = filepath.Join(dir, "skin.json")
	isClass = Chosen(dir)
	mu.Unlock()
	menus.SetLook(func() (bool, bool) { return Classic(), true }, setSkin)
	look.KeepFace(filepath.Join(dir, "face.json"))
	menus.SetAppearance(model.FaceItems) // the shape people are shown in: Settings → Внешность
	sayapi.SetGhostColour(look.Self)     // ghost mode's cover in our colour: Say's accent
	menus.SetSounds(&tones.Caller{})     // what the caller hears: Say's ring, its fail sound
}

// Sound plays the menu's sound name (an item's Sound; "open", "back",
// "set"), while the menu's sounds are on.
func Sound(name string) { tones.Menu(name) }

// Chosen reports whether Say's own look is the one kept in dir (none
// kept: the system's is): read before anything starts, so the app shows
// the right look at once.
func Chosen(dir string) bool {
	data, err := os.ReadFile(filepath.Join(dir, "skin.json"))
	if err != nil {
		return false // none chosen: the system's
	}
	var v struct{ Classic bool }
	if json.Unmarshal(data, &v) != nil {
		return false
	}
	return v.Classic
}

// Classic reports whether Say's own look is chosen.
func Classic() bool {
	mu.Lock()
	defer mu.Unlock()
	return isClass
}

// setSkin keeps the look chosen and changes the looks over, as a
// computer does (model.Switch): the other one goes on where this one was.
func setSkin(on bool) {
	mu.Lock()
	isClass = on
	e := ev
	data, _ := json.Marshal(struct{ Classic bool }{on})
	os.WriteFile(path, data, 0o644)
	mu.Unlock()
	if e != nil {
		_ = model.Switch(view(e, !on), view(e, on)) // a phone's looks are always ready: no error
	}
}

// view is a look on a phone as the looks' switch sees it: Say's window
// (sayWindow), or the app's native lists (Events).
func view(e Events, classic bool) model.View {
	if classic {
		at, restore := sayWindow()
		return model.View{
			Snapshot: at,
			Prepare:  func() error { e.Skin(true); return nil },
			Show:     func() {},
			Restore:  restore,
			Release:  func() { sayapi.SetScreen(nil) }, // the calls go to the app's own views (Say's window takes them itself: window.Show)
		}
	}
	return model.View{
		Snapshot: func() *model.Navigation {
			var keys []string
			_ = json.Unmarshal([]byte(e.At()), &keys)
			return &model.Navigation{Path: keys}
		},
		Prepare: func() error { e.Skin(false); return nil },
		Show:    func() {},
		Restore: func(nav model.Navigation) {
			page := model.PageAt(nav)
			if page == nil {
				page = []string{}
			}
			b, _ := json.Marshal(page)
			e.Navigate(string(b))
		},
		Release: func() {},
	}
}
