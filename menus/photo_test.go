package menus

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A picture chosen for a person goes on their card (its PHOTO, JPEG), the
// first item of the card shows it; − takes it off; not a picture, nothing.
func TestPhotoMenu(t *testing.T) {
	dir := t.TempDir()
	card := filepath.Join(dir, "bob.vcf")
	writeCard(t, card, "BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nN:Smith;Bob;;;\nFN:Bob Smith\nitem1.URL:say:[201::1]\nEND:VCARD\n")
	a := newHome(filepath.Join(t.TempDir(), "c.json"), dir, "200::1", 7777)
	if it := a.personMenu("BOB")[0]; !it.Picture || it.Avatar == nil || it.Avatar.Tag != "" || it.Open == nil {
		t.Fatalf("the card's first item: %+v", it)
	}
	if got := keysOf(a.photoMenu("BOB")); got != "file camera < x" {
		t.Fatalf("no picture yet: %s", got)
	}
	img := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	img.Set(20, 15, color.RGBA{255, 0, 0, 255})
	pic := filepath.Join(t.TempDir(), "bob.png")
	f, _ := os.Create(pic)
	png.Encode(f, img)
	f.Close()

	a.photoMenu("BOB")[0].Field.Submit("nonsense.png") // not a picture: nothing
	if a.Store().Snapshot().ByUID("BOB").PhotoTag() != "" {
		t.Fatal("a picture from nothing")
	}
	a.photoMenu("BOB")[0].Field.Submit(pic)
	tag := a.Store().Snapshot().ByUID("BOB").PhotoTag()
	data, _ := os.ReadFile(card)
	if tag == "" || !strings.Contains(string(data), "PHOTO;ENCODING=b;TYPE=JPEG:") || a.personMenu("BOB")[0].Avatar.Tag != tag {
		t.Fatalf("the picture not on the card: tag %q\n%s", tag, data[:min(len(data), 200)])
	}
	if p := a.Store().Photo("BOB"); len(p) == 0 {
		t.Fatal("the picture written is not read")
	}
	m := a.photoMenu("BOB")
	if got := keysOf(m); got != "file camera del < x" {
		t.Fatalf("with a picture: %s", got)
	}
	m[2].Do()
	if data, _ = os.ReadFile(card); a.Store().Snapshot().ByUID("BOB").PhotoTag() != "" || strings.Contains(string(data), "PHOTO") {
		t.Fatalf("after −: %s", data)
	}
}

// Without a chooser of its own a screen opens the file's item: a folder's
// folders, then its pictures (no other files, no hidden ones); a picture
// entered goes on the card.
func TestBrowsePictures(t *testing.T) {
	dir := t.TempDir()
	card := filepath.Join(dir, "bob.vcf")
	writeCard(t, card, "BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nN:Smith;Bob;;;\nFN:Bob Smith\nitem1.URL:say:[201::1]\nEND:VCARD\n")
	a := newHome(filepath.Join(t.TempDir(), "c.json"), dir, "200::1", 7777)
	pics := t.TempDir()
	os.Mkdir(filepath.Join(pics, "Trip"), 0o755)
	os.Mkdir(filepath.Join(pics, ".hidden"), 0o755)
	os.WriteFile(filepath.Join(pics, "notes.txt"), []byte("x"), 0o644)
	f, _ := os.Create(filepath.Join(pics, "Me.PNG"))
	png.Encode(f, image.NewRGBA(image.Rect(0, 0, 20, 20)))
	f.Close()
	items := a.browsePictures("BOB", pics)
	if got := keysOf(items); got != "dir:Trip pic:Me.PNG < x" {
		t.Fatalf("the folder: %s", got)
	}
	items[1].Do()
	if b, _ := os.ReadFile(card); !strings.Contains(string(b), "PHOTO;ENCODING=b;TYPE=JPEG:") {
		t.Fatalf("no PHOTO on the card:\n%s", b)
	}
}
