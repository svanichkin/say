//go:build darwin && !ios

// Package system is the desk's system skin: the system's own elements over
// the windows' models (desk/model). On macOS the tray is a panel under
// Say's icon, its column drawn by AppKit: a menu's
// material and font, its highlight, real text fields.
package system

import (
	"bytes"
	"encoding/json"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/say/photo"
	"image"
	"image/png"
	"strconv"
	"sync"

	"github.com/svanichkin/say/desk/mac"
	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/desk/tray"
	"github.com/svanichkin/saycore/api"
)

// NewTray is the system skin's tray of m.
func NewTray(m *model.Menu) *tray.Tray { return tray.New(m, view{}) }

type view struct{}

// worn is what the shape people are shown in puts on a picture: the mask of
// its edge (look.Edge.Key), how far apart its colours are (points) and which
// (look.SplitColours' hue), whether it is in blue noise, its neon outline and that's hue.
type worn struct {
	Edge     string  `json:"edge,omitempty"`
	Split    float64 `json:"split,omitempty"`
	SplitHue int     `json:"splitHue,omitempty"`
	Noise    int     `json:"noise,omitempty"`
	Neon     int     `json:"neon,omitempty"`
	Hue      int     `json:"hue,omitempty"`
}

func wornBy(f look.Face) worn {
	return worn{Edge: f.Edge().Key(), Split: float64(f.Split) * look.SplitMost / 100, SplitHue: f.SplitHue, Noise: f.Shine().Noise, Neon: f.Neon, Hue: f.Hue}
}

// row is an item as the native list takes it: its text, its mark and the
// mark's colour ("green", "red" or none), text red (closes, deletes) or
// green (adds), can be chosen, a field (its value, its placeholder), gone
// (blinking), a line above it and centred (the items under it: +, −,
// <, x).
type row struct {
	worn
	Text        string `json:"t"`
	Mark        string `json:"m,omitempty"`
	MarkColour  string `json:"mc,omitempty"`
	Colour      string `json:"c,omitempty"`
	On          bool   `json:"on"`
	Field       bool   `json:"f,omitempty"`
	Value       string `json:"v,omitempty"`
	Placeholder string `json:"ph,omitempty"`
	Gone        bool   `json:"g,omitempty"`
	Line        bool   `json:"l,omitempty"`
	Centre      bool   `json:"ctr,omitempty"`
	// A square thumbnail or a standalone picture (Ratio, Round and Edge).
	// PhotoKey identifies the PNG. Without a photo, show Initials.
	Photo    []byte  `json:"av,omitempty"`
	PhotoKey string  `json:"ak,omitempty"`
	Initials string  `json:"in,omitempty"`
	Ratio    float64 `json:"ra,omitempty"`
	Round    int     `json:"rd,omitempty"`
	Icon     string  `json:"ic,omitempty"`  // "phone", "video", "ghost": a call's icon at the row's right
	Arrow    bool    `json:"ar,omitempty"`  // it opens a column of its own: > at the right
	Picture  bool    `json:"pic,omitempty"` // the row is the person's picture alone, the column's width
	// A slider (model.Slides): its name in Text, the system's slider for
	// Value (from 0 to Max, Step at a time), the number and Suffix at the
	// right; moved, it tells as a field does (deskField).
	Slide  bool   `json:"sl,omitempty"`
	Max    int    `json:"sm,omitempty"`
	Step   int    `json:"ss,omitempty"`
	Suffix string `json:"su,omitempty"`
}

// Small avatars are square and fill the row height (deskRowH).
// A standalone picture keeps the user’s face settings.
const (
	avatarPt  = 22
	picturePt = 240
)

type column struct {
	worn
	Rows  []row `json:"rows"`
	Cur   int   `json:"cur"`
	Video bool  `json:"video,omitempty"` // our video over the rows
	// its width to its height, how round its corners are (-1: the panel's own)
	Ratio float64 `json:"ra,omitempty"`
	Round int     `json:"rd"`
}

// videoWidth is how wide our video goes to AppKit at most, in pixels: the
// panel's width at 2x.
const videoWidth = 520

