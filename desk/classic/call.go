package classic

import (
	"image"
	"image/color"
	"strings"
	"time"

	"github.com/svanichkin/say/api"
	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/hud"
)

// CallPicture is a call's screen in Say's own look (a phone's), as the
// window draws a call: our view above the peer's, each in its frame of its
// accent with its caption under it, the route and the ping between
// them, the chat under them in a frame of its own; a view's menu,
// open, in that view's frame. Image is w x h, transparent where a view's
// video goes: the app lays the video under it, cut to the view's inner
// line (Views) and fitted to Video.
type CallPicture struct {
	Image  *image.RGBA
	Views  [2][]hud.Pt        // ours, the peer's: the inner lines their video is cut to
	Video  [2]image.Rectangle // where each view's video goes
	Panes  [3]image.Rectangle // ours, the peer's, the chat: where a tap goes
	Items  []image.Rectangle  // the open menu's items (a tap does one)
	Attach image.Rectangle    // the paperclip before the chat's line: a file to send
	Cancel image.Rectangle    // the x under the dialling's lines: it cancels the call being dialled
	// Switches: the captions' A and V, each turning its switch (ours: the
	// microphone, the camera; the peer's: its sound, its video).
	Switches []Switch
	// Stops: where the screen rests as it scrolls down (the short chat tail
	// after the views when they leave it no room).
	Stops []int
}

// Switch is a caption's part that turns a switch of the call (api.CallMic…).
type Switch struct {
	Rect image.Rectangle
	Key  string
}

