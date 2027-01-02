package ui

import (
	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/hud"
	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/say/photo"
	"hash/crc32"
	"image"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/saycore/api"
)

// A person's row on the home screen (an item with an Avatar) runs across
// its column: the mark at the left, the name after it (where a mark would
// be when it has none), the picture at the right, homeAvatarCols cells: a
// blank one and three for it (the window draws it there, marked on the grid: in the
// shape people are shown in; a terminal shows the initials).
const homeAvatarCols = 4

var homePhotos struct {
	sync.Mutex
	by map[string]*api.Avatar // the avatars marked, by their key
}

// homeAvatarOn reports whether the item's row is drawn with its picture
// (not a field typed in).
func homeAvatarOn(it menus.Item) bool { return it.Avatar != nil && it.Field == nil && !it.Picture }

// homeAvatarWidth is the cells the picture adds to the item's text.
func homeAvatarWidth(it menus.Item) int {
	if !homeAvatarOn(it) {
		return 0
	}
	if model.Mark(it) == "" {
		return homeAvatarCols + 2 // the name where a mark's would be
	}
	return homeAvatarCols
}

// homeAvatarText is where the item's text begins in its block from l.
func homeAvatarText(it menus.Item, l int) int {
	if model.Mark(it) == "" {
		return l + 2
	}
	return l
}

// writeHomeAvatar marks (the window) or writes (a terminal) the item's
// picture in the three cells from col on row: c its box's and initials'
// colour.
func writeHomeAvatar(cv *canvas, it menus.Item, row, col, cols int, style ink, c [3]int) {
	a := it.Avatar
	initials := strings.Map(func(r rune) rune {
		if r == ';' || r < ' ' || r == 0x7f {
			return -1
		}
		return r
	}, a.Initials)
	if !pixelMode {
		if hud.TextWidth(initials) > 3 {
			initials = hud.TextTruncate(initials, 3)
		}
		homePut(cv, row, col+3-hud.TextWidth(initials), cols, initials, style)
		return
	}
	face := look.FaceOf(a.UID)
	ratio, round := face.Shape(look.Golden, 50)
	cv.g.MarkAvatar(cells.Avatar{Edge: face.Edge(), Shine: look.Shine{Noise: face.Shine().Noise}, Row: row - 1, Col: col + cv.shift - 1, Cols: 3, Rows: 1, Ratio: ratio, Round: round, Key: photoKey(a), Initials: initials, Colour: rgb(c)})
}

// photoKey names the avatar's picture for the window (PixelPhoto; "":
// none), kept to be found by it.
func photoKey(a *api.Avatar) string {
	if a.Tag == "" {
		return ""
	}
	key := strconv.FormatUint(uint64(crc32.ChecksumIEEE([]byte(a.UID+"\x00"+a.Tag))), 36)
	homePhotos.Lock()
	if homePhotos.by == nil || len(homePhotos.by) > 1024 {
		homePhotos.by = map[string]*api.Avatar{}
	}
	homePhotos.by[key] = a
	homePhotos.Unlock()
	return key
}

// span is the rows an item takes in a column width cells wide: one; a
// person's picture (Picture), as wide as the column in the shape people are
// shown in (its own: a circle; a cell half as wide as tall: half as many
// rows) and a row's gap, half above and half below in the window (a
// terminal: below).
func (layout homeLayout) span(it menus.Item, width int) int {
	if !pixelMode && it.Picture && it.Avatar != nil && it.Avatar.UID == menus.MenuQR && layout.termQR.rows > 0 {
		return layout.termQR.rows
	}
	if !it.Picture || width < 0 {
		return 1
	}
	if pixelMode {
		ratio, _ := homePictureShape(it.Avatar)
		return int(math.Ceil(float64(width)/2/max(1, ratio))) + 1 // a tall one as high as a square, narrower
	}
	return homePictureRows(it.Avatar, width)
}

// homeFace is how the person with that picture is shown (nil: as everyone).
func homeFace(a *api.Avatar) look.Face {
	if a == nil {
		return look.FaceNow()
	}
	if a.UID == menus.MenuQR {
		return look.Face{Chosen: true, Form: look.FormSquare}
	}
	return look.FaceOf(a.UID)
}

// homePictureShape is the shape of a person's picture on its own.
func homePictureShape(a *api.Avatar) (ratio float64, round int) { return homeFace(a).Shape(1, 100) }

// homePictureCols is the cells a terminal's picture takes across a column
// width wide: a tall one fewer (it is as high as a square), by an even
// number: its middle the column's.
func homePictureCols(a *api.Avatar, width int) int {
	ratio, _ := homePictureShape(a)
	return width - 2*int(float64(width)*(1-min(1, ratio))/2)
}

