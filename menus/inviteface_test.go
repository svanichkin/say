package menus_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"
	"github.com/svanichkin/saycore/contacts"
)

type copied chan string

func (c copied) Copy(text string)     { c <- text }
func (c copied) CopyFile(path string) {}

// running is the menu begun in a folder of its own, its book.
func running(t *testing.T) *contacts.Store {
	t.Helper()
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "c-contacts.json"), []byte(`{"welcomed":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := api.Configure(&api.Settings{AudioCodec: "opus", Menu: filepath.Join(d, "c.json"), Contacts: d, Port: 7777}); err != nil {
		t.Fatal(err)
	}
	if err := menus.StartMenu(); err != nil {
		t.Fatal(err)
	}
	s := menus.TheStore()
	s.SetSelf("200::1")
	return s
}

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal(what)
		}
	}
}

// A picture put on our card: its item busy, not to be opened, while its face
// is made, then the picture on the card, and the invitation goes with the
// face at once. Another person's picture is put at once.
func TestOwnPictureWaitsForFace(t *testing.T) {
	s := running(t)
	var made atomic.Int32
	ready := make(chan struct{})
	defer menus.SetMakeFace(func([]byte) []byte { made.Add(1); <-ready; return []byte{1, 200} })()
	_, err := s.CreateMe("", func(p *contacts.Person) { p.Given = "Ann" })
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 40, 40))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	pic := filepath.Join(t.TempDir(), "me.png")
	f, _ := os.Create(pic)
	png.Encode(f, img)
	f.Close()

	m := model.NewMenu(nil)
	defer m.Stop()
	card := []string{"contacts", "me"}
	if !m.Open(card, true) {
		t.Fatalf("our card not opened: %+v", m.Columns())
	}
	photo := func() menus.Item { cs := m.Columns(); return cs[2].Items[0] }
	path, _ := json.Marshal(append(card, "photo", "file"))
	if err := menus.MenuSet(string(path), pic); err != nil {
		t.Fatal(err)
	}
	until(t, "not busy", func() bool { return photo().Busy })
	if s.Snapshot().Me.PhotoTag() != "" {
		t.Fatal("put before its face was made")
	}
	m.Click(0)
	if n := len(m.Columns()); n != 3 {
		t.Fatalf("a busy picture opened: %d columns", n)
	}
	ready <- struct{}{}
	until(t, "not put", func() bool { return !photo().Busy && photo().Avatar.Tag != "" && s.Snapshot().Me.PhotoTag() != "" })
	if made.Load() != 1 {
		t.Fatalf("made %d times", made.Load())
	}
	face := s.Snapshot().Me.Face()
	if !strings.HasSuffix(string(face), "\x01\xc8") || len(face) != 32+2 {
		t.Fatalf("the face on our card: %v", face)
	}
	if a := photo().Avatar; len(menus.Photo(a.UID, a.Tag)) == 0 || len(s.Photo(a.UID)) == 0 {
		t.Fatal("no picture")
	}
}

// Classic invitations now have one action page per link.
func openClassicLink(t *testing.T, m *model.Menu) {
	t.Helper()
	if len(menus.InviteCards()) == 0 && !menus.ChangeInvitation("", true) {
		t.Fatal("cannot create invitation")
	}
	cards := menus.InviteCards()
	if len(cards) != 1 || !m.Open([]string{"invite", cards[0].Key}, true) {
		t.Fatal("cannot open invitation")
	}
}

func classicCopyIndex(t *testing.T, m *model.Menu) int {
	t.Helper()
	cs := m.Columns()
	for i, it := range cs[len(cs)-1].Items {
		if it.Key == "copy" && it.Bottom && it.Act == menus.ActCopy && !it.Share {
			return i
		}
	}
	t.Fatal("missing copy action")
	return -1
}

// «Поделиться адресом» pressed: busy while our face is made, a press then
// nothing; made, the link is shared (or copied) with it. Made once, the
// next press gives it at once. The page left meanwhile: nothing shared.
func TestShareWaitsForFace(t *testing.T) {
	s := running(t)
	var made atomic.Int32
	ready := make(chan struct{})
	defer menus.SetMakeFace(func([]byte) []byte { made.Add(1); <-ready; return []byte{1, 200} })()
	photo := func(b byte) {
		uid := ""
		if me := s.Snapshot().Me; me != nil {
			uid = me.UID
		}
		if _, err := s.CreateMe(uid, func(p *contacts.Person) { p.Given = "Ann"; p.SetPhoto([]byte{b, 2, 3}) }); err != nil {
			t.Fatal(err)
		}
	}
	photo(1)

	m := model.NewClassicMenu()
	defer m.Stop()
	shared := make(chan string, 4)
	m.SetShare(func(what string) { shared <- what })
	openClassicLink(t, m)
	busy := func() bool {
		cs := m.Columns()
		for _, it := range cs[len(cs)-1].Items {
			if it.Key == "copy" {
				return it.Busy
			}
		}
		return false
	}
	face := func(c chan string) {
		t.Helper()
		select {
		case l := <-c:
			if !strings.HasPrefix(l, menus.InvitePage+"#") || !strings.Contains(l, "🙂") {
				t.Fatalf("the link: %q", l)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no link given")
		}
	}
	none := func(what string, c chan string) {
		t.Helper()
		select {
		case l := <-c:
			t.Fatalf("%s: %q", what, l)
		case <-time.After(50 * time.Millisecond):
		}
	}

	m.Click(0)
	until(t, "not busy", busy)
	m.Click(0)
	none("shared before the face was made", shared)
	ready <- struct{}{}
	face(shared)
	until(t, "busy still", func() bool { return !busy() })
	none("shared twice", shared)
	m.Click(0)
	face(shared)
	if made.Load() != 1 {
		t.Fatalf("made %d times", made.Load())
	}

	c := make(copied, 4)
	defer menus.SetClipboard(nil)
	menus.SetClipboard(c)
	m.Click(classicCopyIndex(t, m))
	face(c)
	none("copy opened the share sheet", shared)

	photo(5) // another picture, the page left meanwhile
	m.Click(0)
	until(t, "not busy", busy)
	m.Back()
	ready <- struct{}{}
	none("shared, its page left", shared)

	photo(7) // a screen without the system's sharing
	m.SetShare(nil)
	openClassicLink(t, m)
	index := classicCopyIndex(t, m)
	m.Click(index)
	until(t, "not busy", busy)
	cs := m.Columns()
	if text, _ := m.Shown(len(cs)-1, cs[len(cs)-1].Items[index]); strings.TrimSpace(text) != model.Copy {
		t.Fatalf("copied already: %q", text)
	}
	ready <- struct{}{}
	face(c)
}

// The system's book does not give our picture for a while: the invitation
// goes with the last face made, and the picture is asked for again the next
// time; given late, it is waited for.
func TestPictureNotGivenForNow(t *testing.T) {
	s := running(t)
	var made atomic.Int32
	defer menus.SetMakeFace(func([]byte) []byte { return []byte{1, byte(200 + made.Add(1))} })()
	var asked, from atomic.Int32
	defer menus.SetOwnPhoto(func(string, string) []byte {
		if asked.Add(1) < from.Load() {
			return nil
		}
		return []byte{1, 2, 3}
	})()
	m := model.NewClassicMenu()
	defer m.Stop()
	shared := make(chan string, 4)
	m.SetShare(func(what string) { shared <- what })
	openClassicLink(t, m)
	n := byte(0)
	share := func(first int32, want int32) {
		t.Helper()
		asked.Store(0)
		from.Store(first)
		m.Click(0)
		select {
		case l := <-shared:
			if !strings.Contains(l, "🙂") {
				t.Fatalf("no face: %q", l)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no link given")
		}
		if got := made.Load(); got != want {
			t.Fatalf("made %d times, want %d", got, want)
		}
		until(t, "busy still", func() bool { cs := m.Columns(); return !cs[len(cs)-1].Items[0].Busy })
	}
	picture := func() {
		n++
		uid := ""
		if me := s.Snapshot().Me; me != nil {
			uid = me.UID
		}
		if _, err := s.CreateMe(uid, func(p *contacts.Person) { p.Given = "Ann"; p.SetPhoto([]byte{n, 2, 3}) }); err != nil {
			t.Fatal(err)
		}
	}
	picture()
	share(4, 1) // given the fourth time
	picture()
	share(1000, 1) // not given: the last face
	if asked.Load() < 2 {
		t.Fatal("asked once")
	}
	share(0, 1) // given: asked again
	if asked.Load() == 0 {
		t.Fatal("not asked again")
	}
}

// The face on our card, put there by another device of ours, goes in the
// invitation, none made here, the picture written anew by the address book
// or not; one of another picture is made anew, and put on the card.
func TestFaceFromCard(t *testing.T) {
	s := running(t)
	var made atomic.Int32
	defer menus.SetMakeFace(func([]byte) []byte { made.Add(1); return []byte{1, 201} })()
	picture := func(q int, back bool) []byte {
		img := image.NewRGBA(image.Rect(0, 0, 64, 64))
		for y := range 64 {
			for x := range 64 {
				v := uint8(4 * x)
				if back {
					v = 255 - v
				}
				img.Set(x, y, color.Gray{Y: v})
			}
		}
		var b bytes.Buffer
		jpeg.Encode(&b, img, &jpeg.Options{Quality: q})
		return b.Bytes()
	}
	theirs := append(menus.LookOf(picture(95, false)), 1, 200)
	uid, err := s.CreateMe("", func(p *contacts.Person) { p.Given = "Ann"; p.SetPhoto(picture(60, false)); p.SetFace(theirs) })
	if err != nil {
		t.Fatal(err)
	}
	m := model.NewClassicMenu()
	defer m.Stop()
	shared := make(chan string, 4)
	m.SetShare(func(what string) { shared <- what })
	share := func() {
		t.Helper()
		openClassicLink(t, m)
		m.Click(0)
		select {
		case <-shared:
		case <-time.After(5 * time.Second):
			t.Fatal("no link given")
		}
	}
	share()
	if made.Load() != 0 || !bytes.Equal(s.Snapshot().Me.Face(), theirs) {
		t.Fatalf("made %d times", made.Load())
	}
	if _, err := s.Update(uid, func(p *contacts.Person) { p.SetPhoto(picture(90, true)); p.SetFace(theirs) }); err != nil {
		t.Fatal(err)
	}
	share()
	want := append(menus.LookOf(picture(90, true)), 1, 201)
	if made.Load() != 1 || !bytes.Equal(s.Snapshot().Me.Face(), want) {
		t.Fatalf("made %d times, on the card %v", made.Load(), s.Snapshot().Me.Face())
	}
}
