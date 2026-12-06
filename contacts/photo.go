package contacts

import (
	"bytes"
	"encoding/base64"
	"hash/crc32"
	"image"
	_ "image/gif" // the pictures cards have
	_ "image/jpeg"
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
	var data []byte
	switch {
	case p.osPhoto:
		data = readOSPhoto(uid)
	case p.c != nil:
		data = p.c.photoData()
	}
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