// homePictureRows is the rows a terminal's picture width cells wide takes:
// an odd count (its middle a row's middle, where the initials stand), two
// pixels a row.
func homePictureRows(a *api.Avatar, width int) int {
	ratio, _ := homePictureShape(a)
	return int(math.Ceil(float64(homePictureCols(a, width))/2/ratio)) | 1
}

// homePictureWidth is a column's width with a person's picture in a
// terminal: the initials' parity, so that they stand in the circle's very
// middle (a cell is a pixel across).
func homePictureWidth(items []menus.Item, w int) int {
	for _, it := range items {
		if it.Picture && it.Avatar != nil && it.Avatar.Tag == "" && !pixelMode && (w-hud.TextWidth(it.Avatar.Initials))%2 != 0 {
			return w + 1
		}
	}
	return w
}

// homeMoving: the home screen drawn now has a picture in motion, in a
// terminal (the renderer's alone).
var homeMoving bool

// writePicture draws a person's picture (an item of its own) over
// span rows from row, width cells from col, between top and bottom: the
// window marks it (marked on the grid with its rows; only when it begins
// on the screen); a terminal draws the rows it has there in half
// blocks, a cell two pixels tall, on plate (nil: the terminal's own
// background); without a picture, a dim circle of c, the initials in c.
func (layout homeLayout) writePicture(cv *canvas, it menus.Item, row, col, width, span, top, bottom, cols int, c [3]int, plate *[3]int) {
	a := it.Avatar
	if a == nil || row > bottom || row+span-1 < top {
		return
	}
	if !pixelMode && a.UID == menus.MenuQR {
		layout.termQR.draw(cv, row, col, width, span, top, bottom)
		return
	}
	if it.Busy { // another one being put: the turning sign in its place
		a = &api.Avatar{UID: a.UID, Initials: model.Turning()}
	}
	face := homeFace(a)
	initials := strings.Map(func(r rune) rune {
		if r == ';' || r < ' ' || r == 0x7f {
			return -1
		}
		return r
	}, a.Initials)
	if pixelMode {
		// the window cuts it to its column's frame, as video is
		ratio, round := homePictureShape(a)
		cv.g.MarkAvatar(cells.Avatar{Edge: face.Edge(), Shine: face.Shine(), Row: row - 1, Col: col + cv.shift - 1, Cols: width, Rows: span, Ratio: ratio, Round: round, Key: photoKey(a), Initials: initials, Colour: rgb(c)})
		return
	}
	// The circle in pixels (a cell's width, half its height), its middle
	// the middle of the initials' cells: their row's (k), across where
	// they stand (ix), so that they sit in it straight.
	rows := homePictureRows(a, width)
	full := width
	width = homePictureCols(a, full)
	col += (full - width) / 2
	k := rows / 2    // the middle row
	if a.Tag != "" { // a picture: no initials over it
		initials = ""
	}
	dim := [3]int{c[0] * 3 / 10, c[1] * 3 / 10, c[2] * 3 / 10}
	back := [3]int{}
	if plate != nil {
		back = *plate
	}
	// Drawn as video is (look's cells), the rows on the screen; only the
	// cells the circle touches: round it the plate (or the screen) stays
	// as it is drawn, not as video's colours show it.
	ratio, round := homePictureShape(a)
	w := float64(width * 4) // the picture in the cells' pixels, 4 x 8 a cell
	h := w / ratio
	dressed := suitNow(face.Edge(), face.Shine(), round, true)
	homeMoving = homeMoving || dressed.at > 0
	frame := pictureTextFrame(width, rows, photo.Of(a, int(w), int(h)), int(h), dressed, back, dim)
	at := col + cv.shift
	r := hud.Radius(w, h, round)
	for y := max(0, top-row); frame != nil && y < rows && row+y <= bottom; y++ {
		dy := math.Max(0, math.Abs(float64(rows*4)-float64(8*y+4))-4) // the band's nearest to the middle
		if dy >= h/2 {
			continue
		}
		half := w / 2
		if past := dy - (h/2 - r); past > 0 { // among the round corners
			half -= r - math.Sqrt(max(0, r*r-past*past))
		}
		x0 := max(int((w/2-half)/4), max(0, 1-at))
		x1 := min(int(math.Ceil((w/2+half)/4)), width, cols-at+1)
		if x1 > x0 {
			writeTextFrameRegion(cv, frame, row+y, at+x0, x0, y, x1-x0, 1)
		}
	}
	if ix := (width - hud.TextWidth(initials)) / 2; frame != nil && initials != "" && row+k <= bottom && row+k >= top {
		// The initials in the circle's middle (the column as wide as needs:
		// homePictureWidth), on the cells' own colour there.
		o := 3 * (k*frame.Cols + ix)
		r, g, b := videoDisplayRGB(frame.BgYCbCr[o], frame.BgYCbCr[o+1], frame.BgYCbCr[o+2]) // as the cells are shown
		homePut(cv, row+k, col+ix, cols, initials, homeBg([3]int{r, g, b}).then(homeFg(c)))
	}
}

