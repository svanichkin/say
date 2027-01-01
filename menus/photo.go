package menus

import (
	"github.com/svanichkin/saycore/api"
	"github.com/svanichkin/saycore/core/app"
	"hash/crc32"
	"image"
	"image/color"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/codec"
	"github.com/svanichkin/saycore/contacts"
)

// portrait is the picture a menu changes: as it is now, and where another
// is put (nil: none), with its face for our card (cardFace; nil: none): a
// card's, or a card's being made.
type portrait struct {
	avatar *menu.Avatar
	put    func(jpeg, face []byte)
	own    bool // our card's: its face for the invitation is made before it is put (putPhoto)
}

// cardPortrait is the picture on the card p.
func (a *homeApp) cardPortrait(p *contacts.Person) portrait {
	update := a.updater(p.UID)
	me := a.Store().Snapshot().Me
	own := me != nil && me.UID == p.UID
	return portrait{avatar(p), func(jpeg, face []byte) {
		update(func(p *contacts.Person) { p.SetPhoto(jpeg); p.SetFace(face) })
	}, own}
}

// draftPortrait is the picture of the card being made in the form: kept with
// the rest typed there until the card is written (draft.card).
func (a *homeApp) draftPortrait(form string, dr *draft) portrait {
	a.mu.Lock()
	defer a.mu.Unlock()
	var p contacts.Person
	dr.names(&p)
	av := &menu.Avatar{UID: draftUID + form, Initials: p.Initials()}
	if dr.photo != nil {
		av.Tag = strconv.FormatUint(uint64(crc32.ChecksumIEEE(dr.photo)), 36)
	}
	return portrait{av, func(jpeg, face []byte) {
		a.mu.Lock()
		dr.photo, dr.face = jpeg, face
		uid := dr.uid
		a.mu.Unlock()
		if form == "me" && uid != "" { // the card was written meanwhile
			a.updater(uid)(func(p *contacts.Person) { p.SetPhoto(jpeg); p.SetFace(face) })
		}
	}, form != "person"}
}

// draftUID begins an avatar's UID in a form: no card has it yet.
const draftUID = "draft:"

// Photo is an avatar's picture (its uid and tag) as its card has it, or the
// form the card is being made in (JPEG, PNG, GIF; nil: none): a screen cuts
// and scales it as it likes.
func Photo(uid, tag string) []byte {
	if uid == MenuQR {
		a, err := theMenu()
		if err != nil {
			return nil
		}
		return a.qrPicture(tag)
	}
	form, making := strings.CutPrefix(uid, draftUID)
	if !making {
		return api.Photo(uid, tag)
	}
	a, err := theMenu()
	if err != nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if dr := a.drafts[form]; dr != nil {
		return dr.photo
	}
	return nil
}

// photoItem is a card's first item, the person's picture: it opens photoMenu.
func (a *homeApp) photoItem(pic portrait) menu.Item {
	return menu.Item{Key: "photo", Text: lang.T(lang.HomePhoto), Avatar: pic.avatar, Picture: true, Busy: pic.own && a.invFace.puts(), Open: func() []menu.Item { return a.photoMenu(pic) }}
}

