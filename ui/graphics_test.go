package ui

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/hud"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/menus"
)

// With the HUD as an image the frames' cells stay blank: no frame
// characters, and the image goes once, again only when the scene changes
// or the screen was cleared.
func TestGraphicsHUDSendsTheFramesAsAnImage(t *testing.T) {
	setTermHUD(true)
	setGraphics(true)
	resetGfx := func() {
		gfx.mu.Lock()
		gfx.border, gfx.frames, gfx.cam, gfx.strips = gfxLayer{}, gfxLayer{}, gfxLayer{}, nil
		gfx.mu.Unlock()
	}
	resetGfx()
	defer func() { setGraphics(false); setTermHUD(false); resetGfx() }()
	defer func() {
		updateIdlePatternSlot(localFrameType, false, time.Now())
		updateIdlePatternSlot(remoteFrameType, false, time.Now())
		updateNoiseAnimation(false)
	}()
	cols, rows := 120, 44
	out := chatANSI(cols, rows)
	v := newVterm(cols, rows)
	v.apply(out)
	blank := func(row, col int) bool { r := v.cells[(row-1)*cols+col-1].r; return r == ' ' || r == 0 }
	for r := 1; r <= rows; r++ { // the side bars
		for _, c := range []int{1, 2, cols - 1, cols} {
			if !blank(r, c) {
				t.Fatalf("a side bar's cell (%d, %d) is drawn in characters", r, c)
			}
		}
	}
	if len(gfxScene.Panes) != 3 || !gfxScene.Border || len(gfxScene.Brackets) != 1 {
		t.Fatalf("scene: %d panes, border %v, %d brackets; want 3, true, 1", len(gfxScene.Panes), gfxScene.Border, len(gfxScene.Brackets))
	}
	frames := fmt.Sprintf("i=%d,", gfxFramesID)
	strip := fmt.Sprintf("i=%d,", gfxFramesID+1)
	first := gfxOutput(cols, rows, strings.Contains(out, "\x1b[2J"))
	if !strings.Contains(first, strip) {
		t.Fatalf("the brackets' strip not sent: %.80q", first)
	}
	if strings.Contains(first, "\x1b[0m") {
		t.Fatal("the images' sequences carry an SGR reset")
	}
	// The frames come from another goroutine, with a later screen.
	deadline := time.Now().Add(10 * time.Second)
	for {
		gfx.mu.Lock()
		done := !gfx.frames.busy && gfx.frames.ready.key == gfx.frames.want.key
		gfx.mu.Unlock()
		if done {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the frames were never drawn")
		}
		time.Sleep(10 * time.Millisecond)
	}
	chatANSI(cols, rows)
	second := gfxOutput(cols, rows, false)
	if !strings.Contains(second, frames) || strings.Contains(second, strip) {
		t.Fatalf("the next screen: frames %v, strip %v; want the frames only", strings.Contains(second, frames), strings.Contains(second, strip))
	}
	chatANSI(cols, rows)
	if again := gfxOutput(cols, rows, false); again != "" {
		t.Fatalf("an unchanged screen sent images again (%d bytes)", len(again))
	}
	if cleared := gfxOutput(cols, rows, true); !strings.Contains(cleared, frames) || !strings.Contains(cleared, strip) {
		t.Fatal("not both sent again after the screen was cleared")
	}
	// The cut corners of the panes are left blank for the image; so are
	// the brackets' ends.
	for k := range gfxVideoMask(gfxScene, gfxGrid(cols, rows)).cells {
		if !blank(k[0], k[1]) {
			t.Fatalf("cell %v, outside its pane's frame, is drawn", k)
		}
	}
	b := gfxScene.Brackets[0]
	if !blank(b.Row+1, b.Col+1) || !blank(b.Row+1, b.Col+b.Cols) {
		t.Fatal("a bracket's end is drawn in characters")
	}
	gfxBegin()
	removed := gfxOutput(cols, rows, false)
	for _, id := range []int{gfxFramesID, gfxFramesID + 1, gfxBorderID} {
		if !strings.Contains(removed, kittyDeleteID(id)) {
			t.Fatalf("image %d not cleared: %q", id, removed)
		}
	}
	t.Setenv("SAY_GRAPHICS", "")
	t.Setenv("TMUX", "test")
	t.Setenv("KITTY_WINDOW_ID", "1")
	setGraphics(kittyGraphics())
	if gfxHUD || gfxOutput(cols, rows, true) != "" {
		t.Fatal("unsupported terminal received images")
	}
}

