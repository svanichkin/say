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
	"github.com/svanichkin/say/desk/pageview"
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
	watching = map[int]*api.Watching{} // our video on the screens (nil: the window is not seen, the camera let go)
	opened   bool
	inCall   bool
	rings    *ring            // the call ringing (nil: none)
	edit     model.Navigation // the field typed in on the window's page (menu.edit)
	shown    bool             // the window is on the screen
	away     bool             // it is minimized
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

// Navigation is where the window is (its model's way: desk/pageview), the
// field typed in with what is typed in it, independently of the menu bar.
func Navigation() model.Navigation {
	mu.Lock()
	on, nav := shown, edit
	mu.Unlock()
	if on && nav.Editing {
		nav.Path = slices.Clone(nav.Path)
		return nav
	}
	return pageview.Navigation()
}

// Restore shows where the other look left the menu, and the field typed in
// there with what was typed, once the window's page has it.
func Restore(nav model.Navigation) {
	pageview.Restore(nav)
	tell("page.changed", nil)
	if nav.Editing {
		keys := append(slices.Clone(nav.Path), nav.Selected)
		tell("menu.resume", nil, keys, nav.Text, nav.Cursor)
	}
}

// Dialling: a call dialled elsewhere (the tray's menu) is shown in the window,
// its menu the one that hears how it goes.
func Dialling() {
	Window(true)
	use()
	tell("page.show", nil, false)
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

// ring is a call coming in as the screens show it (model.Ring), and
// whether it was answered.
type ring struct {
	model.Ring
	answered bool
}

// Ringing: a call from who (a name) at host rings: the system's notification
// with its three answers, and the window's screen of them (none chosen
// first: ghostFirst is the menu's).
func Ringing(who, host string, peerGhost, _ bool) {
	r := &ring{Ring: model.RingOf(who, host, peerGhost)}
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

// pageEvents is the window's menu (desk/pageview) telling the screens;
// its sounds the program's.
type pageEvents struct{}

func (pageEvents) Changed()          { tell("page.changed", nil) }
func (pageEvents) Show(on bool)      { tell("page.show", nil, on) }
func (pageEvents) Share(what string) { tell("page.share", nil, what) }
func (pageEvents) ChooseFile(kind string) {
	tell("page.choose", nil, kind)
}
func (pageEvents) Ask(question string) { tell("page.ask", nil, question) }
func (pageEvents) Sound(name string) {
	if f := options().Sound; f != nil {
		f(name)
	}
}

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
func use() { pageview.Use() }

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

		"menus.OpenURL":  func(a arguments) answer { use(); return text(menus.OpenURL(a.text(0))) },
		"menus.OpenCard": func(a arguments) answer { return acts(func() error { return menus.OpenCard(a.text(0)) }) },
		"api.CallAddress": func(a arguments) answer {
			return acts(func() error { return actions.Current().DialAddress(a.text(0), a.int(1), a.on(2)) })
		},
		"menus.BeginPreview":  func(a arguments) answer { menus.BeginPreview(a.text(0)); return answer{} },
		"menus.CancelPreview": func(a arguments) answer { menus.CancelPreview(a.text(0)); return answer{} },
		"menus.SetServiceShortcut": func(a arguments) answer {
			return value(menus.SetServiceShortcut(a.text(0), a.on(1)))
		},
		"menus.ServiceQuery": func(a arguments) answer {
			return value(menus.ServiceQuery(a.text(0), a.text(1), a.text(2)))
		},
		"menus.ServiceDocument": func(a arguments) answer {
			return value(menus.ServiceDocument(a.text(0), a.text(1), a.text(2), a.text(3)))
		},
		"menus.ServiceLookupEnabled": func(arguments) answer { return value(menus.ServiceLookupEnabled()) },
		"menus.ServiceLookupName":    func(arguments) answer { return value(menus.ServiceLookupName()) },
		"menus.ServiceLookupNotice":  func(arguments) answer { return value(menus.ServiceLookupNotice()) },
		"menus.CanLookupService":     func(a arguments) answer { return value(menus.CanLookupService(a.text(0))) },
		"menus.GhostMode":            func(arguments) answer { return value(menus.GhostMode()) },
		"menus.Walled":               func(arguments) answer { return value(menus.Walled()) },
		"api.HangUp":                 func(arguments) answer { return does(actions.Current().HangUp) },
		"menus.PairingHint":          func(arguments) answer { return value(menus.PairingHint()) },
		"menus.PairingCameraError":   func(arguments) answer { return value(menus.PairingCameraError()) },
		"menus.PairingCode":          func(a arguments) answer { return value(menus.PairingCode(a.text(0))) },
		"menus.Photo":                func(a arguments) answer { return answer{bytes: menus.Photo(a.text(0), a.text(1))} },
		"api.Noise":                  func(a arguments) answer { return answer{bytes: api.Noise(a.int(0), a.int(1))} },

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
		"callview.Snap":        func(a arguments) answer { return value(callview.Snap(a.int(0), a.int(1))) },
		"callview.Turn":        func(a arguments) answer { callview.Turn(a.text(0)); return answer{} },
		"callview.On":          func(a arguments) answer { return value(callview.On(a.text(0))) },
		"callview.Caption":     func(a arguments) answer { return value(callview.Caption(a.on(0))) },
		"callview.Ping":        func(arguments) answer { return value(callview.Ping()) },
		"callview.Who":         func(arguments) answer { return value(callview.Who()) },
		"callview.Dialing":     func(arguments) answer { return value(callview.Dialing()) },
		"callview.Joining":     func(arguments) answer { return value(callview.Joining()) },
		"callview.JoinSkip":    func(arguments) answer { return does(callview.JoinSkip) },
		"callview.Messages":    func(arguments) answer { return value(callview.Messages()) },
		"callview.FileAct":     func(a arguments) answer { return value(callview.FileAct(a.on(0), a.text(1))) },
		"callview.Input":       func(arguments) answer { return value(callview.Input()) },
		"callview.CanSend":     func(arguments) answer { return value(callview.CanSend()) },
		"callview.Placeholder": func(arguments) answer { return value(callview.Placeholder()) },
		"callview.SetInput":    func(a arguments) answer { callview.SetInput(a.text(0)); return answer{} },
		"pageview.Start":       func(arguments) answer { pageview.Start(pageEvents{}); return answer{} },
		"pageview.Stop":        func(arguments) answer { return does(pageview.Stop) },
		"pageview.Screen":      func(a arguments) answer { return value(pageview.Screen(a.int(0))) },
		"pageview.Tab":         func(a arguments) answer { pageview.Tab(a.text(0)); return answer{} },
		"pageview.Part":        func(a arguments) answer { pageview.Part(a.text(0)); return answer{} },
		"pageview.PartAbout":   func(a arguments) answer { pageview.PartAbout(a.text(0)); return answer{} },
		"pageview.Back":        func(arguments) answer { return does(pageview.Back) },
		"pageview.Plus":        func(arguments) answer { return does(pageview.Plus) },
		"pageview.Invitation":  func(a arguments) answer { return value(pageview.Invitation(a.text(0), a.text(1), a.text(2))) },
		"pageview.Press":       func(a arguments) answer { pageview.Press(a.text(0), a.int(1)); return answer{} },
		"pageview.Further":     func(a arguments) answer { pageview.Further(a.text(0), a.int(1)); return answer{} },
		"pageview.Choose":      func(a arguments) answer { pageview.Choose(a.text(0), a.int(1), a.int(2)); return answer{} },
		"pageview.EditChoice":  func(a arguments) answer { pageview.EditChoice(a.text(0), a.int(1)); return answer{} },
		"pageview.Confirm":     func(a arguments) answer { pageview.Confirm(a.text(0), a.int(1)); return answer{} },
		"pageview.ConfirmMore": func(a arguments) answer { pageview.ConfirmMore(a.text(0), a.int(1), a.int(2)); return answer{} },
		"pageview.More":        func(a arguments) answer { pageview.More(a.text(0), a.int(1), a.int(2)); return answer{} },
		"pageview.SetField":    func(a arguments) answer { pageview.SetField(a.text(0), a.text(1), a.on(2)); return answer{} },
		"pageview.Typing":      func(a arguments) answer { pageview.Typing(a.text(0), a.text(1)); return answer{} },
		"pageview.Chosen":      func(a arguments) answer { pageview.Chosen(a.text(0)); return answer{} },
		"pageview.Answer":      func(a arguments) answer { pageview.Answer(a.on(0)); return answer{} },
		"pageview.At":          func(arguments) answer { return value(pageview.At()) },
		"pageview.GoTo":        func(a arguments) answer { pageview.GoTo(a.text(0)); return answer{} },

		"callview.Send":            func(arguments) answer { return does(callview.Send) },
		"callview.SendFile":        func(a arguments) answer { return value(callview.SendFile(a.text(0))) },
		"callview.FaceRatio":       func(a arguments) answer { return value(callview.FaceRatio(a.text(0), a.num(1))) },
		"callview.FaceRound":       func(a arguments) answer { return value(callview.FaceRound(a.text(0), a.int(1))) },
		"callview.FaceAll":         func(a arguments) answer { return value(callview.FaceAll(a.text(0))) },
		"callview.FaceEdge":        func(a arguments) answer { return value(callview.FaceEdge(a.text(0))) },
		"callview.FaceNeon":        func(a arguments) answer { return value(callview.FaceNeon(a.text(0))) },
		"callview.FaceSplitColour": func(a arguments) answer { return value(callview.FaceSplitColour(a.text(0), a.int(1), a.int(2))) },
		"callview.FaceNoise":       func(a arguments) answer { return value(callview.FaceNoise(a.text(0))) },
		"callview.FaceNoiseDot":    func(a arguments) answer { return value(callview.FaceNoiseDot(a.int(0), a.int(1), a.int(2))) },
		"callview.FaceNoised": func(a arguments) answer { // the picture where it lies: too large for the arguments
			w, h := a.int(1), a.int(2)
			if w <= 0 || h <= 0 {
				return answer{}
			}
			return answer{bytes: callview.FaceNoised(C.GoBytes(C.appleAt(C.longlong(a.int(0))), C.int(w*h*4)), w, h)}
		},
		"callview.FaceSplit":  func(a arguments) answer { return value(callview.FaceSplit(a.text(0))) },
		"callview.FaceHue":    func(a arguments) answer { return value(callview.FaceHue(a.text(0))) },
		"callview.FaceMotion": func(a arguments) answer { return value(callview.FaceMotion(a.text(0))) },
		"callview.FaceMask": func(a arguments) answer {
			return answer{bytes: callview.FaceMask(a.text(0), a.int(1), a.int(2), a.int(3), a.num(4))}
		},
		"callview.FaceGlow": func(a arguments) answer {
			return answer{bytes: callview.FaceGlow(a.text(0), a.text(1), a.int(2), a.int(3), a.int(4), a.int(5), a.int(6), a.int(7), a.num(8))}
		},
		"callview.AttachPhoto":    func(arguments) answer { return value(callview.AttachPhoto()) },
		"callview.AttachFile":     func(arguments) answer { return value(callview.AttachFile()) },
		"callview.FormLeave":      func(arguments) answer { return value(callview.FormLeave()) },
		"callview.FormDiscard":    func(arguments) answer { return value(callview.FormDiscard()) },
		"callview.FormKeep":       func(arguments) answer { return value(callview.FormKeep()) },
		"callview.SettingsAsk":    func(arguments) answer { return value(callview.SettingsAsk()) },
		"callview.SettingsOpen":   func(arguments) answer { return value(callview.SettingsOpen()) },
		"callview.SettingsCancel": func(arguments) answer { return value(callview.SettingsCancel()) },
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
