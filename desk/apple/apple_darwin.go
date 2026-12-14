//go:build darwin && !ios

// Package apple is the system's look of Say on Apple's devices: its screens
// in SwiftUI (Menu.swift, CallScreen.swift), the same files for an iPhone, an
// iPad (mobile) and a Mac. On a Mac they are a library beside the program
// (libSaySystem.dylib: scripts/apple.sh), opened as Say starts; without it
// there is no such window (Open's false). The screens ask the core by name
// (asked), as on a phone gomobile's functions; what the core tells goes to
// them as events (mac/Bridge.swift).
package apple

/*
#include <stdlib.h>
#include "apple_darwin.h"
*/
import "C"

import (
	"encoding/json"
	"fmt"
	"github.com/svanichkin/say/internal/actions"
	"github.com/svanichkin/say/internal/mediasink"
	"github.com/svanichkin/say/internal/uiprobe"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"unsafe"

	"github.com/svanichkin/say/desk/callview"
	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"
)

// Options is what the program gives the window: the menu's sounds (by name);
// Shown: the window is on the screen, or no more.
type Options struct {
	Sound func(name string)
	Shown func(on bool)
	// Place and SetPlace: Say's window's place, the classic look's (points
	// from its screen's top left, its content's size): this one opens there,
	// and that one follows this one's.
	Place    func() (p model.Place, ok bool)
	SetPlace func(p model.Place)
}

var (
	mu       sync.Mutex
	opts     Options
	menu     *menus.MenuListener
	watching = map[int]*api.Watching{} // our video on the screens (nil: the window is not seen, the camera let go)
	opened   bool
	inCall   bool
	rings    *ring // the call ringing (nil: none)
	edit     model.Navigation
	at       []string // the menu's column the window shows (menu.shown)
	shown    bool     // the window is on the screen
	away     bool     // it is minimized
)

// Library is the file of the screens, in the app's bundle ("": not there).
func library() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return ""
	}
	path := filepath.Join(filepath.Dir(exe), "..", "Frameworks", "libSaySystem.dylib")
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	return path
}

// Available reports whether the screens are there to be opened.
func Available() bool { return library() != "" }

// Open opens the screens' library, once (false: not there, or not to be
// opened).
func Open(o Options) bool {
	mu.Lock()
	defer mu.Unlock()
	opts = o
	if opened {
		return true
	}
	path := library()
	if path == "" {
		return false
	}
	cs := C.CString(path)
	defer C.free(unsafe.Pointer(cs))
	if opened = C.appleOpen(cs) != 0; !opened {
		log.Printf("[desk] the system look's screens: %s", C.GoString(C.appleError()))
	}
	return opened
}

// Window shows Say's window in this look, or hides it.
func Window(on bool) {
	n := C.int(0)
	if on {
		n = 1
	}
	C.appleWindow(n)
}

// At is the keys of the menu's column the window shows (nil: the window is
// not on the screen): the other look goes on from there.
func At() []string {
	mu.Lock()
	defer mu.Unlock()
	if !shown {
		return nil
	}
	return append([]string{}, at...)
}

// Navigation reads the window's editor, independently of the menu bar.
func Navigation() model.Navigation {
	mu.Lock()
	defer mu.Unlock()
	if shown && edit.Editing && slices.Equal(at, edit.Path) {
		nav := edit
		nav.Path = slices.Clone(nav.Path)
		return nav
	}
	return model.Navigation{Path: slices.Clone(at)}
}

// PageOf is keys (a column's, from the first) as the window shows them on
// a Mac: a tab, its part at the left (a page of its own there, one shown
// in place too: Settings' Contacts, Interface), then the columns opened
// from it, but those shown in their place.
func PageOf(keys []string) []string {
	page := menus.InPlaceOf(keys)
	if len(page) < 2 && len(keys) >= 2 {
		page = keys[:2]
	}
	return page
}

// Restore delivers the edit after navigation, once the native column exists.
// A tab or a part chosen (not opened) in Say's window is the page here:
// the window shows what is chosen at the left.
func Restore(nav model.Navigation) {
	path := nav.Path
	if !nav.Editing && len(path) < 2 && nav.Selected != "" && menus.Opens(path, nav.Selected) {
		path = append(slices.Clone(path), nav.Selected)
	}
	Go(PageOf(path))
	if nav.Editing {
		keys := append(slices.Clone(nav.Path), nav.Selected)
		tell("menu.resume", nil, keys, nav.Text, nav.Cursor)
	}
}