func TestKittyPlaceChunks(t *testing.T) {
	data := make([]byte, 10000) // over two chunks of base64
	s := kittyPlace(1, data, 1, 1, 80, 24)
	if n := strings.Count(s, "\x1b_G"); n != 4 {
		t.Fatalf("%d escape sequences for 10000 bytes, want 4", n)
	}
	if !strings.Contains(s, "c=80,r=24,m=1;") || !strings.Contains(s, "\x1b_Gm=0;") {
		t.Fatalf("chunking: %.120q", s)
	}
	for _, n := range []int{0, 1, 3071, 3072, 3073, 10000} {
		raw := make([]byte, n)
		for i := range raw {
			raw[i] = byte(i)
		}
		wire := kittyPlace(2, raw, 2, 3, 80, 24)
		var encoded strings.Builder
		chunks := strings.Split(wire, "\x1b_G")[1:]
		for i, part := range chunks {
			header, body, ok := strings.Cut(part, ";")
			payload, _, end := strings.Cut(body, "\x1b\\")
			if !ok || !end || len(payload) > kittyChunk || strings.HasSuffix(header, "m=0") != (i == len(chunks)-1) {
				t.Fatalf("invalid chunk %d for %d", i, n)
			}
			encoded.WriteString(payload)
		}
		decoded, err := base64.StdEncoding.DecodeString(encoded.String())
		if err != nil || !bytes.Equal(raw, decoded) {
			t.Fatalf("chunk round trip %d: %v", n, err)
		}
	}
}

func TestInsidePolygon(t *testing.T) {
	// A 100 x 100 square with its top left corner cut 30 deep.
	poly := []hud.Pt{{0, 30}, {30, 0}, {100, 0}, {100, 100}, {0, 100}}
	for _, c := range []struct {
		x, y float64
		in   bool
	}{{50, 50, true}, {5, 5, false}, {20, 20, true}, {14, 14, false}, {150, 50, false}} {
		if got := insidePolygon(poly, c.x, c.y); got != c.in {
			t.Fatalf("(%v, %v) inside = %v, want %v", c.x, c.y, got, c.in)
		}
	}
}

// Our camera's frame over the menu goes as an image of its own, round as the
// shape chosen, with the first screen it is on and as the shape changes; off
// the screen, it is taken away. The screen's border is not sent again.
func TestGraphicsCameraFrame(t *testing.T) {
	setTermHUD(true)
	setGraphics(true)
	look.KeepFace("")
	home.m = model.NewMenu(nil)
	defer func() {
		home.m.Stop()
		home.m = nil
		setGraphics(false)
		setTermHUD(false)
		look.KeepFace("")
		gfx.mu.Lock()
		gfx.border, gfx.frames, gfx.cam, gfx.strips = gfxLayer{}, gfxLayer{}, gfxLayer{}, nil
		gfx.mu.Unlock()
	}()
	const cols, rows = 80, 50
	var last *canvas
	screen := func(round int) string { // round < 0: no camera
		cv := newCanvas(cols, rows)
		cv.clearAll()
		gfxBegin()
		gfxBorder()
		if round >= 0 {
			look.SetFace(look.Face{Form: look.FormSquare, Round: round})
			writeHomeCam(cv, 30, 40, 40, 20, cols, round, false, time.Now())
		}
		last = cv
		return gfxOutput(cols, rows, false)
	}
	cam, all := fmt.Sprintf("i=%d,", gfxCamID), fmt.Sprintf("i=%d,", gfxBorderID)
	if s := screen(0); !strings.Contains(s, cam) || !strings.Contains(s, all) {
		t.Fatal("the camera's frame and the screen's not both sent")
	}
	if s := screen(100); !strings.Contains(s, cam) || strings.Contains(s, all) {
		t.Fatal("another shape: not its frame alone sent")
	}
	corner, middle := last.g.Cells[7*cols+20], last.g.Cells[17*cols+40]
	if corner.Bg != middle.Bg && corner.Text != "" && corner.Text != " " {
		t.Fatalf("the picture is in the corner outside its round frame: %+v", corner)
	}
	if p := os.Getenv("SAY_CAM"); p != "" {
		os.WriteFile(p, gfx.cam.ready.png, 0o644)
	}
	if s := screen(-1); !strings.Contains(s, kittyDeleteID(gfxCamID)) {
		t.Fatal("the camera gone, its frame stays")
	}
}

