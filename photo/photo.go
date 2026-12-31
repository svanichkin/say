// Package photo is people's pictures as Say shows them: the card's (as the
// card has it, menus.Photo), its middle in the shape asked,
// scaled to it. Round corners and circles are the screens' own.
package photo

import (
	"bytes"
	"image"
	_ "image/gif" // the pictures cards have
	_ "image/jpeg"
	_ "image/png"
	"sync"

	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"
	"golang.org/x/image/draw"
)

type key struct {
	uid, tag string
	w, h     int
}

var kept struct {
	sync.Mutex
	by map[key]image.Image
}

// Of is the avatar's picture, w x h pixels (nil: none, its initials are
// shown), kept once made: one its card did not give this time is asked for
// again the next.
func Of(a *api.Avatar, w, h int) image.Image {
	if a == nil || a.Tag == "" || w <= 0 || h <= 0 {
		return nil
	}
	return FromBytes(a.UID, a.Tag, w, h, func() []byte { return menus.Photo(a.UID, a.Tag) })
}

// FromBytes uses the same crop and cache for pictures sent to a pixel window.
func FromBytes(uid, tag string, w, h int, data func() []byte) image.Image {
	k := key{uid, tag, w, h}
	kept.Lock()
	img, ok := kept.by[k]
	kept.Unlock()
	if ok {
		return img
	}
	if src, _, err := image.Decode(bytes.NewReader(data())); err == nil {
		if uid == menus.PairingQR {
			dst := image.NewRGBA(image.Rect(0, 0, w, h))
			draw.NearestNeighbor.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
			img = dst
		} else {
			img = cut(src, w, h)
		}
	}
	if img == nil {
		return nil
	}
	kept.Lock()
	if kept.by == nil || len(kept.by) >= 512 {
		kept.by = map[key]image.Image{}
	}
	kept.by[k] = img
	kept.Unlock()
	return img
}

// cut is src's middle in the shape of w x h, scaled to it (nil: none).
func cut(src image.Image, w, h int) image.Image {
	b := src.Bounds()
	cw, ch := b.Dx(), b.Dx()*h/w // as wide as the picture, or as tall
	if ch > b.Dy() {
		cw, ch = b.Dy()*w/h, b.Dy()
	}
	if cw <= 0 || ch <= 0 {
		return nil
	}
	at := image.Pt(b.Min.X+(b.Dx()-cw)/2, b.Min.Y+(b.Dy()-ch)/2)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, image.Rectangle{Min: at, Max: at.Add(image.Pt(cw, ch))}, draw.Src, nil)
	return dst
}
