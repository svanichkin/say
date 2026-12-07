package classic

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/svanichkin/say/api"
	"github.com/svanichkin/say/core"
	"github.com/svanichkin/say/core/home"
	"github.com/svanichkin/say/desk/model"
)

// The tray's menu drawn: transparent round the frame, opaque inside it,
// each item's row where it is said to be; DESK_PNG=dir saves it over a
// grey and a white backdrop, to be looked at.
func TestDrawMenu(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "bob.vcf"), []byte("BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nN:Smith;Bob;;;\nFN:Bob Smith\nitem1.URL:say:[201::1]\nitem1.X-ABLabel:home\nEND:VCARD\n"), 0o644)
	core.LoadPrefs("", false, false)
	api.UseMenu(home.New(filepath.Join(t.TempDir(), "c.json"), dir, "200::1", 7777))
	m := model.NewMenu([]model.Own{{Key: "open", Text: "Open Say"}, {Key: "quit", Text: "Quit"}})
	save := func(name string, p MenuPicture) {
		if out := os.Getenv("DESK_PNG"); out != "" {
			for _, bg := range []struct {
				n string
				c color.RGBA
			}{{"grey", color.RGBA{90, 90, 96, 255}}, {"white", color.RGBA{240, 240, 240, 255}}} {
				b := image.NewRGBA(p.Image.Bounds())
				draw.Draw(b, b.Bounds(), &image.Uniform{bg.c}, image.Point{}, draw.Src)
				draw.Draw(b, b.Bounds(), p.Image, image.Point{}, draw.Over)
				f, _ := os.Create(filepath.Join(out, name+"-"+bg.n+".png"))
				png.Encode(f, b)
				f.Close()
			}
		}
	}
	check := func(name string) MenuPicture {
		t.Helper()
		p := DrawMenu(m, Layout{Scale: 2}, time.Now())
		b := p.Image.Bounds()
		if p.Image.RGBAAt(0, 0).A != 0 || p.Image.RGBAAt(b.Max.X-1, b.Max.Y-1).A != 0 {
			t.Fatalf("%s: the corners are not transparent", name)
		}
		col := m.Columns()[len(m.Columns())-1]
		if len(p.Items) != len(col.Items) {
			t.Fatalf("%s: %d rows for %d items", name, len(p.Items), len(col.Items))
		}
		r := p.Items[col.Cur]
		if c := p.Image.RGBAAt(r.Min.X+r.Dx()/2, r.Min.Y+1); c.A != 255 {
			t.Fatalf("%s: the chosen row is not opaque: %v", name, c)
		}
		save(name, p)
		return p
	}
	first := check("first")
	now := time.Now()
	g := Glints{live: []glint{{at: 0.05, dir: 1, speed: 10, born: now, life: time.Second}, {at: 0.6, dir: -1, speed: 10, born: now, life: time.Second}}, next: now.Add(time.Hour)}
	lit := first
	lit.Image = g.Draw(first, now.Add(200*time.Millisecond))
	if string(lit.Image.Pix) == string(first.Image.Pix) {
		t.Fatal("no glint drawn")
	}
	save("glints", lit)
	// The same glints as pieces: each the whole picture's there.
	for _, p := range g.Patches(first, now.Add(200*time.Millisecond)) {
		for y := p.Rect.Min.Y; y < p.Rect.Max.Y; y++ {
			a := p.Pix.Pix[p.Pix.PixOffset(p.Rect.Min.X, y) : p.Pix.PixOffset(p.Rect.Max.X-1, y)+4]
			b := lit.Image.Pix[lit.Image.PixOffset(p.Rect.Min.X, y) : lit.Image.PixOffset(p.Rect.Max.X-1, y)+4]
			if string(a) != string(b) {
				t.Fatalf("a piece %v differs from the picture at row %d", p.Rect, y)
			}
		}
	}
	m.Down()
	m.Down()
	if second := check("down"); second.Image.Bounds() != first.Image.Bounds() || second.Items[0] != first.Items[0] {
		t.Fatalf("the frame moved with the cursor: %v %v, %v %v", first.Image.Bounds(), first.Items[0], second.Image.Bounds(), second.Items[0])
	}
	for i, it := range m.Columns()[0].Items {
		if it.Key == "settings" {
			m.Choose(i)
		}
	}
	m.Enter()
	if n := len(m.Columns()); n != 2 {
		t.Fatalf("Settings not opened: %d columns", n)
	}
	check("settings")

	// Too tall for its room: fewer rows, the chosen one among them, those
	// under the line kept; the cursor moved down, the rows scroll with it.
	full := DrawMenu(m, Layout{Scale: 2}, time.Now())
	var sc Scroll
	tall := full.Image.Bounds().Dy() - 3*32
	short := DrawMenu(m, Layout{Scale: 2, Tall: tall, Scroll: &sc}, time.Now())
	if short.Image.Bounds().Dy() > tall {
		t.Fatalf("%d tall, %d asked", short.Image.Bounds().Dy(), tall)
	}
	settings := m.Columns()[1]
	last := len(settings.Items) - 1
	if short.Items[last].Empty() || short.Items[settings.Cur].Empty() {
		t.Fatal("x or the chosen item not shown")
	}
	for range len(settings.Items) - 3 {
		m.Down()
	}
	settings = m.Columns()[1]
	if p := DrawMenu(m, Layout{Scale: 2, Tall: tall, Scroll: &sc}, time.Now()); p.Items[settings.Cur].Empty() || sc.Top == 0 {
		t.Fatalf("scrolled to %d: the chosen %d not shown", sc.Top, settings.Cur)
	} else {
		save("scrolled", p)
	}
	m.ToFirst()
	at := func(key string) {
		for i, it := range m.Columns()[0].Items {
			if it.Key == key {
				m.Choose(i)
			}
		}
	}
	at("settings")
	m.Enter()

	// Our video over the column (a test frame: no camera here): opaque in
	// the middle of its frame, the items under it still where said.
	fw, fh := 64, 48
	px := make([]byte, fw*fh*4)
	for i := 0; i < fw*fh; i++ {
		x, y := i%fw, i/fw
		px[i*4], px[i*4+1], px[i*4+2], px[i*4+3] = byte(x*4), byte(y*5), 160, 255
	}
	pictureOf = func(*model.Menu) (int, int, []byte, bool, bool) { return fw, fh, px, true, true }
	defer func() { pictureOf = func(m *model.Menu) (int, int, []byte, bool, bool) { return m.Picture() } }()
	v := check("video")
	if r := v.Items[0]; r.Min.Y < v.Image.Bounds().Dy()/3 {
		t.Fatalf("the items %v not under the video", r)
	}
}