// The menus' frames go as images, each sent once and then only placed: a
// column sliding, or its list moving, sends no picture again.
func TestGraphicsMenuFrames(t *testing.T) {
	var layout homeLayout
	setTermHUD(true)
	setGraphics(true)
	reset := func() {
		gfx.mu.Lock()
		gfx.border, gfx.frames, gfx.cam, gfx.strips, gfx.menus = gfxLayer{}, gfxLayer{}, gfxLayer{}, nil, nil
		gfx.mu.Unlock()
	}
	reset()
	defer func() { setGraphics(false); setTermHUD(false); reset(); gfxMenus = nil }()
	const cols, rows = 100, 40
	items := []menus.Item{{Text: "One"}, {Text: "Two"}, {Text: "Three", Apart: true}, {Text: "x"}}
	var last *canvas
	screen := func(cur, shift int, colour [3]int) string {
		cv := newCanvas(cols, rows)
		cv.clearAll()
		gfxBegin()
		cv.shift = shift
		layout.homeMenuFrame(cv, items, cur, 40, 60, 20, 3, 38, cols, homeFg(colour), colour, 7)
		last = cv
		return gfxOutput(cols, rows, false)
	}
	drawn := func() {
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			gfx.mu.Lock()
			done := !gfx.frames.busy
			for _, im := range gfx.menus {
				done = done && im.png != nil
			}
			gfx.mu.Unlock()
			if done {
				return
			}
		}
		t.Fatal("the frames were never drawn")
	}
	red, grey := [3]int{255, 80, 80}, [3]int{90, 90, 90}
	s := screen(0, 0, red)
	for _, c := range last.g.Cells {
		if c.Text != "" && c.Text != " " {
			t.Fatalf("the frame is drawn in characters too: %q", c.Text)
		}
	}
	send, place := "a=t,", "a=p,"
	if !strings.Contains(s, send) || !strings.Contains(s, place) {
		t.Fatalf("the frame not sent and placed: %.80q", s)
	}
	if s := screen(0, 0, red); strings.Contains(s, "_G") && strings.Contains(s, place) {
		t.Fatal("an unchanged menu placed again")
	}
	for _, s := range []string{screen(2, 0, red), screen(2, 9, red), screen(2, -50, red)} { // the list, the column, half off the screen
		if strings.Contains(s, send) || strings.Count(s, place) != 1 {
			t.Fatalf("a menu moved: not placed alone: %.80q", s)
		}
	}
	if s := screen(2, 0, grey); strings.Contains(s, send) || strings.Contains(s, "a=d") || !strings.Contains(s, place) {
		t.Fatalf("another colour not drawn yet: the old frame does not stand in: %.80q", s)
	}
	drawn()
	if s := screen(2, 0, grey); !strings.Contains(s, send) || !strings.Contains(s, "a=d,d=i") {
		t.Fatalf("another colour: not sent, or the old one left: %.80q", s)
	}
	if p := os.Getenv("SAY_MENU"); p != "" {
		os.WriteFile(p, gfx.menus[0].png, 0o644)
	}
	cv := newCanvas(cols, rows)
	cv.clearAll()
	gfxBegin()
	if s := gfxOutput(cols, rows, false); !strings.Contains(s, "a=d,d=i") {
		t.Fatal("the menu gone, its frame stays")
	}
}

// A form no rectangle has its frame round it with no neon too, its inner
// line drawn; a neon's tube stands for that line.
func TestGraphicsFormFrame(t *testing.T) {
	in, gr := hud.Rect{Row: 5, Col: 5, Cols: 40, Rows: 20}, hud.Grid{CW: 16, CH: 32}
	var scene hud.Scene
	for i, e := range []look.Edge{{Form: look.FormStar, Points: 5, Deep: 50}, {Form: look.FormOval}, {Form: look.FormTriangle}} {
		in.Col = 5 + i*50
		p := gfxPane(in, false, 0, e, look.Shine{})
		scene.Panes = append(scene.Panes, p)
		if fr := p.Frame(gr); p.Form == nil || len(fr.Line) == 0 || len(fr.Corners) != 0 {
			t.Fatalf("%s: the frame does not go round the form", e.Form)
		}
		if fr := gfxPane(in, false, 0, e, look.Shine{Neon: 50}).Frame(gr); fr.Line != nil {
			t.Fatalf("%s: a line over the neon", e.Form)
		}
	}
	if gfxPane(in, false, 0, look.Edge{Form: look.FormWide}, look.Shine{}).Form != nil {
		t.Fatal("a rectangle's frame goes round a form")
	}
	if p := os.Getenv("SAY_FORMS"); p != "" {
		var b bytes.Buffer
		png.Encode(&b, hud.Render(scene, gr, 155*16, 30*32))
		os.WriteFile(p, b.Bytes(), 0o644)
	}
}
