package ui

import (
	"github.com/rivo/uniseg"
	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/saycore/api"
	"math/rand"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/svanichkin/saycore/codec"
)

// vterm is a minimal terminal: cursor moves, clears, 24-bit colours,
// resets, text.
type vterm struct {
	cols, rows int
	cells      []screenCell
}

func newVterm(cols, rows int) *vterm {
	return &vterm{cols: cols, rows: rows, cells: make([]screenCell, cols*rows)}
}

func (t *vterm) apply(s string) {
	row, col := 1, 1
	var fg, bg [3]int
	reverse := false
	for i := 0; i < len(s); {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && (s[j] == ';' || (s[j] >= '0' && s[j] <= '9')) {
				j++
			}
			params := strings.Split(s[i+2:j], ";")
			n := func(k int) int { v, _ := strconv.Atoi(params[k]); return v }
			switch s[j] {
			case 'H':
				row, col = 1, 1
				if params[0] != "" {
					row, col = n(0), n(1)
				}
			case 'C':
				if params[0] == "" {
					col++
				} else {
					col += n(0)
				}
			case 'J':
				clear(t.cells)
			case 'K':
				for c := 1; c <= t.cols; c++ {
					if row >= 1 && row <= t.rows {
						t.cells[(row-1)*t.cols+c-1] = screenCell{}
					}
				}
			case 'm':
				for k := 0; k < len(params); {
					switch {
					case params[k] == "0" || params[k] == "":
						fg, bg = [3]int{}, [3]int{}
						reverse = false
						k++
					case params[k] == "7" || params[k] == "27":
						reverse = params[k] == "7"
						k++
					case params[k] == "39":
						fg = [3]int{}
						k++
					case params[k] == "49":
						bg = [3]int{}
						k++
					case params[k] == "38" && k+4 < len(params):
						fg = [3]int{n(k + 2), n(k + 3), n(k + 4)}
						k += 5
					case params[k] == "48" && k+4 < len(params):
						bg = [3]int{n(k + 2), n(k + 3), n(k + 4)}
						k += 5
					default:
						k++
					}
				}
			}
			i = j + 1
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if row >= 1 && row <= t.rows && col >= 1 && col <= t.cols {
			cell := screenCell{r: r, fg: fg, bg: bg, set: true}
			if reverse {
				cell.fg, cell.bg = cell.bg, cell.fg
			}
			if isBlankGlyph(r) {
				cell.fg = cell.bg // invisible
			}
			t.cells[(row-1)*t.cols+col-1] = cell
		}
		col += max(1, uniseg.StringWidth(string(r)))
		i += size
	}
}

func randomTextFrame(rng *rand.Rand, cols, rows int) *codec.TextFrame {
	f := &codec.TextFrame{Cols: cols, Rows: rows, Glyphs: make([]byte, cols*rows),
		FgYCbCr: make([]byte, cols*rows*3), BgYCbCr: make([]byte, cols*rows*3)}
	rng.Read(f.FgYCbCr)
	rng.Read(f.BgYCbCr)
	for i := range f.Glyphs {
		f.Glyphs[i] = byte(rng.Intn(len(glyphCodepoints)))
	}
	return f
}

// changeCells alters n random cells of a copy of f.
func changeCells(rng *rand.Rand, f *codec.TextFrame, n int) *codec.TextFrame {
	g := *f
	g.Glyphs = append([]byte(nil), f.Glyphs...)
	g.FgYCbCr = append([]byte(nil), f.FgYCbCr...)
	g.BgYCbCr = append([]byte(nil), f.BgYCbCr...)
	for ; n > 0; n-- {
		i := rng.Intn(len(g.Glyphs))
		g.Glyphs[i] = byte(rng.Intn(len(glyphCodepoints)))
		g.FgYCbCr[i*3] ^= 0x55
	}
	return &g
}

// paneGrid is a screen cols x rows with frame drawn at top, left.
func paneGrid(cols, rows, top, left int, frame *codec.TextFrame) *canvas {
	cv := newCanvas(cols, rows)
	writeTextFrameRegion(cv, frame, top, left, 0, 0, frame.Cols, frame.Rows)
	return cv
}

// A terminal sent only what changed shows what one sent everything shows,
// for much less.
func TestTermOutDiffShowsTheSameAsFullFrames(t *testing.T) {
	const cols, rows, top, left = 50, 20, 3, 5
	rng := rand.New(rand.NewSource(1))
	var out termOut
	diffTerm := newVterm(80, 30)
	frame := randomTextFrame(rng, cols, rows)
	for step := 0; step < 30; step++ {
		g := paneGrid(80, 30, top, left, frame).g
		diff, _ := out.frame(g)
		var fresh termOut
		full, _ := fresh.frame(g)
		if step == 14 {
			// The terminal never saw the first delta for this step.
			screenDirty.Store(true)
			var repainted bool
			diff, repainted = out.frame(g)
			if !repainted {
				t.Fatal("missing repaint after dropped delta")
			}
		}
		diffTerm.apply(diff)
		fullTerm := newVterm(80, 30)
		fullTerm.apply(full)
		for i := range fullTerm.cells {
			if diffTerm.cells[i] != fullTerm.cells[i] {
				t.Fatalf("step %d: cell %d differs: diff %+v, full %+v", step, i, diffTerm.cells[i], fullTerm.cells[i])
			}
		}
		if step > 0 && step != 14 && len(diff)*5 > len(full) {
			t.Fatalf("step %d: diff output %d bytes for 10 changed cells, full frame %d", step, len(diff), len(full))
		}
		frame = changeCells(rng, frame, 10)
	}
	// An unchanged screen sends nothing at all.
	out.frame(paneGrid(80, 30, top, left, frame).g)
	if same, _ := out.frame(paneGrid(80, 30, top, left, frame).g); same != "" {
		t.Fatalf("unchanged screen sent: %d bytes", len(same))
	}
}

