package ui

import (
	"bufio"
	"context"
	"fmt"
	"github.com/svanichkin/say/api"
	"github.com/svanichkin/say/keys"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"github.com/svanichkin/say/device"
	"github.com/svanichkin/say/logs"
	"golang.org/x/term"
)

type mouseEvent struct {
	button  int
	col     int
	row     int
	pressed bool
}

var mouseTrackerOnce sync.Once

func startMouseTracker(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	mouseTrackerOnce.Do(func() {
		stdinFD := int(os.Stdin.Fd())
		stdoutFD := int(os.Stdout.Fd())
		if !term.IsTerminal(stdinFD) || !term.IsTerminal(stdoutFD) {
			logs.LogV("[term] mouse tracker disabled: stdio is not a TTY")
			return
		}

		restore, err := prepareTTYForMouse(stdinFD)
		if err != nil {
			logs.LogV("[term] mouse tracker disabled: %v", err)
			return
		}

		enableMouseReporting()

		fmt.Fprint(os.Stdout, "\x1b[?2004h")
		go func() {
			<-ctx.Done()
			disableMouseReporting()
			fmt.Fprint(os.Stdout, "\x1b[?2004l")
			if restore != nil {
				restore()
			}
		}()

		go mouseEventLoop()
	})
}

// arrowKeys are the arrows' final bytes (ESC [ A, ESC O A).
var arrowKeys = map[byte]rune{'A': keys.Up, 'B': keys.Down, 'C': keys.Right, 'D': keys.Left}

func mouseEventLoop() {
	// The loop ends only when the terminal can no longer be read: it is
	// gone. Where closing it sends no hangup (Plan 9: vt exits), Say would
	// keep running unseen, holding its ports; stop it instead.
	defer func() {
		if exitOnInputLoss {
			interruptSelf()
		}
	}()
	reader := bufio.NewReader(os.Stdin)
	for {
		b, err := reader.ReadByte()
		if err != nil {
			return
		}
		if isInterruptKey(b) {
			interruptSelf()
			continue
		}
		if b != 0x1b { // ESC
			if b < utf8.RuneSelf {
				chatKey(rune(b))
			} else {
				if err := reader.UnreadByte(); err != nil {
					continue
				}
				r, _, err := reader.ReadRune()
				if err == nil {
					chatKey(r)
				}
			}
			continue
		}
		if reader.Buffered() == 0 {
			chatKey(keys.Esc) // Esc alone: a sequence comes in one read
			continue
		}
		a, err := reader.ReadByte()
		if err != nil {
			continue
		}
		if a == 'O' { // SS3: the arrows in application cursor mode
			if c, e := reader.ReadByte(); e == nil {
				if k, ok := arrowKeys[c]; ok {
					chatKey(k)
				}
			}
			continue
		}
		if a != '[' {
			continue
		}
		kind, err := reader.ReadByte()
		if err != nil {
			return
		}
		if k, ok := arrowKeys[kind]; ok {
			chatKey(k)
			continue
		}
		switch kind {
		case '0': // ESC[0n, the answer to the status query after a frame
			if c, e := reader.ReadByte(); e == nil && c == 'n' {
				device.TerminalAck()
			}
		case '<':
			if evt, ok := parseSGRMouseTail(reader); ok {
				handleMouseEvent(evt)
			}
		case '3': // ESC[3~, the Delete key (vt(1) -x sends it for Del)
			if c, e := reader.ReadByte(); e == nil && c == '~' && deleteKeyInterrupts {
				interruptSelf()
			}
		case '2':
			seq := []byte{kind}
			for len(seq) < 4 {
				c, e := reader.ReadByte()
				if e != nil {
					return
				}
				seq = append(seq, c)
			}
			if string(seq) == "200~" {
				var paste strings.Builder
				window := make([]byte, 0, 6)
				for {
					c, e := reader.ReadByte()
					if e != nil {
						return
					}
					window = append(window, c)
					if len(window) > 6 {
						paste.WriteByte(window[0])
						window = window[1:]
					}
					if string(window) == "\x1b[201~" {
						break
					}
				}
				chatPaste(paste.String())
			}
		}
	}
}

func parseSGRMouse(r *bufio.Reader) (mouseEvent, bool) {
	var evt mouseEvent
	next, err := r.ReadByte()
	if err != nil || next != '[' {
		return evt, false
	}
	next, err = r.ReadByte()
	if err != nil || next != '<' {
		return evt, false
	}
	return parseSGRMouseTail(r)
}

func parseSGRMouseTail(r *bufio.Reader) (mouseEvent, bool) {
	var evt mouseEvent
	btn, sep, err := readMouseComponent(r)
	if err != nil || sep != ';' {
		return evt, false
	}
	col, sep, err := readMouseComponent(r)
	if err != nil || sep != ';' {
		return evt, false
	}
	row, final, err := readMouseComponent(r)
	if err != nil {
		return evt, false
	}
	evt.button = btn
	evt.col = col
	evt.row = row
	evt.pressed = final == 'M'
	return evt, true
}

func readMouseComponent(r *bufio.Reader) (int, byte, error) {
	val := 0
	for {
		b, err := r.ReadByte()
		if err != nil {
			return 0, 0, err
		}
		if b >= '0' && b <= '9' {
			val = val*10 + int(b-'0')
			continue
		}
		return val, b, nil
	}
}