// A person's card opens on their picture: an item rows tall, its circle as
// wide as the inside (less the padding), the plate behind it when chosen.
func TestDrawPicture(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "bob.vcf"), []byte("BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nN:Smith;Bob;;;\nFN:Bob Smith\nitem1.URL:say:[201::1]\nitem1.X-ABLabel:home\nEND:VCARD\n"), 0o644)
	core.LoadPrefs("", false, false)
	api.UseMenu(home.New(filepath.Join(t.TempDir(), "c.json"), dir, "200::1", 7777))
	m := model.NewMenu(nil)
	open := func(prefix string) {
		t.Helper()
		cs := m.Columns()
		for i, it := range cs[len(cs)-1].Items {
			if len(it.Key) >= len(prefix) && it.Key[:len(prefix)] == prefix {
				m.Choose(i)
				m.Enter()
				return
			}
		}
		t.Fatalf("no %q in %+v", prefix, cs[len(cs)-1].Items)
	}
	open("contacts")
	open("p:BOB")
	cs := m.Columns()
	col := cs[len(cs)-1]
	if col.Items[0].Key != "photo" || !col.Items[0].Picture {
		t.Fatalf("the card's first item: %+v", col.Items[0])
	}
	m.Choose(0)
	p := DrawMenu(m, Layout{Scale: 2}, time.Now())
	pic, name := p.Items[0], p.Items[1]
	if pic.Dy() < 4*name.Dy() || pic.Dx() != name.Dx() {
		t.Fatalf("the picture's item %v beside a name's %v", pic, name)
	}
	if out := os.Getenv("DESK_PNG"); out != "" {
		f, _ := os.Create(filepath.Join(out, "picture.png"))
		png.Encode(f, p.Image)
		f.Close()
	}
}
