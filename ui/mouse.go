package ui

import (
	"bufio"
	"context"
	"fmt"
	"github.com/svanichkin/say/hud"
	"github.com/svanichkin/say/keys"
	"github.com/svanichkin/say/term"
	"github.com/svanichkin/saycore/api"
	xterm "golang.org/x/term"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"
)

type mouseEvent struct {
	button  int
	col     int
	row     int
	pressed bool
}

func startMouseTracker(ctx context.Context) func() {
	stdinFD, stdoutFD := int(os.Stdin.Fd()), int(os.Stdout.Fd())
	if !xterm.IsTerminal(stdinFD) || !xterm.IsTerminal(stdoutFD) {
		api.LogV("[term] mouse tracker disabled: stdio is not a TTY")
		return func() {}
	}
	restore, err := prepareTTYForMouse(stdinFD)
	if err != nil {
		api.LogV("[term] mouse tracker disabled: %v", err)
		return func() {}
	}
	enableMouseReporting()
	fmt.Fprint(os.Stdout, "\x1b[?2004h")
	go mouseEventLoop(ctx)
	return terminalRestore(restore)
}

func stopPaste() { fmt.Fprint(os.Stdout, "\x1b[?2004l") }

// arrowKeys are the arrows' final bytes (ESC [ A, ESC O A).
var arrowKeys = map[byte]rune{'A': keys.Up, 'B': keys.Down, 'C': keys.Right, 'D': keys.Left}

func mouseEventLoop(ctx context.Context) {
	// The loop ends only when the terminal can no longer be read: it is
	// gone. Where closing it sends no hangup (Plan 9: vt exits), Say would
	// keep running unseen, holding its ports; stop it instead.
	defer func() {
		if exitOnInputLoss && ctx.Err() == nil {
			interruptSelf()
		}
	}()
	actions := terminalInput{key: KeyInput, paste: PasteInput, click: ClickAt, interrupt: interruptSelf, ack: term.TerminalAck}
	actions.read(ctx, bufio.NewReader(os.Stdin))
}

func (in terminalInput) read(ctx context.Context, reader *bufio.Reader) {
	for ctx.Err() == nil {
		b, err := reader.ReadByte()
		if err != nil || ctx.Err() != nil {
			return
		}
		if isInterruptKey(b) {
			in.interrupt()
			continue
		}
		if b != 0x1b { // ESC
			if b < utf8.RuneSelf {
				in.key(rune(b))
			} else {
				if err := reader.UnreadByte(); err != nil {
					continue
				}
				r, _, err := reader.ReadRune()
				if err == nil {
					in.key(r)
				}
			}
			continue
		}
		if reader.Buffered() == 0 {
			in.key(keys.Esc) // Esc alone: a sequence comes in one read
			continue
		}
		a, err := reader.ReadByte()
		if err != nil {
			continue
		}
		if a == 'O' { // SS3: the arrows in application cursor mode
			if c, e := reader.ReadByte(); e == nil {
				if k, ok := arrowKeys[c]; ok {
					in.key(k)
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
			in.key(k)
			continue
		}
		switch kind {
		case '0': // ESC[0n, the answer to the status query after a frame
			if c, e := reader.ReadByte(); e == nil && c == 'n' {
				in.ack()
			}
		case '<':
			if evt, ok := parseSGRMouseTail(reader); ok {
				if evt.pressed && evt.button&3 == 0 {
					in.click(evt.col, evt.row)
				}
			}
		case '3': // ESC[3~, the Delete key (vt(1) -x sends it for Del)
			if c, e := reader.ReadByte(); e == nil && c == '~' && deleteKeyInterrupts {
				in.interrupt()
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
				in.paste(paste.String())
			}
		}
	}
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

	if _, on := joinShown(); on {
		JoinOver()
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
	if api.ChatConnected() && chatActClick(evt.col, evt.row) { // a file's ✓ or x: taken, declined, stopped
		RequestRedraw()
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
		if pixelMode && col > 0 && row > 0 && HomeShown() {
			hoverPairing(col, row)
		}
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
	if !ok || !api.ChatConnected() { // no call on the screen
		return viewportNone
	}
	p, ok := callPlaces(ts.Cols, ts.Rows)
	in := func(r hud.Rect) bool {
		return col >= r.Col && col < r.Col+r.Cols && row >= r.Row && row < r.Row+r.Rows
	}
	switch {
	case !ok:
		return viewportNone
	case in(p.Self):
		return viewportSelf
	case in(p.Peer):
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
