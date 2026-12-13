//go:build linux && !android && cgo

package gtk

/*
#include "say_gtk.h"
*/
import "C"

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"unsafe"

	"github.com/svanichkin/say/desk/paint"
	"github.com/svanichkin/say/look"
)

// The window's colours are GNOME's own (light or dark as the system is);
// what is ours is as the Mac's: the list at the left dark on its net of
// waves, the page and a call on porcelain with its threads (paint's
// tiles), round buttons, the chat's bubbles. High contrast: no patterns.

var style struct {
	made   string // what the CSS was made for
	radius [2]int // the views' corners, in points
}

var sideInk = color.RGBA{0x1c, 0x1c, 0x1e, 0xff} // behind the list, always dark

func restyle() {
	m := C.adw_style_manager_get_default()
	dark, plain := C.adw_style_manager_get_dark(m) != 0, C.adw_style_manager_get_high_contrast(m) != 0
	key := fmt.Sprint(dark, plain, scale(), style.radius)
	if key == style.made {
		return
	}
	style.made = key
	side, page := "", ""
	if !plain {
		side = tile(paint.Waves(sideInk, color.RGBA{255, 255, 255, 255}, float64(scale())))
		page = tile(paint.Thread(dark, float64(scale())))
	}
	ground := paint.Porcelain
	if dark {
		ground = paint.PorcelainDark
	}
	cards := "" // in the dark GNOME's let what is behind through: the threads
	if dark && !plain {
		cards = ".say-page list.boxed-list, .say-chat { background-color: #303033; }"
	}
	C.say_css(str(cards + fmt.Sprintf(`
.say-side { background-color: %s; %s color: #fff; }
.say-side list { background: none; color: #fff; }
.say-side row { border-radius: 9px; margin: 1px 8px; padding: 6px 8px; color: #fff; }
.say-card image.edit-icon { opacity: 0; }
.say-side row:hover { background-color: #2c2c2e; }
.say-side row:selected { background-color: #3c3c3e; color: #fff; }
.say-page { background-color: %s; %s }
.say-round { min-width: 56px; min-height: 56px; padding: 0; border-radius: 9999px; }
.say-big { min-width: 64px; min-height: 64px; }
.say-off { opacity: .55; }
.say-accept { background-color: %s; color: #fff; }
.say-accept:hover { background-color: shade(%[5]s, 1.1); }
.say-over { min-width: 0; min-height: 0; padding: 0; border-radius: 9999px; background-color: rgba(30,30,32,.62); color: #fff; }
.say-over:hover { background-color: rgba(60,60,64,.75); }
.say-over.say-off { opacity: 1; color: rgba(255,255,255,.45); }
.say-over.say-lit { background-color: @accent_bg_color; color: @accent_fg_color; }
.say-over.say-end { background-color: @destructive_bg_color; color: @destructive_fg_color; }
.say-figure { background-color: rgba(30,30,32,.62); color: #fff; border-radius: 9999px; padding: 3px 10px; font-size: smaller; }
.say-dot { min-width: 10px; min-height: 10px; border-radius: 9999px; background-color: #8e8e93; }
.say-dot.say-on { background-color: %s; }
.say-dot.say-gone { background-color: %s; }
.say-mark { color: %[7]s; }
.say-mark.say-on { color: %[6]s; }
.say-done { color: %[6]s; }
.say-mine, .say-theirs { border-radius: 18px; padding: 8px 12px; }
.say-mine { background-color: @accent_bg_color; color: @accent_fg_color; }
.say-theirs { background-color: alpha(currentColor, .1); }
.say-line { border-radius: 9999px; padding: 0 14px; min-height: 36px; }
.say-view0 { border-radius: %[8]dpx; }
.say-view1 { border-radius: %[9]dpx; }
.say-chat { border-radius: 22px; padding: 10px; }
`, css(sideInk), side, css(ground), page, rgb(look.Green), rgb(look.Green), rgb(look.Red), style.radius[0], style.radius[1])))
}

func css(c color.RGBA) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }
func rgb(c [3]int) string     { return fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2]) }

// tile is a pattern behind: a picture of the window's pixels, repeated.
func tile(img *image.RGBA) string {
	var b bytes.Buffer
	if png.Encode(&b, img) != nil {
		return ""
	}
	k := float64(scale())
	return fmt.Sprintf(`background-image: url("data:image/png;base64,%s"); background-size: %gpx %gpx; background-repeat: repeat;`,
		base64.StdEncoding.EncodeToString(b.Bytes()), float64(img.Rect.Dx())/k, float64(img.Rect.Dy())/k)
}

func init() {
	// The initials and the figure, by Pango and Cairo (paint's faces).
	paint.Mark = func(img *image.RGBA, initials string, letters, figure int) {
		p, w, h := (*C.uchar)(unsafe.Pointer(&img.Pix[0])), C.int(img.Rect.Dx()), C.int(img.Rect.Dy())
		if initials != "" {
			C.say_letters(p, w, h, str(initials), C.int(letters))
		} else {
			C.say_figure(p, w, h, C.int(figure))
		}
	}
}

// multiplied is img (its alpha straight) with its alpha multiplied in, as
// GTK takes it; img itself changed.
func multiplied(img *image.RGBA) *image.RGBA {
	for i := 0; i < len(img.Pix); i += 4 {
		if a := int(img.Pix[i+3]); a < 255 {
			for k := range 3 {
				img.Pix[i+k] = byte(int(img.Pix[i+k]) * a / 255)
			}
		}
	}
	return img
}
