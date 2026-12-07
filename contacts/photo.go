package contacts

import (
	"bytes"
	"encoding/base64"
	"hash/crc32"
	"image"
	_ "image/gif" // the pictures cards have
	"image/jpeg"
	_ "image/png"
	"log"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/image/draw"
)

// PhotoTag names the picture on the person's card as it is ("": none): it
// changes when the picture does.
func (p *Person) PhotoTag() string { return p.photoTag }

// photoTag is the tag of the card's PHOTO when it is the picture itself
// (inline; a link to one is not fetched).
func (c *card) photoTag() string {
	pr, ok := c.photo()
	if !ok {
		return ""
	}
	return strconv.FormatUint(uint64(crc32.ChecksumIEEE([]byte(pr.value))), 36)
}

func (c *card) photo() (prop, bool) {
	for _, pr := range c.props {
		if pr.name != "PHOTO" {
			continue
		}
		enc := strings.ToLower(pr.param("ENCODING"))
		if enc == "b" || enc == "base64" || strings.HasPrefix(strings.ToLower(pr.value), "data:") {
			return pr, true
		}
	}
	return prop{}, false
}

// photoData is the card's picture (vCard 2.1 and 3.0: ENCODING=b or
// BASE64; 4.0: a data: URI).
func (c *card) photoData() []byte {
	pr, ok := c.photo()
	if !ok {
		return nil
	}
	v := pr.value
	if strings.HasPrefix(strings.ToLower(v), "data:") {
		_, v, _ = strings.Cut(v, ",")
	}
	v = strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			return -1
		}
		return r
	}, v)
	b, err := base64.StdEncoding.DecodeString(v)
	if err != nil {
		b, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(v, "="))
	}
	if err != nil {
		return nil
	}
	return b
}

// SetPhoto puts a picture (JPEG, SquarePhoto's; nil: none) on the card,
// written as it is saved (the card's PHOTO; the system book's picture).
func (p *Person) SetPhoto(jpeg []byte) {
	b := append([]byte{}, jpeg...)
	p.newPhoto = &b
}

// writePhoto replaces the card's pictures with data (none: empty).
func writePhoto(c *card, data []byte) {
	c.drop(func(pr prop) bool { return pr.name == "PHOTO" })
	if len(data) > 0 {
		c.props = append(c.props, prop{name: "PHOTO", params: ";ENCODING=b;TYPE=JPEG", value: base64.StdEncoding.EncodeToString(data)})
	}
}

// PhotoSide is a card's picture's side as Say writes it (SquarePhoto).
const PhotoSide = 512

// SquarePhoto is a picture (JPEG, PNG, GIF) made a card's: its middle
// square, PhotoSide pixels, JPEG; nil: not a picture.
func SquarePhoto(data []byte) []byte {
	img := cut(data, PhotoSide, PhotoSide)
	if img == nil {
		return nil
	}
	return squareJPEG(img)
}

// SquareOf is a picture (a camera's frame) made a card's, as SquarePhoto.
func SquareOf(img image.Image) []byte {
	if img = cutImage(img, PhotoSide, PhotoSide); img == nil {
		return nil
	}
	return squareJPEG(img)
}

func squareJPEG(img image.Image) []byte {
	var b bytes.Buffer
	if jpeg.Encode(&b, img, &jpeg.Options{Quality: 85}) != nil {
		return nil
	}
	return b.Bytes()
}

// The system book's pictures are tagged by how often Say changed each (the
// book says only that a card has one): a picture written is drawn anew.
var osPhotos struct {
	sync.Mutex
	gen map[string]int
}

func osPhotoTag(id string) string {
	osPhotos.Lock()
	defer osPhotos.Unlock()
	return "os" + strconv.Itoa(osPhotos.gen[id])
}

func newOSPhotoTag(id string) string {
	osPhotos.Lock()
	if osPhotos.gen == nil {
		osPhotos.gen = map[string]int{}
	}
	osPhotos.gen[id]++
	osPhotos.Unlock()
	return osPhotoTag(id)
}

var photos struct {
	sync.Mutex
	kept map[string]image.Image // by UID, tag and size
}

// Photo is the picture on the card uid, w x h pixels (its middle in that
// shape, scaled), nil: none. Kept once made.
func (s *Store) Photo(uid string, w, h int) image.Image {
	p := s.Snapshot().ByUID(uid)
	if p == nil || p.photoTag == "" || w <= 0 || h <= 0 || w > 1024 || h > 1024 {
		return nil
	}
	key := uid + "\x00" + p.photoTag + "\x00" + strconv.Itoa(w) + "x" + strconv.Itoa(h)
	photos.Lock()
	img, ok := photos.kept[key]
	photos.Unlock()
	if ok {
		return img
	}
	data := s.photoData(p)
	img = cut(data, w, h)
	log.Printf("[debug] photo of %s (%s): %d bytes, decoded %v", uid, p.photoTag, len(data), img != nil) // DEBUG-TEMP: phone's pictures
	photos.Lock()
	if photos.kept == nil || len(photos.kept) >= 512 {
		photos.kept = map[string]image.Image{}
	}
	photos.kept[key] = img
	photos.Unlock()
	return img
}

// photoData is a person's picture as their card keeps it (nil: none).
func (s *Store) photoData(p *Person) []byte {
	switch {
	case p.photoTag == "":
		return nil
	case p.osPhoto:
		return readOSPhoto(p.UID)
	case p.c != nil:
		return p.c.photoData()
	}
	return nil
}

// cut is the picture's middle in the shape of w x h, scaled to it (nil:
// not a picture).
func cut(data []byte, w, h int) image.Image {
	if len(data) == 0 {
		return nil
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	return cutImage(src, w, h)
}

// cutImage is src's middle in the shape of w x h, scaled to it.
func cutImage(src image.Image, w, h int) image.Image {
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

// Initials are the person's for a picture-less card: the first letters of
// the given and family names (or of the name shown, its first two words).
func (p *Person) Initials() string {
	first := func(s string) string {
		for _, r := range strings.TrimSpace(s) {
			return strings.ToUpper(string(r))
		}
		return ""
	}
	if in := first(p.Given) + first(p.Family); in != "" {
		return in
	}
	words := strings.Fields(p.Name())
	if len(words) == 0 {
		words = strings.Fields(p.Nick)
	}
	in := ""
	for i := 0; i < len(words) && i < 2; i++ {
		in += first(words[i])
	}
	return in
}