// Go shows the menu's column at keys in the window (where the other look
// was left).
func Go(keys []string) {
	b, _ := json.Marshal(append([]string{}, keys...))
	events{}.Navigate(string(b))
}

// Dialling: a call dialled elsewhere (the tray's menu) is shown in the window,
// its menu the one that hears how it goes.
func Dialling() {
	Window(true)
	use()
	events{}.Show(false)
}

// Call: a call began, or is over.
func Call(on bool) {
	mu.Lock()
	inCall = on
	open := opened
	mu.Unlock()
	if open {
		tell("call.on", nil, on)
	}
}

// ring is a call coming in as the screens show it: who (the call's peer as
// callview's), the heading and the three answers' words.
type ring struct {
	Who      api.Peer `json:"who"`
	Head     string   `json:"head"`
	Accept   string   `json:"accept"`
	Ghost    string   `json:"ghost"`
	Decline  string   `json:"decline"`
	answered bool
}

// Ringing: a call from who (a name) at host rings: the system's notification
// with its three answers, and the window's screen of them (none chosen
// first: ghostFirst is the menu's).
func Ringing(who, host string, peerGhost, _ bool) {
	peer := api.Peer{Name: who, Host: host}
	if a, err := api.TheApp(); err == nil {
		_, label, person := a.PersonAt(host)
		peer.Label, peer.Avatar = label, api.AvatarOf(person)
	}
	r := &ring{Who: peer,
		Head: lang.T(lang.IncomingCall), Accept: lang.T(lang.AnswerPlain), Ghost: lang.T(lang.AnswerGhost),
		Decline: lang.T(lang.Decline)}
	if peerGhost {
		r.Head, r.Ghost = lang.T(lang.IncomingGhost), lang.T(lang.AnswerGhostToo)
	}
	mu.Lock()
	rings = r
	mu.Unlock()
	tell("ring.on", nil)
}

// RingingOver: the call is answered, declined, or its caller gone.
func RingingOver() {
	mu.Lock()
	was := rings != nil
	rings = nil
	mu.Unlock()
	if was {
		tell("ring.off", nil)
	}
}

// answerRing gives the user's choice to the call ringing, once: a second would
// be an answer to the next call (api.Answer's, given early).
func answerRing(yes, ghost bool) {
	mu.Lock()
	give := rings != nil && !rings.answered
	if give {
		rings.answered = true
	}
	mu.Unlock()
	if give {
		model.Answer(yes, ghost)
	}
}

// video is a call's pictures, to the screens.
type video struct{}

func (video) Frame(w, h int, rgba []byte) { tell("video.peer", rgba, w, h) }
func (video) Self(w, h int, rgba []byte)  { tell("video.self", rgba, w, h) }
func (video) Gone(peer bool)              { tell("video.gone", nil, peer) }

// tell sends the screens an event.
func tell(name string, bytes []byte, args ...any) {
	if args == nil {
		args = []any{}
	}
	js, err := json.Marshal(args)
	if err != nil {
		return
	}
	cn, ca := C.CString(name), C.CString(string(js))
	defer C.free(unsafe.Pointer(cn))
	defer C.free(unsafe.Pointer(ca))
	var p unsafe.Pointer
	if len(bytes) > 0 {
		p = C.CBytes(bytes) // theirs to free
	}
	C.appleEvent(cn, ca, p, C.long(len(bytes)))
}

// events is the core's menu telling the screens.
type events struct{}

func (events) Changed()               { tell("menu.changed", nil) }
func (events) Navigate(path string)   { tell("menu.navigate", nil, path) }
func (events) Flash(key, text string) { tell("menu.flash", nil, key, text) }
func (events) Blink(key string)       { tell("menu.blink", nil, key) }
func (events) Dialled()               { tell("menu.dialled", nil) }
func (events) Show(on bool)           { tell("menu.show", nil, on) }

type callEvents struct{}

func (callEvents) Changed() { tell("call.changed", nil) }

// frames is a video watched by the screens.
type frames int

func (id frames) Frame(w, h int, rgba []byte) { tell("frame", rgba, int(id), w, h) }

