package classic

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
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

// A person with a picture on their card has it at the row's right, by the
// golden ratio, round cornered, a gap above and below; one without, their
// initials on a dim box.
func TestAvatars(t *testing.T) {
	dir := t.TempDir()
	red := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for i := range red.Pix {
		red.Pix[i] = [4]byte{230, 20, 20, 255}[i%4]
	}
	var b bytes.Buffer
	png.Encode(&b, red)
	photo := base64.StdEncoding.EncodeToString(b.Bytes())
	os.WriteFile(filepath.Join(dir, "ann.vcf"), []byte("BEGIN:VCARD\nVERSION:3.0\nUID:ANN\nN:Lee;Ann;;;\nFN:Ann Lee\nPHOTO;ENCODING=b;TYPE=PNG:"+photo+"\nitem1.URL:say:[201::2]\nEND:VCARD\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "bob.vcf"), []byte("BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nN:Smith;Bob;;;\nFN:Bob Smith\nitem1.URL:say:[201::1]\nEND:VCARD\n"), 0o644)
	core.LoadPrefs("", false, false)
	api.UseMenu(home.New(filepath.Join(t.TempDir(), "c.json"), dir, "200::1", 7777))
	m := model.NewMenu(nil)
	for i, it := range m.Columns()[0].Items {
		if it.Key == "contacts" {
			m.Choose(i)
		}
	}
	m.Enter()
	col := m.Columns()[len(m.Columns())-1]
	ann, bob := -1, -1
	for i, it := range col.Items {
		switch {
		case it.Avatar != nil && it.Avatar.UID == "ANN":
			ann = i
		case it.Avatar != nil && it.Avatar.UID == "BOB":
			bob = i
		}
	}
	if ann < 0 || bob < 0 || col.Items[ann].Avatar.Tag == "" || col.Items[bob].Avatar.Initials != "BS" {
		t.Fatalf("avatars: %+v", col.Items)
	}
	m.Choose(bob) // Ann not chosen: her row on the menu's background
	p := DrawMenu(m, Layout{Scale: 2}, time.Now())
	if out := os.Getenv("DESK_PNG"); out != "" {
		f, _ := os.Create(filepath.Join(out, "avatars.png"))
		png.Encode(f, p.Image)
		f.Close()
	}
	// Ann's row: somewhere a red square's middle; its corner not red.
	r := p.Items[ann]
	found := image.Point{-1, -1}
	for x := r.Min.X; x < r.Max.X && found.X < 0; x++ {
		if isRed(p.Image.RGBAAt(x, r.Min.Y+r.Dy()/2)) && isRed(p.Image.RGBAAt(x+r.Dy()/2, r.Min.Y+r.Dy()/2)) {
			found = image.Pt(x, r.Min.Y)
		}
	}
	if found.X < 0 {
		t.Fatal("no picture in Ann's row")
	}
	aw, ah := avatarSize(r.Dy())
	top := r.Min.Y + (r.Dy()-ah)/2
	if isRed(p.Image.RGBAAt(found.X, top)) {
		t.Fatal("the picture's corner is not round")
	}
	if !isRed(p.Image.RGBAAt(found.X+aw/2, top+1)) || isRed(p.Image.RGBAAt(found.X+aw/2, top-1)) || isRed(p.Image.RGBAAt(found.X+aw+1, top+ah/2)) {
		t.Fatalf("the picture not %dx%d with a gap above", aw, ah)
	}
}

func isRed(c color.RGBA) bool { return c.R > 180 && c.G < 60 && c.B < 60 }