// DrawCall draws c's screen w x h pixels (a screen's; taller when the
// chat goes under it), Unifont's pixel scale pixels.
func DrawCall(c *model.Call, w, h, scale int, pair bool, now time.Time) CallPicture {
	f := faceAt(scale)
	cw, ch := 8*scale, 16*scale
	cols, rows := w/cw, h/ch
	self, peer := api.SelfColour(), api.PeerColour()
	chatC, _, green, red, closeC := api.MenuColours()
	var pic CallPicture
	if d, ok := c.Dialing(); ok {
		return drawDial(d, f, w, h, cw, ch, chatC, closeC, now)
	}

	gr := hud.Grid{CW: cw, CH: ch, OX: (w - cols*cw) / 2, OY: (h - rows*ch) / 2}
	pic.Stops = []int{0}
	tall := h
	// Where everything is: the window's layout (hud.CallLayout), a
	// tablet's as a computer's (the views side by side, the chat across
	// under them), a phone's the views one under the other.
	m := hud.PhoneCall
	if pair {
		m = hud.WindowCall
	}
	places, _ := hud.CallLayout(cols, rows, m)
	at := func(r hud.Rect) hud.Rect { return hud.Rect{Row: r.Row - 1, Col: r.Col - 1, Cols: r.Cols, Rows: r.Rows} } // counted from 0 here
	views := [2]hud.Rect{at(places.Self), at(places.Peer)}
	chat, pingAt := at(places.Chat), at(places.Ping)
	if chat.Row >= rows && chat.Rows >= 3 { // the chat under the screen: scrolled to
		seed := frameSeed([]string{"\x00chat"})
		fr := hud.ContentFrameOf(gr, chat, false, "", hud.StyleOf(seed, true))
		// Keep the complete frame and its glow; the scrollable tail is
		// the chat card's height, with only its drawing margin after it.
		reach := (3*hud.GlowRadius + 2) * 2
		tall = max(h, frameBox(fr).Max.Y+reach)
		pic.Stops = append(pic.Stops, tall-h)
	}
	pic.Image = image.NewRGBA(image.Rect(0, 0, w, tall))
	img := pic.Image

	bg := color.RGBA{hud.Background.R, hud.Background.G, hud.Background.B, 255}
	paint(img, fullMask(img), img.Bounds(), func(int, int) color.RGBA { return bg })

	menuPane, items, cur := c.Menu()
	glow := newGlowLayer(w, tall, scale)
	var panes []hud.Pane
	type caption struct {
		text string
		x, y int
		c    [3]int
	}
	var captions []caption // written over the frames
	for i, r := range views {
		peerView := i == 1
		seed, accent := frameSeed([]string{"\x00self"}), self
		if peerView {
			seed, accent = frameSeed([]string{"\x00peer"}), peer
		}
		fr := hud.FrameOf(gr, r, peerView, "", hud.StyleOf(seed, false))
		box := image.Rect(gr.OX+r.Col*cw, gr.OY+r.Row*ch, gr.OX+(r.Col+r.Cols)*cw, gr.OY+(r.Row+r.Rows)*ch)
		pic.Views[i], pic.Video[i], pic.Panes[i] = fr.Inner, box, box
		inner := polyMask(fr.Inner, w, tall)
		menuHere := menuPane == model.Self && i == 0 || menuPane == model.Peer && i == 1
		divider := 0
		if menuHere { // the menu in the view's frame, over its video: no video here now, black as the window's
			pic.Items, divider = drawCallMenu(img, inner, glow, f, items, cur, r, gr, accent, green, red, closeC, now)
		} else { // the video under: nothing of the picture in the frame
			clearIn(img, inner)
		}
		cp := c.Caption(peerView)
		y := gr.OY + (places.Captions[i]-1)*ch
		x0 := gr.OX + (r.Col*2+r.Cols)*cw/2 - f.width(cp.Line)*cw/2 // under its view, in the middle
		captions = append(captions, caption{cp.Line, x0, y, accent})
		keys := [2]string{api.CallMic, api.CallCamera}
		if peerView {
			keys = [2]string{api.CallSound, api.CallVideo}
		}
		for k, part := range []string{cp.A, cp.V} { // A and V turn their switches, as the window's
			if at := strings.Index(cp.Line, part); part != "" && at >= 0 {
				x := x0 + f.width(cp.Line[:at])*cw
				pic.Switches = append(pic.Switches, Switch{image.Rect(x-cw, y-ch/2, x+(f.width(part)+1)*cw, y+ch+ch/2), keys[k]})
			}
		}
		panes = append(panes, hud.Pane{Rect: r, Remote: peerView, Seed: seed, Colour: rgba(accent), Divider: divider})
	}
	// The route and the ping between the views, the hazard's orange.
	ping := c.Ping()
	line := ping.Latency
	if ping.Path != "" {
		line = ping.Path + "  " + ping.Latency
	}
	captions = append(captions, caption{line, gr.OX + (pingAt.Col*2+pingAt.Cols)*cw/2 - f.width(line)*cw/2, gr.OY + pingAt.Row*ch, [3]int{int(hud.HazardOrange.R), int(hud.HazardOrange.G), int(hud.HazardOrange.B)}})

	if chat.Rows >= 3 {
		seed := frameSeed([]string{"\x00chat"})
		fr := hud.ContentFrameOf(gr, chat, false, "", hud.StyleOf(seed, true))
		inner := polyMask(fr.Inner, w, tall)
		dotsOn(img, inner, cw, bg)
		pic.Attach = drawChat(img, inner, glow, f, c, chat, gr, cw, ch, self, peer, now)
		pic.Panes[2] = image.Rect(gr.OX+chat.Col*cw, gr.OY+chat.Row*ch, gr.OX+(chat.Col+chat.Cols)*cw, gr.OY+(chat.Row+chat.Rows)*ch)
		panes = append(panes, hud.Pane{Rect: chat, Chat: true, Seed: seed, Colour: rgba(chatC), Content: true})
	}

	frameImg, light := hud.RenderLight(hud.Scene{Panes: panes}, gr, w, tall, hud.WindowGlow)
	over(img, frameImg)
	for _, cp := range captions {
		textOn(img, nil, glow, f, cp.text, cp.x, cp.y, cw, cp.c)
	}
	lightUp(img, light, glow)
	return pic
}

