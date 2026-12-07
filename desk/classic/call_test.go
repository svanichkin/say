package classic

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/svanichkin/say/api"
	"github.com/svanichkin/say/desk/model"
)

// A call's screen: both views framed with room for their video
// (transparent in their inner lines), on a phone's screen. DESK_PNG=dir
// saves it, the video's place grey.
func TestDrawCall(t *testing.T) {
	c := model.NewCall()
	defer c.Stop()
	w, h := 1200, 2500
	p := DrawCall(c, w, h, 5, false, time.Now())
	if p.Image.Bounds().Dx() != w || p.Image.Bounds().Dy() < h || len(p.Stops) == 0 {
		t.Fatalf("drawn %v, stops %v, want %d wide, at least %d tall", p.Image.Bounds(), p.Stops, w, h)
	}
	if tall := p.Image.Bounds().Dy(); tall > h && (len(p.Stops) != 2 || p.Stops[1] != tall-h || p.Panes[2].Min.Y <= p.Panes[1].Max.Y) {
		t.Fatalf("the chat not a tail under the views, the scroll resting at its end: stops %v, chat %v, %d tall", p.Stops, p.Panes[2], tall)
	}
	if len(p.Switches) != 4 {
		t.Fatalf("the captions' A and V: %+v", p.Switches)
	}
	for i, v := range p.Video {
		if v.Empty() || len(p.Views[i]) == 0 {
			t.Fatalf("view %d: %v, %d points", i, v, len(p.Views[i]))
		}
		if mid := p.Image.RGBAAt((v.Min.X+v.Max.X)/2, (v.Min.Y+v.Max.Y)/2); mid.A != 0 {
			t.Fatalf("view %d not clear where its video goes: %v", i, mid)
		}
	}
	if p.Video[0].Max.Y >= p.Video[1].Min.Y {
		t.Fatalf("ours %v not above the peer's %v", p.Video[0], p.Video[1])
	}
	if dir := os.Getenv("DESK_PNG"); dir != "" {
		out := image.NewRGBA(p.Image.Bounds())
		for i := range out.Pix {
			out.Pix[i] = 0
		}
		for _, v := range p.Video {
			for y := v.Min.Y; y < v.Max.Y; y++ {
				for x := v.Min.X; x < v.Max.X; x++ {
					out.Set(x, y, color.RGBA{90, 90, 90, 255})
				}
			}
		}
		over(out, p.Image)
		for i := 3; i < len(out.Pix); i += 4 {
			out.Pix[i] = 255
		}
		f, _ := os.Create(filepath.Join(dir, "call.png"))
		png.Encode(f, out)
		f.Close()
	}
}

// A view's menu, open, in the view's frame (DESK_PNG: call-menu.png).
// The paperclip before the chat's line is the font's own.
func TestAttachInFont(t *testing.T) {
	f := faceAt(1)
	for _, r := range api.ChatAttachSign {
		if g := f.glyph(r); g == nil || g.mask == nil {
			t.Fatalf("%q is not in the font", r)
		}
	}
}

func TestDrawCallMenu(t *testing.T) {
	c := model.NewCall()
	defer c.Stop()
	c.Tap(model.Self)
	p := DrawCall(c, 1200, 2500, 5, false, time.Now())
	if _, items, _ := c.Menu(); len(items) > 0 && len(p.Items) != len(items) {
		t.Fatalf("%d items drawn, the menu has %d", len(p.Items), len(items))
	}
	if dir := os.Getenv("DESK_PNG"); dir != "" {
		out := image.NewRGBA(p.Image.Bounds())
		over(out, p.Image)
		for i := 3; i < len(out.Pix); i += 4 {
			out.Pix[i] = 255
		}
		f, _ := os.Create(filepath.Join(dir, "call-menu.png"))
		png.Encode(f, out)
		f.Close()
	}
}

// The call being dialled: its lines and the x that cancels it.
func TestDrawDial(t *testing.T) {
	chatC, _, _, _, closeC := api.MenuColours()
	d := api.Dial{Head: "Calling", Target: "Sam", Detail: "[200:1234:5678::1]:7777 via relay"}
	p := drawDial(d, faceAt(4), 1200, 2500, 32, 64, chatC, closeC, time.Now())
	if p.Cancel.Empty() {
		t.Fatal("no x to cancel")
	}
	if dir := os.Getenv("DESK_PNG"); dir != "" {
		out := image.NewRGBA(p.Image.Bounds())
		over(out, p.Image)
		for i := 3; i < len(out.Pix); i += 4 {
			out.Pix[i] = 255
		}
		f, _ := os.Create(filepath.Join(dir, "dial.png"))
		png.Encode(f, out)
		f.Close()
	}
}

// A tablet's call: the views side by side on top, the chat across both
// under them, on one screen.
func TestDrawCallPair(t *testing.T) {
	c := model.NewCall()
	defer c.Stop()
	w, h := 2048, 2732
	p := DrawCall(c, w, h, 3, true, time.Now())
	if p.Image.Bounds().Dy() != h || len(p.Stops) != 1 {
		t.Fatalf("drawn %v, stops %v: one screen", p.Image.Bounds(), p.Stops)
	}
	self, peer, chat := p.Panes[0], p.Panes[1], p.Panes[2]
	if self.Min.Y != peer.Min.Y || self.Max.X >= peer.Min.X || chat.Min.Y <= self.Max.Y || chat.Min.X != self.Min.X || chat.Max.X != peer.Max.X {
		t.Fatalf("views %v %v, chat %v", self, peer, chat)
	}
	if dir := os.Getenv("DESK_PNG"); dir != "" {
		out := image.NewRGBA(p.Image.Bounds())
		over(out, p.Image)
		for i := 3; i < len(out.Pix); i += 4 {
			out.Pix[i] = 255
		}
		f, _ := os.Create(filepath.Join(dir, "call-pair.png"))
		png.Encode(f, out)
		f.Close()
	}
}
