package home

import (
	"image"
	"image/color"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/svanichkin/say/codec"
	"github.com/svanichkin/say/contacts"
	"github.com/svanichkin/say/core/menu"
	"github.com/svanichkin/say/core/selfview"
	"github.com/svanichkin/say/lang"
)

// photoMenu: the person's picture (their card's first item opens it): a
// file chosen for it (the screen's own chooser, else its path typed), one
// taken by our camera (shotMenu), and, while there is one, − under the line taking
// it off the card. A picture put on goes back to the card.
func (a *App) photoMenu(uid string) []menu.Item {
	p := a.store.Snapshot().ByUID(uid)
	if p == nil {
		return []menu.Item{menu.BackItem(), menu.CloseItem()}
	}
	items := []menu.Item{
		{Key: "file", Field: &menu.Field{Placeholder: lang.T(lang.HomePhotoFile), Choose: "image", Submit: func(path string) {
			a.putPhotoFile(uid, path, "file")
		}}, Open: func() []menu.Item { return a.browsePictures(uid, fsRoot()) }, Enter: func() {
			a.newBrowse()
			menu.Get().Descend(pathKeys(picturesDir()))
		}},
		{Key: "camera", Text: lang.T(lang.HomePhotoCamera), Camera: true, Open: func() []menu.Item { return a.shotMenu(uid) },
			Enter: func() { selfview.SetPlain(true) }, Leave: func() { selfview.SetPlain(false) }},
	}
	if p.PhotoTag() != "" {
		items = append(items, deleteItem(func() { a.putPhoto(uid, nil) }))
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

// browsePictures is a folder's folders and pictures, for a screen without
// a chooser of its own: going into a folder opens it, Enter on a picture
// puts it on the card; < goes back up, x back to the picture's menu.
func (a *App) browsePictures(uid, dir string) []menu.Item {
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
		items = append(items, menu.Item{Key: "dir:" + name, Text: name, Start: onWay, Open: func() []menu.Item { return a.browsePictures(uid, sub) }})
	}
	for _, name := range list.pictures {
		if strings.HasPrefix(name, ".") {
			continue
		}
		path := filepath.Join(dir, name)
		items = append(items, menu.Item{Key: "pic:" + name, Text: name, Do: func() { a.putPhotoFile(uid, path, "pic:"+name) }})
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
func (a *App) putPhotoFile(uid, path, key string) {
	data, err := os.ReadFile(expandHome(strings.TrimSpace(path)))
	jpeg := contacts.SquarePhoto(data)
	if err != nil || jpeg == nil {
		log.Printf("[contacts] no picture in %q: %v", path, err)
		menu.Get().Blink(key)
		return
	}
	a.putPhoto(uid, jpeg)
}

// putPhoto writes the picture (nil: none) on the card and goes back to it.
func (a *App) putPhoto(uid string, jpeg []byte) {
	log.Printf("[contacts] a picture of %d bytes for %s", len(jpeg), uid) // DEBUG-TEMP: a card's picture
	a.updater(uid)(func(p *contacts.Person) { p.SetPhoto(jpeg) })
	menu.Get().BackTo("photo")
}

// shotMenu: a picture taken by our camera for the card: our video over
// the column (the camera as it is, its middle square kept: selfview's
// SetPlain), Take; a frame taken, held in the video: ✓ Save (on the card,
// back to it) or Retake (the camera again). Leaving keeps nothing.
func (a *App) shotMenu(uid string) []menu.Item {
	if !selfview.Taken() {
		return []menu.Item{
			{Key: "shoot", Text: lang.T(lang.HomePhotoShoot), Do: func() {
				if _, ok := selfview.Take(); !ok {
					menu.Get().Flash("shoot", lang.T(lang.HomePhotoNoCamera))
					return
				}
				menu.Refresh()
			}},
			menu.BackItem(), menu.CloseItem(),
		}
	}
	mark, colour := menu.OnOff(true)
	return []menu.Item{
		{Key: "save", Text: lang.T(lang.HomePhotoSave), Mark: mark, MarkColour: colour, Do: func() {
			f, ok := selfview.Take() // the one held
			if !ok {
				return
			}
			x, y, side := selfview.Square(f.Width, f.Height)
			img := frameImage(f).(*image.RGBA).SubImage(image.Rect(x, y, x+side, y+side))
			if jpeg := contacts.SquareOf(img); jpeg != nil {
				a.putPhoto(uid, jpeg)
			}
		}},
		{Key: "retake", Text: lang.T(lang.HomePhotoRetake), Do: func() {
			selfview.Release()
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