// watchOwn has our video watched for the screens that show it (on), or not
// while the window is not seen: the screens in it do not know they are not.
func watchOwn(on bool) {
	mu.Lock()
	var begin []int
	for id, w := range watching {
		if on && w == nil {
			begin = append(begin, id)
		} else if !on && w != nil {
			watching[id] = nil
			go stopOwn(w) // a frame being told waits for the screens, they for this
		}
	}
	mu.Unlock()
	for _, id := range begin {
		w := api.WatchOwn(frames(id))
		uiprobe.PreviewStart.Inc()
		mu.Lock()
		if was, ok := watching[id]; ok && was == nil && shown && !away {
			watching[id], w = w, nil
		}
		mu.Unlock()
		if w != nil { // gone meanwhile
			go stopOwn(w)
		}
	}
}

func stopOwn(w *api.Watching) {
	w.Stop()
	uiprobe.PreviewStop.Inc()
}

func options() Options {
	mu.Lock()
	defer mu.Unlock()
	return opts
}

// use: the user acts in the window: the menu's answers come to it.
func use() {
	mu.Lock()
	l := menu
	mu.Unlock()
	if l != nil {
		l.Use()
	}
}

// arguments are a question's, in order.
type arguments []json.RawMessage

func (a arguments) text(i int) (s string) { a.get(i, &s); return }
func (a arguments) int(i int) (n int)     { a.get(i, &n); return }
func (a arguments) on(i int) (b bool)     { a.get(i, &b); return }
func (a arguments) num(i int) (f float64) { a.get(i, &f); return }
func (a arguments) get(i int, v any) {
	if i < len(a) {
		_ = json.Unmarshal(a[i], v)
	}
}

// answer is what a question gets: a value, bytes, an error.
type answer struct {
	value any
	bytes []byte
	err   error
}

func value(v any) answer              { return answer{value: v} }
func fails(err error) answer          { return answer{err: err} }
func does(f func()) answer            { f(); return answer{} }
func text(s string, err error) answer { return answer{value: s, err: err} }

// acts is an answer to what the user did in the window's menu.
func acts(f func() error) answer { use(); return fails(f()) }

// asked are the questions the screens ask (mac/Bridge.swift), by name.
var asked map[string]func(a arguments) answer