// homeBg is a background of c.
func homeBg(c [3]int) ink {
	if ansiColors() {
		return ansiBgInk(nearestPlain(c[0], c[1], c[2], 16))
	}
	return bgInk(c)
}

// PixelPhoto is the picture an avatar's mark names, w x h (nil: none).
func PixelPhoto(key string, w, h int) image.Image {
	homePhotos.Lock()
	a := homePhotos.by[key]
	homePhotos.Unlock()
	return photo.Of(a, w, h)
}

// A call's row (an item with an Icon) runs across its column too: its text
// at the left, its icon at the right, the font's own character (📞 a voice
// call, 📽 a video call, 👻 one in ghost mode), two cells after a blank one.
const homeIconCols = 3

var homeIconRunes = map[string]string{"phone": "📞", "video": "📽", "ghost": "👻", "copy": model.Copy, "copy-link": model.Copy, "share": "↗", "qrcode": "▦", "add-link": "+", "links": "☰"}

// homeTermIcons are the icons in a terminal: text characters a cell wide
// (its own font draws emoji as pictures of their own).
var homeTermIcons = map[string]string{"phone": "✆", "video": "▶", "ghost": "⊘", "copy": model.Copy, "copy-link": model.Copy, "share": "↗", "qrcode": "▦", "add-link": "+", "links": "☰"}

// homeIconWidth is the cells the icon adds to the item's text.
func homeIconWidth(it menus.Item) int {
	if it.Bottom || homeIconRunes[it.Icon] == "" {
		return 0
	}
	return homeIconCols
}

// writeHomeIcon writes the item's icon in the two cells from col on row
// (a terminal's in the second).
func writeHomeIcon(cv *canvas, it menus.Item, row, col, cols int, style ink) {
	if it.Busy { // what it gives being made: turning
		homePut(cv, row, col+1, cols, model.Turning(), style)
		return
	}
	if !pixelMode {
		if ic := homeTermIcons[it.Icon]; ic != "" {
			homePut(cv, row, col+1, cols, ic, style)
		}
		return
	}
	if ic := homeIconRunes[it.Icon]; ic != "" {
		homePut(cv, row, col, cols, ic, style)
	}
}

// homeIconCol is an icon's slot start in a column at left. With text the
// icon stays at the right; alone, it is centred in the column (the terminal
// writer adds one blank cell before the icon itself).
func homeIconCol(it menus.Item, text string, left, width int) int {
	if text != "" {
		return left + width - 2
	}
	if !pixelMode {
		w := hud.TextWidth(homeTermIcons[it.Icon])
		return left + (width-w)/2 - 1
	}
	w := homeIconCols - 1 // the pixel font's two-cell glyph, without its label spacer
	return left + (width-w)/2
}

// A row that opens a column of its own and has nothing at its right
// already (a picture, a call's icon) runs across its column too: its text
// at the left, > at the right (as < goes back), after a blank cell.
const homeArrowCols = 2

// homeArrowWidth is the cells the > adds to the item's text.
func homeArrowWidth(it menus.Item) int {
	if model.OpensFurther(it) {
		return homeArrowCols
	}
	return 0
}

// homeChoices reports whether a column is one of choices (an item ticked
// or switched): its items from the left, the names in line under the
// marks (homeChoiceX).
func homeChoices(items []menus.Item) bool {
	for _, it := range items {
		if it.Tick || it.State != "" || it.Act == menus.ActSave {
			return true
		}
	}
	return false
}

// homeChoiceX is where a choice's text begins in its block from l (ok
// false: not one, the line's own items and fields stay centred).
func homeChoiceX(it menus.Item, l int) (int, bool) {
	if it.Field != nil || it.Back || it.Close || it.Bottom {
		return 0, false
	}
	if model.Mark(it) == "" {
		return l + 2, true
	}
	return l, true
}

// PixelPhotoData returns the encoded picture for a separate pixel window.
func PixelPhotoData(key string) []byte {
	homePhotos.Lock()
	a := homePhotos.by[key]
	homePhotos.Unlock()
	if a == nil {
		return nil
	}
	return menus.Photo(a.UID, a.Tag)
}