func (view) Show(m *model.Menu, scale, room float64, place bool) {
	cs := m.Columns()
	at := len(cs) - 1
	c := cs[at]
	out := column{Cur: c.Cur, Rows: []row{}}
	sep := model.NavFrom(c.Items)
	for i, it := range c.Items {
		text, gone := m.Shown(at, it)
		// A line above the items under it (+, <, x) and above a block set
		// apart from those before it.
		r := row{Text: text, On: !it.Off, Gone: gone, Line: i == sep || i > 0 && it.Apart, Mark: model.Mark(it), Centre: it.Bottom || it.Back || it.Close}
		switch {
		case it.Back, it.Close:
			r.Mark = ""
		case it.State == menus.SwitchOff, it.Offline:
			r.MarkColour = "red"
		case it.Asking:
			r.MarkColour = "grey"
		case r.Mark != "":
			r.MarkColour = "green"
		}
		switch {
		case it.Close:
			r.Colour = "orange"
		case it.Danger:
			r.Colour = "red"
		case it.Act == menus.ActAdd:
			r.Colour = "green"
		}
		r.Icon, r.Arrow = it.Icon, model.OpensFurther(it)
		if it.Act == menus.ActDelete && text == model.Sign(it) { // the delete: the system's trash can (pressed once: its Confirm's text)
			r.Text, r.Icon = "", "trash"
		}
		if it.Act == menus.ActCopy && text == model.Sign(it) { // the system's too ("Copied" for a moment after)
			r.Text, r.Icon = "", "copy"
		}
		if it.Share && it.Act == menus.ActShare { // our card given away: the system's share icon
			r.Text, r.Icon = "", "share"
		} else if it.Share { // an invitation, a say: link: its words, the share's sign (shared here, not copied)
			r.Icon = "share"
		}
		if it.Busy { // what it gives being made: turning
			r.Icon = "busy"
			m.Turn()
		}
		if a := it.Avatar; a != nil {
			face := look.FaceOf(a.UID)
			w, h := float64(avatarPt), float64(avatarPt)
			if it.Picture {
				r.Text, r.Picture = "", true
				r.Ratio, r.Round = face.Shape(1, 100)
				r.worn = wornBy(face)
				w, h = picturePt, picturePt/r.Ratio
			}
			pw, ph := int(w*scale+0.5), int(h*scale+0.5)
			key := a.UID + "/" + a.Tag + "/" + strconv.Itoa(pw) + "x" + strconv.Itoa(ph)
			noise := 0
			if !it.Picture { // the large one is put in it with its other effects (deskFace)
				noise = face.Shine().Noise
			}
			if noise > 0 {
				key += "/noise" + strconv.Itoa(noise)
			}
			if a.Tag != "" {
				r.Photo, r.PhotoKey = photoPNG(a, key, pw, ph, noise), key
				if r.Photo == nil {
					r.PhotoKey = ""
				}
			}
			if r.Photo == nil {
				r.Initials = a.Initials
				if r.Initials == "" {
					r.Initials = " "
				}
			}
		}
		if it.Field != nil && it.Field.Choose != "" { // a file chosen by the system's chooser: a row, not typed in
			r.Text = it.Field.Placeholder
		} else if model.Slides(it) {
			r.Text, r.Slide, r.Value = it.Field.Placeholder, true, it.Field.Value
			r.Max, r.Step, r.Suffix = it.Field.Max, max(1, it.Field.Step), it.Field.Suffix
		} else if model.Types(it) {
			r.Field, r.Value, r.Placeholder = true, it.Field.Value, it.Field.Placeholder
			if i == c.Cur {
				r.Value = m.Typed(it)
			}
		}
		if r.Text == "" && r.Icon != "" {
			r.Centre = true
		}
		out.Rows = append(out.Rows, r)
	}
	pw, ph, px, want, ok := m.Picture()
	out.Video = want
	if out.Ratio, out.Round = 352.0/288, -1; !m.Whole() { // whole: a picture is taken from it
		out.worn = wornBy(look.FaceNow())
		out.Ratio, out.Round = look.FaceShape(out.Ratio, -1)
	}
	var pic *image.RGBA
	if ok {
		pic = shrunk(pw, ph, px, videoWidth)
	}
	b, _ := json.Marshal(out)
	mac.ShowList(string(b), pic, place)
}

// shrunk is the frame (w x h RGBA) at most width wide (every pixel of it
// that falls on one of the smaller picture's).
func shrunk(w, h int, px []byte, width int) *image.RGBA {
	if w <= 0 || h <= 0 || len(px) < w*h*4 {
		return nil
	}
	nw, nh := w, h
	if w > width {
		nw, nh = width, max(1, h*width/w)
	}
	img := image.NewRGBA(image.Rect(0, 0, nw, nh))
	for y := 0; y < nh; y++ {
		sy := y * h / nh
		for x := 0; x < nw; x++ {
			o, d := (sy*w+x*w/nw)*4, (y*nw+x)*4
			copy(img.Pix[d:d+4], px[o:o+4])
		}
	}
	return img
}

func (view) Hide() { mac.HidePanel() }

var photos struct {
	sync.Mutex
	png map[string][]byte // by key: made once (each Show would make it again: the wheel's steps)
}

// photoPNG is the avatar's picture w x h as PNG, in blue noise (Shine.Noise) or not (nil:
// none, or not to be had now: asked for again the next time).
func photoPNG(a *api.Avatar, key string, w, h int, noise int) []byte {
	photos.Lock()
	b, ok := photos.png[key]
	photos.Unlock()
	if ok {
		return b
	}
	if img := photo.Of(a, w, h); img != nil {
		if rgba, ok := img.(*image.RGBA); ok && noise > 0 {
			img = look.Noised(rgba, w, h, noise)
		}
		var buf bytes.Buffer
		if png.Encode(&buf, img) == nil {
			b = buf.Bytes()
		}
	}
	if b == nil {
		return nil
	}
	photos.Lock()
	if photos.png == nil || len(photos.png) > 256 {
		photos.png = map[string][]byte{}
	}
	photos.png[key] = b
	photos.Unlock()
	return b
}