func init() {
	asked = map[string]func(a arguments) answer{
		"surface.input":   surfaceInput,
		"surface.tick":    surfaceTick,
		"api.WayVoice":    func(arguments) answer { return value(api.WayVoice) },
		"api.WayVideo":    func(arguments) answer { return value(api.WayVideo) },
		"api.VideoWidth":  func(arguments) answer { return value(api.VideoWidth) },
		"api.VideoHeight": func(arguments) answer { return value(api.VideoHeight) },
		"api.CallMic":     func(arguments) answer { return value(api.CallMic) },
		"api.CallCamera":  func(arguments) answer { return value(api.CallCamera) },
		"api.CallGhost":   func(arguments) answer { return value(api.CallGhost) },
		"api.CallHangUp":  func(arguments) answer { return value(api.CallHangUp) },
		"api.CallSound":   func(arguments) answer { return value(api.CallSound) },
		"api.CallVideo":   func(arguments) answer { return value(api.CallVideo) },

		"menus.Menu":      func(a arguments) answer { return text(menus.Menu(a.text(0))) },
		"menus.MenuEnter": func(a arguments) answer { return acts(func() error { return menus.MenuEnter(a.text(0)) }) },
		"menus.MenuDo":    func(a arguments) answer { return acts(func() error { return menus.MenuDo(a.text(0)) }) },
		"menus.MenuSet":   func(a arguments) answer { return acts(func() error { return menus.MenuSet(a.text(0), a.text(1)) }) },
		"menus.MenuHover": func(a arguments) answer { return acts(func() error { return menus.MenuHover(a.text(0)) }) },
		"menus.MenuLeave": func(a arguments) answer { return acts(func() error { return menus.MenuLeave(a.text(0)) }) },
		"menus.MenuShare": func(a arguments) answer { use(); return text(menus.MenuShare(a.text(0))) },
		"menus.OpenURL":   func(a arguments) answer { use(); return text(menus.OpenURL(a.text(0))) },
		"menus.OpenCard":  func(a arguments) answer { return acts(func() error { return menus.OpenCard(a.text(0)) }) },
		"api.CallAddress": func(a arguments) answer {
			return acts(func() error { return actions.Current().DialAddress(a.text(0), a.int(1), a.on(2)) })
		},
		"menus.Connected":     func(arguments) answer { return value(menus.Connected()) },
		"menus.ConnectedText": func(arguments) answer { return value(menus.ConnectedText()) },
		"menus.GhostMode":     func(arguments) answer { return value(menus.GhostMode()) },
		"api.HangUp":          func(arguments) answer { return does(actions.Current().HangUp) },
		"menus.Photo":         func(a arguments) answer { return answer{bytes: menus.Photo(a.text(0), a.text(1))} },
		"api.Noise":           func(a arguments) answer { return answer{bytes: api.Noise(a.int(0), a.int(1))} },

		"menu.listen": func(arguments) answer {
			l := menus.ListenMenu(events{})
			mu.Lock()
			old := menu
			menu = l
			mu.Unlock()
			if old != nil {
				old.Stop()
			}
			return answer{}
		},
		"menu.stop": func(arguments) answer {
			mu.Lock()
			l := menu
			menu = nil
			mu.Unlock()
			if l != nil {
				l.Stop()
			}
			return answer{}
		},
		"menu.edit": func(a arguments) answer {
			var keys []string
			a.get(0, &keys)
			if len(keys) == 0 {
				return answer{}
			}
			path, key := keys[:len(keys)-1], keys[len(keys)-1]
			mu.Lock()
			defer mu.Unlock()
			if !a.on(1) {
				if edit.Selected == key && slices.Equal(edit.Path, path) {
					edit = model.Navigation{}
				}
			} else if shown {
				edit = model.Navigation{Path: path, Selected: key, Editing: true, Text: a.text(2), Cursor: a.int(3), Dirty: a.on(4)}
			}
			return answer{}
		},
		"menu.shown": func(a arguments) answer {
			var keys []string
			_ = json.Unmarshal([]byte(a.text(0)), &keys)
			mu.Lock()
			l := menu
			at = keys
			mu.Unlock()
			if l == nil {
				return answer{}
			}
			return fails(l.Shown(a.text(0)))
		},
		"watch.own": func(a arguments) answer {
			mu.Lock()
			watching[a.int(0)] = nil
			on := shown && !away
			mu.Unlock()
			watchOwn(on)
			return answer{}
		},
		"watch.stop": func(a arguments) answer {
			mu.Lock()
			w := watching[a.int(0)]
			delete(watching, a.int(0))
			mu.Unlock()
			if w != nil {
				go stopOwn(w) // a frame being told waits for the screens, they for this
			}
			return answer{}
		},
		"window.away": func(a arguments) answer { // minimized, or back
			mu.Lock()
			away = a.on(0)
			on := shown && !away
			mu.Unlock()
			watchOwn(on)
			return answer{}
		},
		"window.place": func(a arguments) answer {
			if f := options().Place; f != nil {
				if p, ok := f(); ok {
					return value([]int{p.X, p.Y, p.W, p.H})
				}
			}
			return answer{}
		},
		"window.placed": func(a arguments) answer {
			if f := options().SetPlace; f != nil {
				f(model.Place{X: a.int(0), Y: a.int(1), W: a.int(2), H: a.int(3)})
			}
			return answer{}
		},
		"window.shown": func(a arguments) answer {
			mu.Lock()
			shown, away = a.on(0), false
			if !shown {
				edit = model.Navigation{}
			}
			mu.Unlock()
			watchOwn(a.on(0))
			if a.on(0) {
				use()
				mediasink.SetVideo(video{})
			} else {
				mediasink.SetVideo(nil)
			}
			if f := options().Shown; f != nil {
				f(a.on(0))
			}
			return answer{}
		},
		"ring.now": func(arguments) answer {
			mu.Lock()
			defer mu.Unlock()
			if rings == nil || rings.answered {
				return value("")
			}
			b, _ := json.Marshal(rings)
			return value(string(b))
		},
		"ring.answer": func(a arguments) answer { answerRing(a.on(0), a.on(1)); return answer{} },
		"call.on": func(arguments) answer {
			mu.Lock()
			defer mu.Unlock()
			return value(inCall)
		},
		"menuview.Sound": func(a arguments) answer {
			if f := options().Sound; f != nil {
				f(a.text(0))
			}
			return answer{}
		},

		"callview.Self":  func(arguments) answer { return value(callview.Self) },
		"callview.Peer":  func(arguments) answer { return value(callview.Peer) },
		"callview.Start": func(arguments) answer { callview.Start(callEvents{}); return answer{} },
		"callview.Layout": func(a arguments) answer {
			return value(callview.Layout(a.int(0), a.int(1), a.int(2), a.int(3), a.on(4)))
		},
		"callview.Snap":            func(a arguments) answer { return value(callview.Snap(a.int(0), a.int(1))) },
		"callview.Turn":            func(a arguments) answer { callview.Turn(a.text(0)); return answer{} },
		"callview.On":              func(a arguments) answer { return value(callview.On(a.text(0))) },
		"callview.Caption":         func(a arguments) answer { return value(callview.Caption(a.on(0))) },
		"callview.Ping":            func(arguments) answer { return value(callview.Ping()) },
		"callview.Who":             func(arguments) answer { return value(callview.Who()) },
		"callview.Dialing":         func(arguments) answer { return value(callview.Dialing()) },
		"callview.Joining":         func(arguments) answer { return value(callview.Joining()) },
		"callview.JoinSkip":        func(arguments) answer { return does(callview.JoinSkip) },
		"callview.Messages":        func(arguments) answer { return value(callview.Messages()) },
		"callview.Input":           func(arguments) answer { return value(callview.Input()) },
		"callview.CanSend":         func(arguments) answer { return value(callview.CanSend()) },
		"callview.Placeholder":     func(arguments) answer { return value(callview.Placeholder()) },
		"callview.SetInput":        func(a arguments) answer { callview.SetInput(a.text(0)); return answer{} },
		"callview.Send":            func(arguments) answer { return does(callview.Send) },
		"callview.SendFile":        func(a arguments) answer { return value(callview.SendFile(a.text(0))) },
		"callview.FaceRatio":       func(a arguments) answer { return value(callview.FaceRatio(a.num(0))) },
		"callview.FaceRound":       func(a arguments) answer { return value(callview.FaceRound(a.int(0))) },
		"callview.FaceEdge":        func(arguments) answer { return value(callview.FaceEdge()) },
		"callview.FaceNeon":        func(arguments) answer { return value(callview.FaceNeon()) },
		"callview.FaceSplitColour": func(a arguments) answer { return value(callview.FaceSplitColour(a.int(0), a.int(1))) },
		"callview.FaceSplit":       func(arguments) answer { return value(callview.FaceSplit()) },
		"callview.FaceHue":         func(arguments) answer { return value(callview.FaceHue()) },
		"callview.FaceMotion":      func(arguments) answer { return value(callview.FaceMotion()) },
		"callview.FaceMask": func(a arguments) answer {
			return answer{bytes: callview.FaceMask(a.text(0), a.int(1), a.int(2), a.int(3), a.num(4))}
		},
		"callview.FaceGlow": func(a arguments) answer {
			return answer{bytes: callview.FaceGlow(a.text(0), a.int(1), a.int(2), a.int(3), a.int(4), a.int(5), a.int(6), a.num(7))}
		},
		"callview.AttachPhoto": func(arguments) answer { return value(callview.AttachPhoto()) },
		"callview.AttachFile":  func(arguments) answer { return value(callview.AttachFile()) },
	}
}

// ask is the answer to the question name with its arguments (a JSON array):
// {"v": its value, "e": its error}, and its bytes.
func ask(name, args string) (js string, bytes []byte) {
	var out struct {
		V any    `json:"v,omitempty"`
		E string `json:"e,omitempty"`
	}
	var a arguments
	f := asked[name]
	if err := json.Unmarshal([]byte(args), &a); err != nil || f == nil {
		out.E = fmt.Sprintf("say: %s(%s)", name, args)
	} else {
		r := f(a)
		out.V = r.value
		if r.err != nil {
			out.E = r.err.Error()
		}
		bytes = r.bytes
	}
	b, err := json.Marshal(out)
	if err != nil {
		return `{"e":"say: not JSON"}`, nil
	}
	return string(b), bytes
}

//export appleCall
func appleCall(name, args *C.char, bytes *unsafe.Pointer, n *C.long) *C.char {
	js, b := ask(C.GoString(name), C.GoString(args))
	if len(b) > 0 {
		*bytes, *n = C.CBytes(b), C.long(len(b))
	}
	return C.CString(js)
}
