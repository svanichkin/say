package ui

import (
	"fmt"
	"github.com/svanichkin/say/hud"
	"hash/crc32"
	"image"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/svanichkin/say/core/menu"
	"github.com/svanichkin/say/look"
)

// A person's row on the home screen (an item with an Avatar) runs across
// its column: the mark at the left, the name after it (where a mark would
// be when it has none), the picture at the right, homeAvatarCols cells: a
// blank one and three for it (the window draws it there, OSC 5582: by the
// golden ratio, its corners round; a terminal shows the initials).
const homeAvatarCols = 4

var homePhotos struct {
	sync.Mutex
	by map[string]*menu.Avatar // the avatars marked, by their key
}

// homeAvatarOn reports whether the item's row is drawn with its picture
// (not a field typed in).
func homeAvatarOn(it HomeItem) bool { return it.Avatar != nil && it.Field == nil && !it.Picture }

// homeAvatarWidth is the cells the picture adds to the item's text.
func homeAvatarWidth(it HomeItem) int {
	if !homeAvatarOn(it) {
		return 0
	}
	if homeMark(it) == "" {
		return homeAvatarCols + 2 // the name where a mark's would be
	}
	return homeAvatarCols
}

// homeAvatarText is where the item's text begins in its block from l.
func homeAvatarText(it HomeItem, l int) int {
	if homeMark(it) == "" {
		return l + 2
	}
	return l
}

// writeHomeAvatar marks (the window) or writes (a terminal) the item's
// picture in the three cells from col on row: c its box's and initials'
// colour.
func writeHomeAvatar(out *strings.Builder, it HomeItem, row, col, cols int, style string, c [3]int) {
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
		homePut(out, row, col+3-hud.TextWidth(initials), cols, initials, style)
		return
	}
	fmt.Fprintf(out, "\x1b]5582;%d;%d;3;1;%s;%d;%d;%d;%s\x07", row, col+home.shift, photoKey(a), c[0], c[1], c[2], initials)
}

// photoKey names the avatar's picture for the window (PixelPhoto; "":
// none), kept to be found by it.
func photoKey(a *menu.Avatar) string {
	if a.Tag == "" {
		return ""
	}
	key := strconv.FormatUint(uint64(crc32.ChecksumIEEE([]byte(a.UID+"\x00"+a.Tag))), 36)
	homePhotos.Lock()
	if homePhotos.by == nil || len(homePhotos.by) > 1024 {
		homePhotos.by = map[string]*menu.Avatar{}
	}
	homePhotos.by[key] = a
	homePhotos.Unlock()
	return key
}

// homeSpan is the rows an item takes in a column width cells wide: one; a
// person's picture (Picture), a circle as wide as the column (a cell half
// as wide as tall: half as many rows) and a row's gap, half above and half
// below in the window (a terminal: below).
func homeSpan(it HomeItem, width int) int {
	if !it.Picture || width < 0 {
		return 1
	}
	if pixelMode {
		return (width+1)/2 + 1
	}
	return homeCircleRows(width)
}

// homeCircleRows is the rows a terminal's circle width cells wide takes:
// an odd count (its middle a row's middle, where the initials stand), two
// pixels a row.
func homeCircleRows(width int) int {
	return (width+1)/2 | 1
}

// homePictureWidth is a column's width with a person's picture in a
// terminal: the initials' parity, so that they stand in the circle's very
// middle (a cell is a pixel across).
func homePictureWidth(items []HomeItem, w int) int {
	for _, it := range items {
		if it.Picture && it.Avatar != nil && it.Avatar.Tag == "" && !pixelMode && (w-hud.TextWidth(it.Avatar.Initials))%2 != 0 {
			return w + 1
		}
	}
	return w
}

// writeHomePicture draws a person's picture (an item of its own) over
// span rows from row, width cells from col, between top and bottom: the
// window marks it (OSC 5582 with its rows: a circle; only when it begins
// on the screen); a terminal draws the rows it has there in half
// blocks, a cell two pixels tall, on plate (nil: the terminal's own
// background); without a picture, a dim circle of c, the initials in c.
func writeHomePicture(out *strings.Builder, it HomeItem, row, col, width, span, top, bottom, cols int, c [3]int, plate *[3]int) {
	a := it.Avatar
	if a == nil || row > bottom || row+span-1 < top {
		return
	}
	initials := strings.Map(func(r rune) rune {
		if r == ';' || r < ' ' || r == 0x7f {
			return -1
		}
		return r
	}, a.Initials)
	if pixelMode {
		// the window cuts it to its column's frame, as video is
		fmt.Fprintf(out, "\x1b]5582;%d;%d;%d;%d;%s;%d;%d;%d;%s\x07", row, col+home.shift, width, span, photoKey(a), c[0], c[1], c[2], initials)
		return
	}
	// The circle in pixels (a cell's width, half its height), its middle
	// the middle of the initials' cells: their row's (k), across where
	// they stand (ix), so that they sit in it straight.
	rows := homeCircleRows(width)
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
	frame := look.PictureTextFrame(width, rows, menu.Photo(a, width*4, width*4), back, dim)
	at := col + home.shift
	r := float64(width*4) / 2 // the circle in the cells' pixels, 4 x 8 a cell
	for y := max(0, top-row); frame != nil && y < rows && row+y <= bottom; y++ {
		dy := math.Max(0, math.Abs(float64(rows*4)-float64(8*y+4))-4) // the band's nearest to the middle
		if dy >= r {
			continue
		}
		half := math.Sqrt(r*r - dy*dy)
		x0 := max(int((r-half)/4), max(0, 1-at))
		x1 := min(int(math.Ceil((r+half)/4)), width, cols-at+1)
		if x1 > x0 {
			writeTextFrameRegion(out, frame, row+y, at+x0, x0, y, x1-x0, 1, nil)
		}
	}
	if ix := (width - hud.TextWidth(initials)) / 2; frame != nil && initials != "" && row+k <= bottom && row+k >= top {
		// The initials in the circle's middle (the column as wide as needs:
		// homePictureWidth), on the cells' own colour there.
		o := 3 * (k*frame.Cols + ix)
		r, g, b := videoDisplayRGB(frame.BgYCbCr[o], frame.BgYCbCr[o+1], frame.BgYCbCr[o+2]) // as the cells are shown
		homePut(out, row+k, col+ix, cols, initials, homeBg([3]int{r, g, b})+homeFg(c))
	}
}