// photoMenu: the person's picture (photoItem opens it): a
// file chosen for it (the screen's own chooser, else its path typed), one
// taken by our camera (shotMenu), and, while there is one, − under the line taking
// it off the card. A picture put on goes back to the card.
func (a *homeApp) photoMenu(pic portrait) []menu.Item {
	items := []menu.Item{
		{Key: "file", Field: &menu.Field{Placeholder: lang.T(lang.HomePhotoFile), Choose: "image", Submit: func(path string) {
			a.putPhotoFile(pic, path, "file")
		}}, Open: func() []menu.Item { return a.browsePictures(pic, fsRoot()) }, Enter: func() {
			a.newBrowse()
			menu.Get().Descend(pathKeys(picturesDir()))
		}},
		{Key: "camera", Text: lang.T(lang.HomePhotoCamera), Camera: true, Whole: true, Open: func() []menu.Item { return a.shotMenu(pic) },
			Enter: func() { api.SelfPlain(true) }, Leave: func() { api.SelfPlain(false) }},
	}
	if pic.avatar.Tag != "" {
		items = append(items, deleteItem(func() { a.putPhoto(pic, nil) }))
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

// browsePictures is a folder's folders and pictures, for a screen without
// a chooser of its own: going into a folder opens it, Enter on a picture
// puts it on the card; < goes back up, x back to the picture's menu.
func (a *homeApp) browsePictures(pic portrait, dir string) []menu.Item {
	list := a.listDir(dir)
	start := picturesDir()
	var items []menu.Item
	for _, name := range list.folders {
		sub := filepath.Join(dir, name)
		// Hidden folders are left out, but for the one on the way.
		onWay := sub == start || strings.HasPrefix(start, sub+string(filepath.Separator))
		if strings.HasPrefix(name, ".") && !onWay {
			continue
		}
		items = append(items, menu.Item{Key: "dir:" + name, Text: name, Start: onWay, Open: func() []menu.Item { return a.browsePictures(pic, sub) }})
	}
	for _, name := range list.pictures {
		if strings.HasPrefix(name, ".") {
			continue
		}
		path := filepath.Join(dir, name)
		items = append(items, menu.Item{Key: "pic:" + name, Text: name, Do: func() { a.putPhotoFile(pic, path, "pic:"+name) }})
	}
	return append(items, menu.BackItem(), menu.Item{Key: "x", Close: true, CloseTo: "file"})
}

// picturesDir is where the pictures' chooser opens: the user's Pictures,
// else their home.
func picturesDir() string {
	dir := filepath.Join(homeDir(), "Pictures")
	if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
		return dir
	}
	return homeDir()
}

// isPicture reports whether a file's name is of a picture a card takes.
func isPicture(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".gif":
		return true
	}
	return false
}

// putPhotoFile puts the picture in the file at path on the card; not a
// picture, the item key blinks.
func (a *homeApp) putPhotoFile(pic portrait, path, key string) {
	data, err := os.ReadFile(app.ExpandHome(strings.TrimSpace(path)))
	jpeg := contacts.SquarePhoto(data)
	if err != nil || jpeg == nil {
		log.Printf("[contacts] no picture in %q: %v", path, err)
		menu.Get().Blink(key)
		return
	}
	a.putPhoto(pic, jpeg)
}

// putPhoto writes the picture (nil: none) on the card and goes back to it;
// ours, once its face for the invitation is made (putWithFace).
func (a *homeApp) putPhoto(pic portrait, jpeg []byte) {
	if pic.own {
		a.putWithFace(jpeg, pic.put)
	} else {
		pic.put(jpeg, nil)
	}
	menu.Get().BackTo("photo")
}

// shotMenu: a picture taken by our camera for the card: our video over
// the column (the camera as it is, its middle square kept: selfview's
// SetPlain), Take; a frame taken, held in the video: ✓ Save (on the card,
// back to it) or Retake (the camera again). Leaving keeps nothing.
func (a *homeApp) shotMenu(pic portrait) []menu.Item {
	if !api.SelfTaken() {
		return []menu.Item{
			{Key: "shoot", Text: lang.T(lang.HomePhotoShoot), Do: func() {
				if _, ok := api.SelfTake(); !ok {
					menu.Get().Flash("shoot", lang.T(lang.HomePhotoNoCamera))
					return
				}
				menu.Refresh()
			}},
			menu.BackItem(), menu.CloseItem(),
		}
	}
	return []menu.Item{
		{Key: "save", Text: lang.T(lang.HomePhotoSave), Act: menu.ActSave, Do: func() {
			f, ok := api.SelfTake() // the one held
			if !ok {
				return
			}
			sq := api.SelfSquare(f.Width, f.Height)
			x, y, side := sq.X, sq.Y, sq.Side
			img := frameImage(f).(*image.RGBA).SubImage(image.Rect(x, y, x+side, y+side))
			if jpeg := contacts.SquareOf(img); jpeg != nil {
				a.putPhoto(pic, jpeg)
			}
		}},
		{Key: "retake", Text: lang.T(lang.HomePhotoRetake), Do: func() {
			api.SelfRelease()
			menu.Refresh()
		}},
		menu.BackItem(), menu.CloseItem(),
	}
}

// frameImage is a frame (Y Cb Cr packed, 3 bytes a pixel) as an image.
func frameImage(f codec.Frame) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, f.Width, f.Height))
	for i := 0; i < f.Width*f.Height && 3*i+2 < len(f.Data); i++ {
		r, g, b := color.YCbCrToRGB(f.Data[3*i], f.Data[3*i+1], f.Data[3*i+2])
		img.Pix[4*i], img.Pix[4*i+1], img.Pix[4*i+2], img.Pix[4*i+3] = r, g, b, 255
	}
	return img
}