// drawDial draws the call being dialled as the window's status screen
// («Вызов»): its lines (the step, who, where) wrapped, one under another
// from one column, the block in the middle, in the chat's frame (its
// colour, 3 cells each side of the lines and a row above and below, at
// least 30 across), the lines its colour inverted; under its line the
// x that cancels, chosen: on its orange plate from side to side.
func drawDial(d api.Dial, f *face, w, h, cw, ch int, chatC, closeC [3]int, now time.Time) CallPicture {
	const padCols, padRows, minCols = 3, 1, 30
	cols, rows := w/cw, h/ch
	var pic CallPicture
	pic.Stops = []int{0}
	pic.Image = image.NewRGBA(image.Rect(0, 0, w, h))
	img := pic.Image
	gr := hud.Grid{CW: cw, CH: ch, OX: (w - cols*cw) / 2, OY: (h - rows*ch) / 2}
	bg := color.RGBA{hud.Background.R, hud.Background.G, hud.Background.B, 255}
	paint(img, fullMask(img), img.Bounds(), func(int, int) color.RGBA { return bg })

	width := max(1, cols-2-2*padCols)
	var lines []string
	for _, l := range []string{d.Head, d.Target, d.Detail} {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, hud.TextWrap(l, width)...)
		}
	}
	block := 0
	for _, l := range lines {
		block = max(block, hud.TextWidth(l))
	}
	n := len(lines) + 1 // and the x
	frame := hud.Rect{Cols: min(max(minCols, block+2*padCols), cols-2), Rows: min(n+2*padRows, rows-2)}
	frame.Col, frame.Row = (cols-frame.Cols)/2, max(1, (rows-frame.Rows)/2)
	seed := frameSeed([]string{"\x00chat"})
	fr := hud.ContentFrameOf(gr, frame, false, "", hud.StyleOf(seed, true))
	inner := polyMask(fr.Inner, w, h)
	dotsOn(img, inner, cw, bg)
	glow := newGlowLayer(w, h, cw/8)
	x0 := gr.OX + (frame.Col+(frame.Cols-block)/2)*cw
	row := frame.Row + padRows
	for _, l := range lines {
		textOn(img, inner, glow, f, l, x0, gr.OY+row*ch, cw, api.BrickColour(chatC))
		row++
	}
	x := api.Item{Key: "x", Close: true}
	c := itemColours{chatC, api.BrickColour(chatC), chatC, chatC, closeC}
	pic.Cancel = image.Rect(gr.OX+frame.Col*cw, gr.OY+row*ch, gr.OX+(frame.Col+frame.Cols)*cw, gr.OY+(row+1)*ch)
	drawItem(img, inner, glow, f, x, lineOf(x, model.Sign(x), false, false), pic.Cancel, frame.Cols, true, false, c, 0, now)
	pane := hud.Pane{Rect: frame, Chat: true, Seed: seed, Colour: rgba(chatC), Content: true, Divider: row - frame.Row + 1}
	frameImg, light := hud.RenderLight(hud.Scene{Panes: []hud.Pane{pane}}, gr, w, h, hud.WindowGlow)
	over(img, frameImg)
	lightUp(img, light, glow)
	return pic
}

// drawCallMenu draws a view's menu in its frame (r: the view's cells, gr
// the grid) as every menu of Say's look (lineOf, drawItem) and as the
// window's video menu: its items in the middle (switches too), the chosen
// one on a plate from side to side; it returns the
// items' rows and the view frame's line above the x (the Divider of its
// pane, 0: none), as the window's.
func drawCallMenu(img *image.RGBA, inner *image.Alpha, glow *glowLayer, f *face, items []api.Item, cur int, r hud.Rect, gr hud.Grid, accent, green, red, closeC [3]int, now time.Time) ([]image.Rectangle, int) {
	cw, ch := gr.CW, gr.CH
	c := itemColours{accent, api.BrickColour(accent), green, red, closeC}
	sep := model.NavFrom(items)
	top := r.Row + max(0, (r.Rows-len(items))/2)
	rects := make([]image.Rectangle, len(items))
	divider := 0
	for i, it := range items {
		row := top + i // the line above the x takes no row: it runs along the x's top, as the window's
		if i == sep && sep > 0 {
			divider = row - r.Row + 1
		}
		text := it.Text
		if s := model.Sign(it); s != "" {
			text = s // x alone hangs up, as the window's
		}
		y := gr.OY + row*ch
		rects[i] = image.Rect(gr.OX+r.Col*cw, y, gr.OX+(r.Col+r.Cols)*cw, y+ch)
		drawItem(img, inner, glow, f, it, lineOf(it, text, false, false), rects[i], r.Cols, i == cur, false, c, 0, now) // in the middle, as the window's video menu
	}
	return rects, divider
}

