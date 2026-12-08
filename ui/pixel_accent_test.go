package ui

import (
	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/hud"
	"github.com/svanichkin/saycore/api"
	"strings"
	"testing"
	"time"
)

func TestStatusHeading(t *testing.T) {
	for in, want := range map[string]string{
		"Dial failed: timeout\nRetrying in 2s…": "Dial failed\ntimeout\nRetrying in 2s…",
		"Error: no camera":                      "Error\nno camera",
		`say "[200:db4b::1]:7011"`:              `say "[200:db4b::1]:7011"`,
		"Connecting to Ygg network…":            "Connecting to Ygg network…",
	} {
		if got := statusHeading(in); got != want {
			t.Errorf("statusHeading(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCursorBlinksBeforeTyping(t *testing.T) {
	chatState.Lock()
	chatState.typedAt = time.Time{}
	chatState.Unlock()
	now := time.Now()
	if inputCursorVisible(now) == inputCursorVisible(now.Add(cursorBlinkPeriod)) {
		t.Fatal("the cursor does not blink before anything is typed")
	}
}

func TestDetailSteps(t *testing.T) {
	was := pixelMode
	pixelMode = true
	selfSlotMu.Lock()
	oldViewport := selfViewport
	selfViewport.peerSlot = slotSize{cols: 40, rows: 20}
	selfSlotMu.Unlock()
	defer func() {
		SetVideoDetail(0)
		selfSlotMu.Lock()
		selfViewport = oldViewport
		selfSlotMu.Unlock()
		pixelMode = was
	}()
	SetVideoDetail(0)
	wantSize := func(cols, rows int) {
		t.Helper()
		if c, r := detailSize(40, 20); c != cols || r != rows {
			t.Fatalf("detail size = %dx%d, want %dx%d", c, r, cols, rows)
		}
	}
	wantSize(40, 20)
	StepVideoDetail(1)
	wantSize(42, 21)
	StepVideoDetail(1)
	wantSize(44, 22)
	StepVideoDetail(-1)
	wantSize(42, 21)
	StepVideoDetail(-1)
	StepVideoDetail(-1) // not below the pane
	wantSize(40, 20)
	SetVideoDetail(100) // up to 2x, then stop
	wantSize(80, 40)
}

func TestDetailLimitReachesDoubleWithoutExceedingCodec(t *testing.T) {
	for _, tc := range []struct{ cols, rows, want int }{
		{40, 20, 20}, // 40x20 -> 80x40
		{41, 21, 21}, // odd columns still reach exactly 82x42
		{70, 35, 35}, // 70x35 -> 140x70
		{80, 40, 40}, // 80x40 -> codec maximum 160x80
		{90, 45, 35}, // row limit: 80 rows
	} {
		if got := detailLimit(tc.cols, tc.rows); got != tc.want {
			t.Errorf("detailLimit(%d, %d) = %d, want %d", tc.cols, tc.rows, got, tc.want)
		}
	}
	if got := steppedDetailCols(41, 21, 21); got != 82 {
		t.Errorf("odd-width pane doubled to %d columns, want 82", got)
	}
}

func TestStatusTextFitsItsFrame(t *testing.T) {
	was, wasSide, wasBorder, wasHUD := pixelMode, termSide, termBorder, termHUD
	pixelMode, termSide, termBorder, termHUD = true, 4, 2, false
	defer func() { pixelMode, termSide, termBorder, termHUD = was, wasSide, wasBorder, wasHUD }()
	const cols = 40
	const msg = "Re-dialing 201:6612:cb1f:d8f4:4cf:7a2e:91bb:1c0d (attempt 3)…"
	g := statusGrid(cols, 20, msg)
	room := cols - 2*termSide - 2*statusPadCols
	// Wrapped, not cut: all of it is there, each line within the frame.
	var all strings.Builder
	for r := 1; r <= g.Rows; r++ {
		line := strings.TrimSpace(rowText(g, r))
		all.WriteString(line)
		if hud.TextWidth(line) > room {
			t.Fatalf("status line %q %d wide, the frame holds %d", line, hud.TextWidth(line), room)
		}
	}
	if squeeze := strings.NewReplacer(" ", ""); !strings.Contains(squeeze.Replace(all.String()), squeeze.Replace(msg)) {
		t.Fatalf("status cut instead of wrapped: %q", all.String())
	}
	// Centred as its frame is: both are centred in the window.
	_, col := textAt(statusGrid(cols, 20, "Dialing"), "Dialing")
	if want := 1 + (cols-len("Dialing"))/2; col != want {
		t.Fatalf("status text at column %d, want %d (centred)", col, want)
	}
}

func TestWrapWidth(t *testing.T) {
	got := hud.TextWrap("Re-dialing 201:6612:cb1f:d8f4:4cf:7a2e:91bb:1c0d (attempt 3)…", 20)
	want := []string{"Re-dialing", "201:6612:cb1f:d8f4:4", "cf:7a2e:91bb:1c0d", "(attempt 3)…"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("wrapWidth = %q, want %q", got, want)
	}
}

// Ctrl+C and the window's close button stop Say through the installed stop,
// not a signal (Windows cannot signal a process).
func TestInterruptCallsTheStop(t *testing.T) {
	called := false
	SetInterrupt(func() { called = true })
	defer SetInterrupt(nil)
	Interrupt()
	if !called {
		t.Fatal("Interrupt did not call the installed stop")
	}
}

// In the window the captions' row is one bracketed line: both captions and
// the ping between them, one mark with three spans across the panes.
func TestCaptionRowIsOneBracketedLine(t *testing.T) {
	was, ws, wg, wb, wsep := pixelMode, termSide, termGap, termBorder, termSeparator
	pixelMode, termSide, termGap, termBorder, termSeparator = true, 4, 6, 2, 3
	defer func() { pixelMode, termSide, termGap, termBorder, termSeparator = was, ws, wg, wb, wsep }()
	api.DemoCall(true)
	defer func() {
		api.DemoCall(false)
		updateIdlePatternSlot(localFrameType, false, time.Now())
		updateIdlePatternSlot(remoteFrameType, false, time.Now())
		updateNoiseAnimation(false)
	}()
	const cols, rows = 120, 40
	cv := newCanvas(cols, rows)
	renderChatScreen(cv, cols, rows)
	marks := cv.g.Brackets()
	if len(marks) != 1 {
		t.Fatalf("%d bracketed rows, want one for the whole row", len(marks))
	}
	vs, _ := calcViewportSlots(cols, rows)
	width := marks[0].Cols
	if want := vs.selfSlot.cols + termGap + vs.peerSlot.cols; width != want {
		t.Fatalf("the bracketed line is %d wide, want %d (both panes and the gap)", width, want)
	}
	spans := marks[0].Spans
	if len(spans) != 3 {
		t.Fatalf("spans %v, want three (caption, ping, caption)", spans)
	}
	from, to := spans[0][0], spans[2][1]
	if from < 1 || to > width-1 || from >= to {
		t.Fatalf("texts span %d..%d of %d: must leave the end blocks room", from, to, width)
	}
}

// The status lines start at one column, and a copyable status has its
// button under it, which alone is clicked.
func TestStatusLeftAlignedWithCopyButton(t *testing.T) {
	was, wasSide, wasBorder := pixelMode, termSide, termBorder
	pixelMode, termSide, termBorder = true, 4, 2
	defer func() { pixelMode, termSide, termBorder = was, wasSide, wasBorder; resetStatusClickState() }()
	const cols = 60
	starts := func(g *cells.Grid, texts ...string) map[string]int {
		got := map[string]int{}
		for _, x := range texts {
			_, got[x] = textAt(g, x)
		}
		return got
	}

	got := starts(statusGrid(cols, 20, "REDIAL\n201:6612:cb1f::1\nAttempt 3…"), "REDIAL", "201:6612:cb1f::1", "Attempt 3…")
	if got["REDIAL"] == 0 || got["REDIAL"] != got["201:6612:cb1f::1"] || got["REDIAL"] != got["Attempt 3…"] {
		t.Fatalf("status lines do not start at one column: %v", got)
	}

	const hint = `say "201:6612:cb1f::1"`
	enableStatusClick(hint, hint)
	g := statusGrid(cols, 20, hint)
	got = starts(g, "Copy", hint)
	if got["Copy"] == 0 {
		t.Fatalf("no copy button: %v", got)
	}
	if len(g.Brackets()) == 0 {
		t.Fatal("the button is not bracketed in the window")
	}
	statusClickState.Lock()
	areas := append([]statusClickRect(nil), statusClickState.areas...)
	statusClickState.copied = true
	statusClickState.Unlock()
	if len(areas) != 1 || areas[0].startCol != got[hint] {
		t.Fatalf("click areas %v, want the button's row only", areas)
	}
	after := starts(statusGrid(cols, 20, hint), "Copied", hint)
	if after["Copied"] == 0 || after[hint] != got[hint] {
		t.Fatalf("after copying: %v (before %v)", after, got)
	}
}
