package ui

import (
	"fmt"
	"hash/crc32"
	"image"
	"strconv"
	"strings"
	"sync"

	"github.com/svanichkin/say/core/menu"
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
func homeAvatarOn(it HomeItem) bool { return it.Avatar != nil && it.Field == nil }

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
		if displayWidth(initials) > 3 {
			initials = truncateWidth(initials, 3)
		}
		homePut(out, row, col+3-displayWidth(initials), cols, initials, style)
		return
	}
	key := ""
	if a.Tag != "" {
		key = strconv.FormatUint(uint64(crc32.ChecksumIEEE([]byte(a.UID+"\x00"+a.Tag))), 36)
		homePhotos.Lock()
		if homePhotos.by == nil || len(homePhotos.by) > 1024 {
			homePhotos.by = map[string]*menu.Avatar{}
		}
		homePhotos.by[key] = a
		homePhotos.Unlock()
	}
	fmt.Fprintf(out, "\x1b]5582;%d;%d;3;%s;%d;%d;%d;%s\x07", row, col+home.shift, key, c[0], c[1], c[2], initials)
}

// PixelPhoto is the picture an avatar's mark names, w x h (nil: none).
func PixelPhoto(key string, w, h int) image.Image {
	homePhotos.Lock()
	a := homePhotos.by[key]
	homePhotos.Unlock()
	return menu.Photo(a, w, h)
}

// A call's row (an item with an Icon) runs across its column too: its text
// at the left, its icon at the right, the font's own character (📞 a call,
// 👻 one in ghost mode), two cells after a blank one.
const homeIconCols = 3

var homeIconRunes = map[string]string{"phone": "📞", "ghost": "👻"}

// homeIconWidth is the cells the icon adds to the item's text.
func homeIconWidth(it HomeItem) int {
	if homeIconRunes[it.Icon] == "" {
		return 0
	}
	return homeIconCols
}

// writeHomeIcon writes the item's icon in the two cells from col on row.
func writeHomeIcon(out *strings.Builder, it HomeItem, row, col, cols int, style string) {
	if ic := homeIconRunes[it.Icon]; ic != "" {
		homePut(out, row, col, cols, ic, style)
	}
}
