package menus

import (
	"bytes"
	"crypto/sha256"
	"image"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/svanichkin/say/menus/dots"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/api"
	"github.com/svanichkin/saycore/contacts"
	"golang.org/x/image/draw"
)

// Our card's picture as the invitation has it (InviteLink), in blue noise
// (menus/dots): some 500 bytes. It is made as the picture is put on our card
// (putWithFace), for one there before as an invitation is given away
// (readyFace), on half the processors, and kept on our card
// (contacts.Person.Face: our other devices take it from there; cardFace) and
// beside the settings (…-face.bin: the picture's faceSum, then the bytes).
type inviteFace struct {
	work    sync.Mutex // one face made at a time; before mu
	mu      sync.Mutex
	of      facePhoto // the picture the bytes are of
	bytes   []byte    // nil: it could not be made
	unsure  bool      // the card did not give the picture: asked again the next time
	making  bool      // for an invitation being given away
	putting bool      // for a picture being put on our card
	carded  bool      // the face kept beside the settings put on our card this run (keptFaceToCard)
}

// facePhoto is a picture by its avatar's uid and tag ("": none).
type facePhoto struct{ uid, tag string }

// Anyone can forward an invitation. Include only a fully public picture.
func (a *homeApp) faceOf(me *contacts.Person) facePhoto {
	rule := a.Store().Privacy(contacts.PrivPhoto)
	if me == nil || me.PhotoTag() == "" || rule.Mode != contacts.ModeAll || len(rule.Never) != 0 {
		return facePhoto{}
	}
	return facePhoto{me.UID, me.PhotoTag()}
}

// now is picture p's bytes (nil: none made).
func (f *inviteFace) now(p facePhoto) []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	if p.tag == "" || f.of != p {
		return nil
	}
	return f.bytes
}

func (f *inviteFace) busy() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.making
}

// hereLocked: there is nothing to make for picture p: there is none, or its
// bytes are made.
func (f *inviteFace) hereLocked(p facePhoto) bool {
	return p.tag == "" || f.of == p && !f.unsure
}

func (f *inviteFace) set(p facePhoto, z []byte, unsure bool) {
	f.mu.Lock()
	f.of, f.bytes, f.unsure = p, z, unsure
	f.mu.Unlock()
}

// The system's book may not give a picture just written, for a moment: it is
// asked for so many times, so far apart.
const photoAsks = 10

var photoAgain = 200 * time.Millisecond

// ensureFace has picture p's bytes: our card's own, the ones kept, else made,
// and on our card; f.work is held. A card that has a picture and does not
// give it: the face on it, else the last one made, for now.
func (a *homeApp) ensureFace(p facePhoto) {
	f := &a.invFace
	f.mu.Lock()
	here := f.hereLocked(p)
	f.mu.Unlock()
	if here {
		return
	}
	photo := ownPhoto(p.uid, p.tag)
	for i := 1; len(photo) == 0 && i < photoAsks; i++ {
		time.Sleep(photoAgain)
		photo = ownPhoto(p.uid, p.tag)
	}
	if len(photo) == 0 {
		log.Printf("[invite] our card's picture is not given")
		_, z := a.faceOnCard(p)
		if kept, err := os.ReadFile(faceFile()); err == nil && z == nil && len(kept) > sha256.Size {
			z = kept[sha256.Size:]
		}
		f.set(p, z, true)
		return
	}
	look := lookOf(photo)
	of, z := a.faceOnCard(p)
	if z == nil || !look.like(of) {
		if z = keptFace(photo); z == nil {
			z = newFace(photo)
		}
		a.faceToCard(p, cardFace(look, z))
	}
	f.set(p, z, false)
}

// photoLook is a picture as 8×8 grey squares of 16 levels, two a byte: our
// card's face is told by it to be of the picture there (nil: not a picture
// we read). The bytes themselves would not do: an address book may write a
// picture anew as it carries it between devices.
type photoLook []byte

const lookSize = 8 * 8 / 2

func lookOf(photo []byte) photoLook {
	img, _, err := image.Decode(bytes.NewReader(photo))
	if err != nil {
		return nil
	}
	small := image.NewGray(image.Rect(0, 0, 8, 8))
	draw.BiLinear.Scale(small, small.Rect, img, img.Bounds(), draw.Src, nil)
	l := make(photoLook, lookSize)
	for i, v := range small.Pix {
		l[i/2] |= v >> 4 << (4 * (i % 2))
	}
	return l
}

// like reports whether the two are of one picture, written anew or not: some
// squares may come out a level apart.
func (l photoLook) like(o photoLook) bool {
	if len(l) != lookSize || len(o) != lookSize {
		return false
	}
	apart := 0
	for i := range l {
		for _, by := range []uint{0, 4} {
			d := int(l[i]>>by&15) - int(o[i]>>by&15)
			apart += max(d, -d)
		}
	}
	return apart <= lookSize
}

// cardFace is face z as our card keeps it: its picture's look, then z (nil:
// no face, or no look).
func cardFace(look photoLook, z []byte) []byte {
	if len(look) != lookSize || len(z) == 0 {
		return nil
	}
	return append(slices.Clone(look), z...)
}