// drawChat draws the conversation in the chat's frame as the window's
// chat: 2 cells each side, the newest at the bottom over a row left free
// and the line being typed; ours at the left in our accent, the peer's at
// the right in theirs, long ones wrapped; the line (its end, when long)
// in our accent with a block cursor after the paperclip, nothing else:
// no placeholder. It returns where the paperclip is (a tap sends a file).
func drawChat(img *image.RGBA, inner *image.Alpha, glow *glowLayer, f *face, c *model.Call, r hud.Rect, gr hud.Grid, cw, ch int, self, peer [3]int, now time.Time) image.Rectangle {
	cols := r.Cols - 4
	if cols < 1 {
		return image.Rectangle{}
	}
	x0 := gr.OX + (r.Col+2)*cw
	bottom := gr.OY + (r.Row+r.Rows-1)*ch
	input, _ := c.Input()
	cursor := ""
	if open, _, _ := c.Menu(); open == model.None && (now.UnixMilli()/530)%2 == 0 { // not while a menu takes the keys
		cursor = "█"
	}
	attach := api.ChatAttachSign + " "
	aw := hud.TextWidth(attach)
	textOn(img, inner, glow, f, attach+hud.TextTail(input, cols-1-aw)+cursor, x0, bottom, cw, self)
	y := bottom - 2*ch
	ms := c.Messages()
	for i := len(ms) - 1; i >= 0 && y >= gr.OY+r.Row*ch; i-- {
		lines := hud.TextWrap(ms[i].Text, cols)
		for j := len(lines) - 1; j >= 0 && y >= gr.OY+r.Row*ch; j-- {
			if ms[i].Local {
				textOn(img, inner, glow, f, lines[j], x0, y, cw, self)
			} else {
				textOn(img, inner, glow, f, lines[j], x0+(cols-hud.TextWidth(lines[j]))*cw, y, cw, peer)
			}
			y -= ch
		}
	}
	return image.Rect(x0, bottom, x0+(aw-1)*cw, bottom+ch)
}

// textOn writes s from x, y (a row's top) in c, cut to mask (nil: none),
// its glow too.
func textOn(img *image.RGBA, mask *image.Alpha, glow *glowLayer, f *face, s string, x, y, cw int, c [3]int) {
	if mask == nil {
		mask = fullMask(img)
	}
	for _, r := range s {
		g := f.glyph(r)
		if g == nil {
			x += cw
			continue
		}
		if g.mask != nil {
			glyphOn(img, mask, g, x, y, c)
			glow.glyph(g, x, y, c)
		}
		x += g.cells * cw
	}
}

// clearIn makes img transparent where mask is: the video shows there.
func clearIn(img *image.RGBA, mask *image.Alpha) {
	for i, a := range mask.Pix {
		if a > 0 {
			p := img.Pix[i*4 : i*4+4]
			k := 255 - int(a)
			p[0], p[1], p[2], p[3] = uint8(int(p[0])*k/255), uint8(int(p[1])*k/255), uint8(int(p[2])*k/255), uint8(int(p[3])*k/255)
		}
	}
}

// dotsOn fills mask with the text windows' dots on bg, as the menu's.
func dotsOn(img *image.RGBA, mask *image.Alpha, cw int, bg color.RGBA) {
	step, rowStep, dot := max(4, cw), max(4, cw)/2, max(1, (cw+4)/8)
	dots := color.RGBA{75, 75, 75, 255}
	paint(img, mask, img.Bounds(), func(x, y int) color.RGBA {
		if y%rowStep < dot && (x+(y/rowStep)%2*(step/2))%step < dot {
			return dots
		}
		return bg
	})
}

// fullMask is a mask letting all of img through.
func fullMask(img *image.RGBA) *image.Alpha {
	m := image.NewAlpha(img.Bounds())
	for i := range m.Pix {
		m.Pix[i] = 255
	}
	return m
}

// polyBounds is the box round poly's points.
func polyBounds(poly []hud.Pt) image.Rectangle {
	if len(poly) == 0 {
		return image.Rectangle{}
	}
	r := image.Rect(int(poly[0][0]), int(poly[0][1]), int(poly[0][0]), int(poly[0][1]))
	for _, p := range poly {
		r = r.Union(image.Rect(int(p[0]), int(p[1]), int(p[0])+1, int(p[1])+1))
	}
	return r
}
