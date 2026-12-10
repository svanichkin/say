// Package callview is a call's screen for a look drawn by the system's own
// elements in another language (desk/apple: an iPhone's, an iPad's, a Mac's):
// the model (desk/model.Call: our view and the peer's, each with its caption
// and its menu, the chat, where they stand and how the screen scrolls), what
// is not a number or a string as JSON. Bound with gomobile for a phone; on a
// Mac desk/system calls it.
package callview

import (
	"encoding/json"
	"sync"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/saycore/api"
)

// Events is what the screen tells the app: Changed, show it again (a menu
// opened, a switch turned, the chat changed, the line typed).
type Events interface {
	Changed()
}

var (
	mu     sync.Mutex
	call   *model.Call
	layout model.Layout // the last one laid out (Layout): Snap's
)

// Start makes the call's screen (once; later calls change ev).
func Start(ev Events) {
	mu.Lock()
	defer mu.Unlock()
	if call == nil {
		call = model.NewCall()
	}
	call.Changed = ev.Changed
}

func the() *model.Call {
	mu.Lock()
	defer mu.Unlock()
	if call == nil {
		call = model.NewCall()
	}
	return call
}

func marshal(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// The panes (Tap, Menu's "pane").
const (
	None = int(model.None)
	Self = int(model.Self)
	Peer = int(model.Peer)
	Chat = int(model.Chat)
)

type rect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// Layout lays the panes out on a screen w x h (model.LayoutCall: each view
// square, the chat at least chatMin long, gap between them): JSON
// {"panes": [ours, the peer's, the chat's], "across": they stand left to
// right and the screen scrolls sideways, "length": all of them along the
// way they stand, "stops": the scroll's resting offsets, one: no scroll}.
func Layout(w, h, chatMin, gap int, pair bool) string {
	l := model.LayoutCall(w, h, chatMin, gap, pair)
	if look.FaceNow().Chosen { // the peer sends what is shown
		api.SetViewShape(l.Panes[0].W, l.Panes[0].H)
	}
	mu.Lock()
	layout = l
	mu.Unlock()
	var out struct {
		Panes  []rect `json:"panes"`
		Across bool   `json:"across"`
		Length int    `json:"length"`
		Stops  []int  `json:"stops"`
	}
	for _, p := range l.Panes {
		out.Panes = append(out.Panes, rect{p.X, p.Y, p.W, p.H})
	}
	out.Across, out.Length, out.Stops = l.Across, l.Length, l.Stops
	return marshal(out)
}

// Snap is where the scroll comes to rest, dragged from the offset from to
// to (the last Layout's stops).
func Snap(from, to int) int {
	mu.Lock()
	l := layout
	mu.Unlock()
	return l.Snap(from, to)
}

// Tap: a pane tapped (Self, Peer: its menu opens; with a menu open, it
// closes).
func Tap(pane int) { the().Tap(model.Pane(pane)) }

// Menu is the open menu: JSON {"pane": whose view's (None: none open),
// "items": api's Items, "cur": the one chosen}.
func Menu() string {
	p, items, cur := the().Menu()
	return marshal(struct {
		Pane  int `json:"pane"`
		Items any `json:"items"`
		Cur   int `json:"cur"`
	}{int(p), items, cur})
}

// Do does item i of the open menu, which closes; Close closes it.
func Do(i int) { the().Do(i) }
func Close()   { the().Close() }

// Turn turns the switch key where it stands (a sheet's switch, A or V).
func Turn(key string) { the().Turn(key) }

// On reports whether the switch key is on (api's CallMic, CallCamera,
// CallGhost, CallSound, CallVideo).
func On(key string) bool { return the().On(key) }

// Caption is what stands under a view (JSON: model.Caption).
func Caption(peer bool) string { return marshal(the().Caption(peer)) }

// Ping is the route and the time there and back (JSON: model.Ping).
func Ping() string { return marshal(the().Ping()) }

// Who is who the call is with (JSON: api.Peer).
func Who() string { return marshal(the().Peer()) }

// Dialing is where the call being dialled is (JSON: model.Dial; "": none).
func Dialing() string {
	d, ok := the().Dialing()
	if !ok {
		return ""
	}
	return marshal(d)
}

// Messages is the conversation (JSON: an array of model.Line).
func Messages() string { return marshal(the().Messages()) }

// Input is the line being typed; CanSend, whether there is a peer to send
// it to.
func Input() string {
	s, _ := the().Input()
	return s
}

func CanSend() bool {
	_, ok := the().Input()
	return ok
}

// Placeholder is what the empty line reads.
func Placeholder() string { return the().Placeholder() }

// SetInput is the line as typed now; Send sends it.
func SetInput(s string) { the().SetInput(s) }
func Send()             { the().Send() }

// SendFile sends the file at path (the app's copy), its progress and its
// end in the chat; false: no peer, or a file is being sent.
func SendFile(path string) bool { return the().SendFile(path) }

// FaceRatio is the shape people are shown in (Settings → Face shape), the
// width to the height; FaceRound how round its corners are, 0 to 100: own
// and ownRound, the place's, until one is chosen.
func FaceRatio(own float64) float64 {
	r, _ := look.FaceShape(own, 0)
	return r
}

func FaceRound(ownRound int) int {
	_, r := look.FaceShape(1, ownRound)
	return r
}

// AttachPhoto and AttachFile are the attaching menu's items: a photo or a
// video from the library, a file.
func AttachPhoto() string { return lang.T(lang.ChatAttachPhoto) }
func AttachFile() string  { return lang.T(lang.ChatAttachFile) }

// Joining is Say's first screen while it is shown: its node coming into
// the network (JSON: model.Join; "": over, the menu).
func Joining() string {
	j, on := model.JoinNow()
	if !on {
		return ""
	}
	return marshal(j)
}

// JoinSkip ends it: the menu at once.
func JoinSkip() { model.JoinOver() }

// StartJoin shows it, as the node starts (a phone's app: before api.Start).
func StartJoin() { model.StartJoin(nil) }

// Failure is the heading over why Say cannot go on (a phone's app: its core
// did not start), the error under it.
func Failure() string { return lang.T(lang.Failure) }