// faceOnCard is the face our card, with picture p, has (nil: none), and the
// look of the picture it was made of.
func (a *homeApp) faceOnCard(p facePhoto) (of photoLook, z []byte) {
	me := a.Store().Snapshot().Me
	if me == nil || me.UID != p.uid || len(me.Face()) <= lookSize {
		return nil, nil
	}
	return photoLook(me.Face()[:lookSize]), me.Face()[lookSize:]
}

// faceToCard puts face (cardFace's; nil: nothing is) on our card, if picture
// p is there still.
func (a *homeApp) faceToCard(p facePhoto, face []byte) {
	if me := a.Store().Snapshot().Me; face == nil || me == nil || a.faceOf(me) != p {
		return
	}
	a.updater(p.uid)(func(me *contacts.Person) {
		if me.PhotoTag() == p.tag {
			me.SetFace(face)
		}
	})
}

// keptFaceToCard puts the face kept beside the settings on our card where it
// has none (made before cards kept it), once a run, out of sight.
func (a *homeApp) keptFaceToCard() {
	me := a.Store().Snapshot().Me
	p := a.faceOf(me)
	if p.tag == "" || len(me.Face()) > 0 || faceFile() == "" {
		return
	}
	f := &a.invFace
	f.mu.Lock()
	done := f.carded
	f.carded = true
	f.mu.Unlock()
	if done {
		return
	}
	go func() {
		f.work.Lock()
		defer f.work.Unlock()
		if photo := ownPhoto(p.uid, p.tag); len(photo) > 0 {
			a.faceToCard(p, cardFace(lookOf(photo), keptFace(photo)))
		}
	}()
}

// puts: a picture is being put on our card.
func (f *inviteFace) puts() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.putting
}

// putWithFace does put(jpeg, face), our card's new picture, once its face is made:
// at once where it is there already, or no picture is put (nil); else out of
// sight, the picture's item Busy meanwhile. Another one while it is: nothing.
func (a *homeApp) putWithFace(jpeg []byte, put func(jpeg, face []byte)) {
	f := &a.invFace
	f.mu.Lock()
	if f.putting {
		f.mu.Unlock()
		return
	}
	kept := keptFace(jpeg)
	if jpeg == nil || faceFile() == "" || kept != nil {
		f.mu.Unlock()
		put(jpeg, cardFace(lookOf(jpeg), kept))
		return
	}
	f.putting = true
	f.mu.Unlock()
	go func() {
		menu.Refresh()
		f.work.Lock()
		z := newFace(jpeg)
		was := a.faceOf(a.Store().Snapshot().Me)
		put(jpeg, cardFace(lookOf(jpeg), z))
		if p := a.faceOf(a.Store().Snapshot().Me); z != nil && p.tag != "" && p != was {
			f.set(p, z, false) // the system's book gives it written anew: not made again
		}
		f.work.Unlock()
		f.mu.Lock()
		f.putting = false
		f.mu.Unlock()
		menu.Refresh()
	}()
}

// readyFace does then once our face is there for the invitation: at once if
// it was made before, or there is none; else it is made out of sight, busy
// meanwhile (a picture being put on our card waited for too). Asked again
// while it is made: nothing.
func (a *homeApp) readyFace(then func()) {
	want := func() facePhoto { return a.faceOf(a.Store().Snapshot().Me) }
	f := &a.invFace
	f.mu.Lock()
	if f.making {
		f.mu.Unlock()
		return
	}
	if !f.putting && f.hereLocked(want()) {
		f.mu.Unlock()
		then()
		return
	}
	f.making = true
	f.mu.Unlock()
	go func() {
		menu.Refresh()
		f.work.Lock()
		for p := want(); ; { // another picture put meanwhile: that one
			a.ensureFace(p)
			now := want()
			if now == p {
				break
			}
			p = now
		}
		f.work.Unlock()
		f.mu.Lock()
		f.making = false
		f.mu.Unlock()
		menu.Refresh()
		then()
	}()
}

// faceFile is where the face made is kept ("" without settings).
func faceFile() string {
	file := api.SettingsFile()
	if file == "" {
		return ""
	}
	return strings.TrimSuffix(file, filepath.Ext(file)) + "-face.bin"
}

// faceSum names photo's bytes, made the way they are now.
func faceSum(photo []byte) [sha256.Size]byte {
	return sha256.Sum256(append([]byte("blue noise\n"), photo...))
}

// keptFace is photo's bytes made before (nil: not yet).
func keptFace(photo []byte) []byte {
	kept, err := os.ReadFile(faceFile())
	if err != nil {
		return nil
	}
	sum := faceSum(photo)
	if z, ok := bytes.CutPrefix(kept, sum[:]); ok && len(z) > 0 {
		return z
	}
	return nil
}

// newFace makes photo's bytes and keeps them (nil: not a picture we read).
func newFace(photo []byte) []byte {
	z := makeFace(photo)
	if file := faceFile(); z != nil && file != "" {
		sum := faceSum(photo)
		if err := os.WriteFile(file, append(sum[:], z...), 0o600); err != nil {
			log.Printf("[invite] the face not kept: %v", err)
		}
	}
	return z
}

var ownPhoto = Photo

var makeFace = func(photo []byte) []byte {
	img, _, err := image.Decode(bytes.NewReader(photo))
	if err != nil {
		log.Printf("[invite] no face: %v", err)
		return nil
	}
	return dots.Write(img, max(1, runtime.NumCPU()/2))
}
