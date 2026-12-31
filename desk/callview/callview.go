// Package callview is a call's screen for a look drawn by the system's own
// elements in another language (desk/apple: an iPhone's, an iPad's, a Mac's):
// the model (desk/model.Call: our view and the peer's, each with its caption
// and its menu, the chat, where they stand and how the screen scrolls), what
// is not a number or a string as JSON. Bound with gomobile for a phone; on a
// Mac desk/system calls it.
package callview

import (
	"encoding/json"
	"image"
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
	l := model.LayoutCall(w, h, chatMin, gap, pair, the().PeerFace())
	if the().PeerFace().Chosen { // the peer sends what is shown
		api.SetViewShape(l.Panes[1].W, l.Panes[1].H)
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

// Ring is the call from who at host ringing as its screen shows it (JSON:
// model.Ring); peerGhost: the caller is in ghost mode. Its answer:
// api.Answer.
func Ring(who, host string, peerGhost bool) string {
	return marshal(model.RingOf(who, host, peerGhost))
}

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

// FileAct does act (model.FileAccept, FileDecline, FileCancel) to the
// file of a line: ours (local) or the peer's; false: nothing to do it to.
func FileAct(local bool, act string) bool { return the().FileAct(local, act) }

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
// and ownRound, the place's, until one is chosen. who, here and below: the
// person shown (their avatar's uid), who may have a look of their own; "":
// as everyone, us too.
func FaceRatio(who string, own float64) float64 {
	r, _ := look.FaceOf(who).Shape(own, 0)
	return r
}

func FaceRound(who string, ownRound int) int {
	_, r := look.FaceOf(who).Shape(1, ownRound)
	return r
}

// FaceAll is all of how who is shown, as text: another, and a picture is
// drawn again.
func FaceAll(who string) string { return marshal(look.FaceOf(who)) }

// FaceEdge is the mask of the shape people are shown in ("": none needed, its
// rectangle's round corners alone), as FaceMask takes it (look.Edge.Key).
func FaceEdge(who string) string { return look.FaceOf(who).Edge().Key() }

// FaceNeon is how bright the shape's neon outline is, 0 (none) to 100;
// FaceHue its hue in degrees; FaceMotion how fast it and the edge move, 0
// (still) to 100.
func FaceNeon(who string) int {
	if f := look.FaceOf(who); f.Chosen {
		return f.Neon
	}
	return 0
}

// FaceSplitColour is the part of a light (0: the one moved to the left, 1:
// the one staying, 2: to the right) in colour (0 red, 1 green, 2 blue), 0 to 1.
func FaceSplitColour(who string, light, colour int) float64 {
	return look.SplitColours(look.FaceOf(who).SplitHue)[light][colour]
}

// FaceNoise is how large the points of the blue noise people are shown in,
// their video too, are chosen (0: not in it).
func FaceNoise(who string) int { return look.FaceOf(who).Shine().Noise }

// FaceNoiseDot is how many pixels, each way, a point so large (size:
// FaceNoise) of a picture shown w by h pixels is.
func FaceNoiseDot(w, h, size int) int { return look.NoiseDot(w, h, size) }

// FaceNoised is a picture (RGBA, w by h, a pixel for each point) in blue noise.
func FaceNoised(rgba []byte, w, h int) []byte {
	if w <= 0 || h <= 0 || len(rgba) < w*h*4 {
		return nil
	}
	return look.NoisedBy(&image.RGBA{Pix: rgba, Stride: w * 4, Rect: image.Rect(0, 0, w, h)}, w, h, 1).Pix
}

// FaceSplit is how far apart the picture's colours are, in points.
func FaceSplit(who string) float64 { return float64(look.FaceOf(who).Split) * look.SplitMost / 100 }

func FaceHue(who string) int    { return look.FaceOf(who).Hue }
func FaceMotion(who string) int { return look.FaceOf(who).Motion }

// FaceMask is the mask of edge (FaceEdge) for a picture w by h, its corners
// round of 100 round: white RGBA, premultiplied. at: where its motion is
// (0: still).
func FaceMask(edge string, w, h, round int, at float64) []byte {
	if w <= 0 || h <= 0 {
		return nil
	}
	pix := make([]byte, w*h*4)
	look.EdgeOf(edge).Mask(pix, w, h, round, at)
	return pix
}

// FaceGlow is the neon of edge's form: a picture w by h over the person's,
// margin larger on each side (look.Edge.Glow); it moves as the shape chosen
// does (its Move and Force, as its brightness and hue are the shape's), its
// edge needing no mask ("") too.
func FaceGlow(who, edge string, w, h, margin, round, hue, power int, at float64) []byte {
	if w <= 2*margin || h <= 2*margin {
		return nil
	}
	pix := make([]byte, w*h*4)
	e, chosen := look.EdgeOf(edge), look.FaceOf(who).Edge()
	e.Move, e.Force = chosen.Move, chosen.Force
	e.Glow(pix, w, h, margin, round, hue, power, at)
	return pix
}

// AttachPhoto and AttachFile are the attaching menu's items: a photo or a
// video from the library, a file.
func AttachPhoto() string { return lang.T(lang.ChatAttachPhoto) }
func AttachFile() string  { return lang.T(lang.ChatAttachFile) }

// FormLeave, FormDiscard and FormKeep ask before a form not filled is left
// with what is typed in it (the question, its yes losing it, its no).
func FormLeave() string   { return lang.T(lang.FormLeave) }
func FormDiscard() string { return lang.T(lang.FormDiscard) }
func FormKeep() string    { return lang.T(lang.FormKeep) }

// SettingsAsk is what the system's settings are opened for (the contacts'
// access, once refused, can be given only there), SettingsOpen and
// SettingsCancel its two buttons.
func SettingsAsk() string    { return lang.T(lang.SettingsAsk) }
func SettingsOpen() string   { return lang.T(lang.SettingsOpen) }
func SettingsCancel() string { return lang.T(lang.SettingsCancel) }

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

// StartJoin shows it, as Say starts (a phone's app: after menus.StartMenu;
// the first start's steps over it, its network after them).
func StartJoin() { model.StartJoin(nil) }

// Failure is the heading over why Say cannot go on (a phone's app: its core
// did not start), the error under it.
func Failure() string { return lang.T(lang.Failure) }
