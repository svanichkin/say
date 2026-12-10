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

// row is an item as the native list takes it: its text, its mark and the
// mark's colour ("green", "red" or none), text red (closes, deletes) or
// green (adds), can be chosen, a field (its value, its placeholder), gone
// (blinking), a line above it and centred (the items under it: +, −,
// <, x).
type row struct {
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
	// A person's picture at the row's right, Ratio as wide as tall, its
	// corners Round of 100 round (look.FaceShape): Photo, its PNG
	// (named by PhotoKey: the same picture, the same key), else Initials.
	Photo    []byte  `json:"av,omitempty"`
	PhotoKey string  `json:"ak,omitempty"`
	Initials string  `json:"in,omitempty"`
	Ratio    float64 `json:"ra,omitempty"`
	Round    int     `json:"rd,omitempty"`
	Icon     string  `json:"ic,omitempty"`  // "phone", "video", "ghost": a call's icon at the row's right
	Arrow    bool    `json:"ar,omitempty"`  // it opens a column of its own: > at the right
	Picture  bool    `json:"pic,omitempty"` // the row is the person's picture alone, the column's width
}

// avatarPt is an avatar's height in the panel, in points (the row's, less
// a gap above and below). picturePt: a picture row's width at most (the
// column's less its padding).
const (
	avatarPt  = 18
	picturePt = 240
)

type column struct {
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
		case it.Asking, it.Here:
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
		if it.Share { // our card given away: the system's share icon
			r.Text, r.Icon = "", "share"
		}
		if a := it.Avatar; a != nil {
			ratio, round := look.FaceShape(look.Golden, 50)
			w, h := avatarPt*ratio, float64(avatarPt)
			if it.Picture {
				r.Text, r.Picture = "", true
				ratio, round = look.FaceShape(1, 100)
				w, h = picturePt, picturePt/ratio
			}
			r.Ratio, r.Round = ratio, round
			pw, ph := int(w*scale+0.5), int(h*scale+0.5)
			key := a.UID + "/" + a.Tag + "/" + strconv.Itoa(pw) + "x" + strconv.Itoa(ph)
			if a.Tag != "" {
				r.Photo, r.PhotoKey = photoPNG(a, key, pw, ph), key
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

// photoPNG is the avatar's picture w x h as PNG (nil: none).
func photoPNG(a *api.Avatar, key string, w, h int) []byte {
	photos.Lock()
	b, ok := photos.png[key]
	photos.Unlock()
	if ok {
		return b
	}
	if img := photo.Of(a, w, h); img != nil {
		var buf bytes.Buffer
		if png.Encode(&buf, img) == nil {
			b = buf.Bytes()
		}
	}
	photos.Lock()
	if photos.png == nil || len(photos.png) > 256 {
		photos.png = map[string][]byte{}
	}
	photos.png[key] = b
	photos.Unlock()
	return b
}