func TestTermOutRepaintsAfterADroppedFrame(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	var out termOut
	g := paneGrid(40, 20, 1, 1, randomTextFrame(rng, 10, 5)).g
	first, full := out.frame(g)
	if !full {
		t.Fatal("the first frame is not a full one")
	}
	screenDirty.Store(true) // the first frame never reached the terminal
	if again, full := out.frame(g); !full || len(again) != len(first) {
		t.Fatalf("after a dropped frame: %d bytes (full %v), want the full %d", len(again), full, len(first))
	}
}

// The whole call screen drawn incrementally over several frames looks
// exactly like the same screen drawn from scratch.
func TestChatScreenIncrementalMatchesFullRedraw(t *testing.T) {
	checkIncrementalMatchesFull(t)
}

// The same with the terminal's frames, whose cut corners the video leaves.
func TestFramedChatScreenIncrementalMatchesFullRedraw(t *testing.T) {
	setTermHUD(true)
	defer setTermHUD(false)
	checkIncrementalMatchesFull(t)
}

func checkIncrementalMatchesFull(t *testing.T) {
	const cols, rows = 120, 40
	vs, ok := callPlaces(cols, rows)
	if !ok {
		t.Fatal("no layout")
	}
	SetVideoFPSLimit(0)
	api.DemoCall(true) // the chat's lines: ours sent, the peer's
	defer api.DemoCall(false)
	rng := rand.New(rand.NewSource(4))
	local := randomTextFrame(rng, vs.Self.Cols, vs.Self.Rows)
	remote := randomTextFrame(rng, vs.Peer.Cols, vs.Peer.Rows)
	api.ChatSend("hello")
	api.ChatNote("привет, это ответ")

	var out termOut
	draw := func() *cells.Grid {
		cv := newCanvas(cols, rows)
		if !renderChatScreen(cv, cols, rows) {
			t.Fatal("the call does not fit")
		}
		return cv.g
	}
	incremental := newVterm(cols, rows)
	for step := 0; step < 8; step++ {
		SetLocalFrame(local)
		SetRemoteFrame(remote)
		if step == 4 {
			api.ChatSend("new message")
		}
		d, _ := out.frame(draw())
		incremental.apply(d)
		local, remote = changeCells(rng, local, 30), changeCells(rng, remote, 30)
	}
	SetLocalFrame(local)
	SetRemoteFrame(remote)
	g := draw()
	d, _ := out.frame(g)
	incremental.apply(d)

	var fresh termOut
	f, _ := fresh.frame(g)
	full := newVterm(cols, rows)
	full.apply(f)
	for i := range full.cells {
		if full.cells[i].set && incremental.cells[i] != full.cells[i] {
			t.Fatalf("row %d col %d: incremental %+v, full redraw %+v", i/cols+1, i%cols+1, incremental.cells[i], full.cells[i])
		}
	}
}

// A terminal shows what the screen is: each cell's character and colours
// as the grid has them (its own colours as none), the home screen, the
// status and the call, without frames and with them.
func TestTermOutShowsTheGrid(t *testing.T) {
	api.DemoCall(true)
	defer api.DemoCall(false)
	defer func() {
		updateIdlePatternSlot(localFrameType, false, time.Now())
		updateIdlePatternSlot(remoteFrameType, false, time.Now())
		updateNoiseAnimation(false)
	}()
	for _, hud := range []bool{false, true} {
		setTermHUD(hud)
		for _, draw := range []func(cv *canvas, cols, rows int){
			func(cv *canvas, cols, rows int) { renderConnectionScreen(cv, cols, rows, "Dialing\nJordan") },
			func(cv *canvas, cols, rows int) { renderChatScreen(cv, cols, rows) },
		} {
			const cols, rows = 120, 40
			cv := newCanvas(cols, rows)
			draw(cv, cols, rows)
			v := newVterm(cols, rows)
			v.apply(ansiOf(cv))
			for i, c := range cv.g.Cells {
				if i%cols > 0 && cv.g.Cells[i-1].Wide {
					continue
				}
				want := ' '
				if c.Text != "" {
					want = []rune(c.Text)[0]
				}
				got := v.cells[i]
				if got.r != want && !(got.r == 0 && want == ' ') {
					t.Fatalf("hud %v: cell %d,%d shows %q, the grid has %q", hud, i/cols+1, i%cols+1, got.r, want)
				}
				bg := [3]int{int(c.Bg.R), int(c.Bg.G), int(c.Bg.B)}
				if c.DefBg && !hud {
					bg = [3]int{}
				}
				if c.Reverse {
					continue // the terminal swaps them; vterm does not
				}
				if got.bg != bg {
					t.Fatalf("hud %v: cell %d,%d on %v, the grid has %v", hud, i/cols+1, i%cols+1, got.bg, bg)
				}
			}
		}
	}
	setTermHUD(false)
}