func handleMouseEvent(evt mouseEvent) {
	if !evt.pressed {
		return
	}
	if evt.button&0x03 != 0 {
		return
	}

	if HomeShown() {
		homeClick(evt.col, evt.row)
		return
	}

	if menuOpen() {
		// Any click closes the menu; one on an item does it first.
		selfMenuClick(evt.col, evt.row)
		RequestRedraw()
		return
	}

	if !api.ChatConnected() && !HomeShown() && statusClick(evt.col, evt.row) {
		// the status screen's item: the dial's x, a ringing call's ✓ or x
		return
	}
	if statusClickHandlePoint(evt.col, evt.row) {
		return
	}
	if api.ChatConnected() && chatAttachClick(evt.col, evt.row) { // the paperclip: a file to send
		return
	}
	if api.ChatConnected() && captionClick(evt.col, evt.row) { // the captions are on the call's screen
		RequestRedraw()
		return
	}

	switch viewportForPoint(evt.col, evt.row) {
	case viewportSelf:
		setSelfMenu(true)
	case viewportPeer: // its sound and its video
		setPeerMenu(true)
	default:
		return
	}
	RequestRedraw()
}

// hoverMenu is the video view whose menu the pointer opened (none: no
// menu, or one opened by keys or a click).
var hoverMenu struct {
	sync.Mutex
	opened viewportID
}

// HoverAt is the pointer over a cell (1-based; 0, 0: out of the window): on
// a call's video view its menu shows, leaving the view hides the menu it
// showed.
func HoverAt(col, row int) {
	if !api.ChatConnected() {
		return
	}
	vp := viewportNone
	if col > 0 && row > 0 {
		vp = viewportForPoint(col, row)
	}
	hoverMenu.Lock()
	opened := hoverMenu.opened
	switch {
	case vp == viewportSelf && !selfMenuOpen():
		setSelfMenu(true)
		hoverMenu.opened = viewportSelf
	case vp == viewportPeer && !peerMenuOpen():
		setPeerMenu(true)
		hoverMenu.opened = viewportPeer
	case vp == viewportNone && opened != viewportNone:
		if menuOpen() {
			setSelfMenu(false) // the menu it showed goes
		}
		hoverMenu.opened = viewportNone
	default:
		hoverMenu.Unlock()
		return
	}
	hoverMenu.Unlock()
	RequestRedraw()
}

func enableMouseReporting() {
	fmt.Fprint(os.Stdout, "\x1b[?1000h\x1b[?1006h")
}

func disableMouseReporting() {
	fmt.Fprint(os.Stdout, "\x1b[?1000l\x1b[?1006l")
}

type viewportID int

const (
	viewportNone viewportID = iota
	viewportSelf
	viewportPeer
)

func viewportForPoint(col, row int) viewportID {
	ts, ok := termSizeSnapshot()
	if !ok {
		return viewportNone
	}
	canvasCols := ts.Cols - 2*termSide
	canvasRows := ts.Rows - 2*termBorder
	if canvasCols <= 0 || canvasRows <= 0 {
		return viewportNone
	}
	canvasTop := termBorder + 1

	if col < termSide+1 || col >= termSide+1+canvasCols || row < canvasTop || row >= canvasTop+canvasRows {
		return viewportNone
	}

	if !api.ChatConnected() {
		return viewportNone // no call on the screen
	}

	slots, ok := calcViewportSlots(ts.Cols, ts.Rows)
	if !ok {
		return viewportNone
	}

	if slots.orient == 'V' {
		slotHeight := slots.selfSlot.rows
		if slotHeight <= 0 {
			return viewportNone
		}
		if row < canvasTop+slotHeight {
			return viewportSelf
		}
		return viewportPeer
	}
	if row >= canvasTop+slots.selfSlot.rows {
		return viewportNone
	}
	groupCols := slots.selfSlot.cols + slots.gap + slots.peerSlot.cols
	videoLeft := termSide + 1 + max(0, (ts.Cols-2*termSide-groupCols)/2)
	if slots.selfSlot.cols <= 0 || slots.peerSlot.cols <= 0 {
		return viewportNone
	}
	if col >= videoLeft && col < videoLeft+slots.selfSlot.cols {
		return viewportSelf
	}
	peerLeft := videoLeft + slots.selfSlot.cols + slots.gap
	if col >= peerLeft && col < peerLeft+slots.peerSlot.cols {
		return viewportPeer
	}
	return viewportNone
}

// interruptSelf stops Say as an interrupt from the terminal would: the raw
// mode some systems need for keys also turns off the terminal's own interrupt.
// With a stop installed (SetInterrupt) it calls that: Windows cannot send a
// process an interrupt, so the signal did nothing there (the window's close
// button and Ctrl+C left Say running).
func interruptSelf() {
	if stop := interruptStop.Load(); stop != nil {
		(*stop)()
		return
	}
	if p, err := os.FindProcess(os.Getpid()); err == nil {
		_ = p.Signal(os.Interrupt)
	}
}

var interruptStop atomic.Pointer[func()]

// SetInterrupt installs how Say is stopped as by an interrupt: what Ctrl+C
// and the window's close button do.
func SetInterrupt(stop func()) {
	if stop == nil {
		interruptStop.Store(nil)
		return
	}
	interruptStop.Store(&stop)
}