// homeBg is a background of c.
func homeBg(c [3]int) string {
	if ansiColors() {
		return "\x1b[" + string(appendANSIBg(nil, ansiPalette[nearestPlain(c[0], c[1], c[2], 16)])) + "m"
	}
	return fmt.Sprintf("\x1b[48;2;%d;%d;%dm", c[0], c[1], c[2])
}

// PixelPhoto is the picture an avatar's mark names, w x h (nil: none).
func PixelPhoto(key string, w, h int) image.Image {
	homePhotos.Lock()
	a := homePhotos.by[key]
	homePhotos.Unlock()
	return menu.Photo(a, w, h)
}

// A call's row (an item with an Icon) runs across its column too: its text
// at the left, its icon at the right, the font's own character (📞 a voice
// call, 📽 a video call, 👻 one in ghost mode), two cells after a blank one.
const homeIconCols = 3

var homeIconRunes = map[string]string{"phone": "📞", "video": "📽", "ghost": "👻", "copy": menu.Clipboard}

// homeTermIcons are the icons in a terminal: text characters a cell wide
// (its own font draws emoji as pictures of their own).
var homeTermIcons = map[string]string{"phone": "✆", "video": "▶", "ghost": "⊘", "copy": menu.Clipboard}

// homeIconWidth is the cells the icon adds to the item's text.
func homeIconWidth(it HomeItem) int {
	if homeIconRunes[it.Icon] == "" {
		return 0
	}
	return homeIconCols
}

// writeHomeIcon writes the item's icon in the two cells from col on row
// (a terminal's in the second).
func writeHomeIcon(out *strings.Builder, it HomeItem, row, col, cols int, style string) {
	if !pixelMode {
		if ic := homeTermIcons[it.Icon]; ic != "" {
			homePut(out, row, col+1, cols, ic, style)
		}
		return
	}
	if ic := homeIconRunes[it.Icon]; ic != "" {
		homePut(out, row, col, cols, ic, style)
	}
}

// homeIconCol is an icon's slot start in a column at left. With text the
// icon stays at the right; alone, it is centred in the column (the terminal
// writer adds one blank cell before the icon itself).
func homeIconCol(it HomeItem, text string, left, width int) int {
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

// homeArrowOn reports whether the item's row has its >.
func homeArrowOn(it HomeItem) bool {
	return it.Open != nil && !it.Leaf && it.Field == nil && !it.Off && !it.Back && !it.Close && !it.Bottom &&
		homeIconRunes[it.Icon] == "" && it.Avatar == nil
}

// homeArrowWidth is the cells the > adds to the item's text.
func homeArrowWidth(it HomeItem) int {
	if homeArrowOn(it) {
		return homeArrowCols
	}
	return 0
}

// writeHomeDash marks a dashed line along the top of row across cols cells
// from col (the window draws it between the rows; a terminal's is its
// frame's, homeLines): a block of the menu set apart from those above it.
func writeHomeDash(out *strings.Builder, row, col, cells int, c [3]int) {
	if !pixelMode {
		return
	}
	fmt.Fprintf(out, "\x1b]5583;%d;%d;%d;%d;%d;%d\x07", row, col+home.shift, cells, c[0], c[1], c[2])
}

// homeChoices reports whether a column is one of choices (an item ticked
// or switched): its items from the left, the names in line under the
// marks (homeChoiceX).
func homeChoices(items []HomeItem) bool {
	for _, it := range items {
		if it.Tick || it.Mark != "" {
			return true
		}
	}
	return false
}

// homeChoiceX is where a choice's text begins in its block from l (ok
// false: not one, the line's own items and fields stay centred).
func homeChoiceX(it HomeItem, l int) (int, bool) {
	if it.Field != nil || it.Back || it.Close || it.Bottom {
		return 0, false
	}
	if homeMark(it) == "" {
		return l + 2, true
	}
	return l, true
}
