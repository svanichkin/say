package ui

import (
	"context"
	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/clip"
	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/hud"
	"github.com/svanichkin/say/internal/uiprobe"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/say/term"
	"github.com/svanichkin/saycore/api"
	"github.com/svanichkin/saycore/codec"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// termBorder and termSeparator are the margins round the canvas and
// between the video panes, in cells. The window (SetPixelMode) widens them:
// its pane frames stick out with plates, brackets and circuit lines.
var (
	termBorder    = 1
	termSeparator = 1
)

// termSide and termGap are the same margins across: left and right of the
// canvas and between the panes side by side, in columns. The terminal keeps
// them equal to the ones above; the window gives them more air.
var (
	termSide = 1
	termGap  = 1
)

const testCardDelay = 3 * time.Second
const (
	localFrameType  = "local"
	remoteFrameType = "remote"
)

// renderer is the drawing loop running (EnsureRenderer; stop nil: none).
var renderer struct {
	sync.Mutex
	stop func()
	done <-chan struct{}
}

// UI invalidation channel: request re-render when frames or size change.
var redrawCh = make(chan struct{}, 1)
var windowHidden atomic.Bool

// SetWindowHidden pauses the classic desktop screen, including when the
// native window is in use. A single redraw on return reads the latest state.
func SetWindowHidden(hidden bool) {
	windowHidden.Store(hidden)
	if hidden {
		home.Lock()
		stopAnimLocked()
		home.Unlock()
		stopHomePreview()
		updateNoiseAnimation(false)
	}
	RequestRedraw()
}

type colorFilterSpec struct {
	key      string
	tint     [3]int
	strength float64
	contrast float64
}

var colorFilterPresets = map[string]*colorFilterSpec{
	"red": {
		key:      "red",
		tint:     [3]int{255, 0, 0},
		strength: 1.0,
		contrast: 1.3,
	},
	"orange": {
		key:      "orange",
		tint:     [3]int{255, 128, 0},
		strength: 1.0,
		contrast: 1.3,
	},
	"yellow": {
		key:      "yellow",
		tint:     [3]int{255, 255, 0},
		strength: 1.0,
		contrast: 1.3,
	},
	"green": {
		key:      "green",
		tint:     [3]int{0, 255, 0},
		strength: 1.0,
		contrast: 1.3,
	},
	"teal": {
		key:      "teal",
		tint:     [3]int{0, 255, 255},
		strength: 1.0,
		contrast: 1.3,
	},
	"blue": {
		key:      "blue",
		tint:     [3]int{0, 0, 255},
		strength: 1.0,
		contrast: 1.3,
	},
	"purple": {
		key:      "purple",
		tint:     [3]int{255, 0, 255},
		strength: 1.0,
		contrast: 1.3,
	},
	"pink": {
		key:      "pink",
		tint:     [3]int{255, 64, 160},
		strength: 1.0,
		contrast: 1.3,
	},
	"gray": {
		key:      "gray",
		tint:     [3]int{255, 255, 255},
		strength: 1.0,
		contrast: 1.3,
	},
	"bw": {
		key:      "bw",
		tint:     [3]int{255, 255, 255},
		strength: 1.0,
		contrast: 1.3,
	},
}

var activeColorFilter atomic.Pointer[colorFilterSpec]

var (
	frameFeedMu sync.RWMutex
	frameFeed   chan *term.TerminalFrame

	glyphCodepoints  = codec.GlyphCodepoints()
	glyphTexts       []string // each as a cell's text (a space: none), all one column wide
	glyphIndexLookup map[int]int

	statusMu      sync.RWMutex
	statusMessage string
)

type statusClickRect struct {
	row      int
	startCol int
	endCol   int
}

// A copyable status has a button under it; once pressed it says so for a
// while.
const (
	statusCopyFeedbackDelay = 2 * time.Second
)

var statusClickState struct {
	sync.Mutex
	active      bool
	baseMessage string
	copied      bool
	clipboard   string
	areas       []statusClickRect
	timer       *time.Timer
}

var ()

type noiseSlotState struct {
	active  bool
	since   time.Time
	pattern bool
}

type noiseSlotStore struct {
	sync.Mutex
	local  noiseSlotState
	remote noiseSlotState
}

var noiseSlots noiseSlotStore

var noiseAnimator struct {
	sync.Mutex
	cancel context.CancelFunc
}

func init() {
	api.OnPingChange(RequestRedraw) // the route shown next to the ping
	glyphIndexLookup = make(map[int]int, len(glyphCodepoints))
	glyphTexts = make([]string, len(glyphCodepoints))
	for i, cp := range glyphCodepoints {
		if cp != ' ' {
			glyphTexts[i] = string(rune(cp))
		}
		glyphIndexLookup[cp] = i
	}
}

// SetStatusMessage updates the fallback text rendered when no frames are available.
// The message is trimmed; pass an empty string to clear it.
func SetStatusMessage(msg string) {
	setStatusMessageInternal(msg, false)
}

// SetCopyableStatus shows the provided message with a button under it that
// copies clipboard (OSC 52).
func SetCopyableStatus(msg, clipboard string) {
	trimmedMsg := strings.TrimSpace(msg)
	if trimmedMsg == "" || strings.TrimSpace(clipboard) == "" {
		SetStatusMessage(msg)
		return
	}
	setStatusMessageInternal(trimmedMsg, false)
	enableStatusClick(trimmedMsg, clipboard)
}

func setStatusMessageInternal(msg string, preserveClick bool) {
	trimmed := strings.TrimSpace(msg)
	statusMu.Lock()
	statusMessage = trimmed
	statusMu.Unlock()
	if !preserveClick {
		resetStatusClickState()
	}
	RequestRedraw()
}

func currentStatusMessage() string {
	if s := homeStatus(); s != "" { // a call dialled from the menu: where it is
		return s
	}
	statusMu.RLock()
	defer statusMu.RUnlock()
	return statusMessage
}

func enableStatusClick(msg, clipboard string) {
	trimmedClip := strings.TrimSpace(clipboard)
	if msg == "" || trimmedClip == "" {
		return
	}
	statusClickState.Lock()
	defer statusClickState.Unlock()
	if statusClickState.timer != nil {
		statusClickState.timer.Stop()
		statusClickState.timer = nil
	}
	statusClickState.active = true
	statusClickState.baseMessage = msg
	statusClickState.copied = false
	statusClickState.clipboard = trimmedClip
	statusClickState.areas = nil
	RequestRedraw()
}

func resetStatusClickState() {
	statusClickState.Lock()
	defer statusClickState.Unlock()
	if statusClickState.timer != nil {
		statusClickState.timer.Stop()
		statusClickState.timer = nil
	}
	statusClickState.active = false
	statusClickState.baseMessage = ""
	statusClickState.copied = false
	statusClickState.clipboard = ""
	statusClickState.areas = nil
}

// statusCopyButton is the button's label when msg is the copyable status
// ("" when it is not).
func statusCopyButton(msg string) string {
	trimmed := strings.TrimSpace(msg)
	statusClickState.Lock()
	defer statusClickState.Unlock()
	if !statusClickState.active || trimmed == "" || trimmed != statusClickState.baseMessage {
		return ""
	}
	if statusClickState.copied {
		return lang.T(lang.Copied)
	}
	return lang.T(lang.Copy)
}

func statusClickUpdateAreas(rects []statusClickRect) {
	statusClickState.Lock()
	defer statusClickState.Unlock()
	if !statusClickState.active {
		statusClickState.areas = nil
		return
	}
	statusClickState.areas = append(statusClickState.areas[:0], rects...)
}

func statusClickClearAreas() {
	statusClickState.Lock()
	statusClickState.areas = nil
	statusClickState.Unlock()
}

// statusClickHandlePoint copies the status when the click is on its button,
// and the button says Copied for a while.
func statusClickHandlePoint(col, row int) bool {
	statusClickState.Lock()
	if !statusClickState.active || len(statusClickState.areas) == 0 {
		statusClickState.Unlock()
		return false
	}
	hit := false
	for _, rect := range statusClickState.areas {
		if row == rect.row && col >= rect.startCol && col <= rect.endCol {
			hit = true
			break
		}
	}
	if !hit {
		statusClickState.Unlock()
		return false
	}
	clipboard := statusClickState.clipboard
	statusClickState.copied = true
	if statusClickState.timer != nil {
		statusClickState.timer.Stop()
	}
	statusClickState.timer = time.AfterFunc(statusCopyFeedbackDelay, func() {
		statusClickState.Lock()
		statusClickState.copied = false
		statusClickState.timer = nil
		statusClickState.Unlock()
		RequestRedraw()
	})
	statusClickState.Unlock()

	if clipboard != "" {
		clip.Copy(clipboard)
	}
	RequestRedraw()
	return true
}

func setFrameFeed(ch chan *term.TerminalFrame) {
	frameFeedMu.Lock()
	frameFeed = ch
	frameFeedMu.Unlock()
}

func enqueueFrame(tf *term.TerminalFrame) {
	if tf == nil {
		return
	}
	frameFeedMu.RLock()
	ch := frameFeed
	frameFeedMu.RUnlock()
	if ch == nil {
		return
	}
	select {
	case ch <- tf:
	default:
		select {
		case <-ch:
			// The dropped frame's cells never reached the screen.
			screenDirty.Store(true)
		default:
		}
		select {
		case ch <- tf:
		default:
			screenDirty.Store(true)
		}
	}
}

// RequestRedraw enqueues a redraw event for the terminal renderer.
func RequestRedraw() {
	select {
	case redrawCh <- struct{}{}:
	default:
	}
}

// ColorFilterActive reports whether frames are drawn through a colour filter,
// which keeps only their brightness.
func ColorFilterActive() bool {
	return activeColorFilter.Load() != nil
}

// SetColorFilter applies a named tint to subsequent frame renders. Empty key clears the filter.
func SetColorFilter(key string) {
	normalized := strings.ToLower(strings.TrimSpace(key))
	if normalized == "" {
		activeColorFilter.Store(nil)
		RequestRedraw()
		return
	}
	if spec, ok := colorFilterPresets[normalized]; ok {
		activeColorFilter.Store(spec)
	} else {
		activeColorFilter.Store(nil)
	}
	RequestRedraw()
}

// EnsureRenderer starts the drawing loop, unless it was (and not stopped
// since: StopRenderer).
func EnsureRenderer(ctx context.Context) { _ = startRenderer(ctx) }

func startRenderer(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	renderer.Lock()
	defer renderer.Unlock()
	if renderer.stop != nil {
		return nil
	}
	var err error
	renderer.stop, renderer.done, err = startTermImgRenderer(ctx)
	return err
}

// StopRenderer ends the drawing loop of a window closed (a phone's, its other
// look shown); EnsureRenderer starts it again.
func StopRenderer() {
	renderer.Lock()
	defer renderer.Unlock()
	if renderer.stop == nil {
		return
	}
	renderer.stop()
	<-renderer.done
	renderer.stop, renderer.done = nil, nil
}

// TermSize represents the terminal size in character cells.
type TermSize struct {
	Cols int
	Rows int
}

type ViewportSize struct {
	Cols int
	Rows int
}

var (
	termSizeMu      sync.Mutex
	termSizeLast    TermSize
	termSizeLastSet bool

	selfSlotMu   sync.RWMutex
	selfViewport hud.CallPlaces

	viewportMu      sync.Mutex
	viewportLast    ViewportSize
	viewportLastSet bool
)

// setTermSize keeps the terminal's size, for the clicks (mouse.go).
func setTermSize(cols, rows int) {
	termSizeMu.Lock()
	termSizeLast, termSizeLastSet = TermSize{Cols: cols, Rows: rows}, cols > 0 && rows > 0
	termSizeMu.Unlock()
}

func termSizeSnapshot() (TermSize, bool) {
	termSizeMu.Lock()
	defer termSizeMu.Unlock()
	if !termSizeLastSet {
		return TermSize{}, false
	}
	return termSizeLast, true
}

// CurrentViewport is the peer pane size for the terminal as it is now.
func CurrentViewport() (ViewportSize, bool) {
	if cols, rows, err := term.GetTermSize(); err == nil && cols > 0 && rows > 0 {
		if p, ok := callPlaces(cols, rows); ok {
			c, r := detailSize(p.Peer.Cols, p.Peer.Rows)
			return ViewportSize{Cols: c, Rows: r}, true
		}
	}
	viewportMu.Lock()
	defer viewportMu.Unlock()
	return viewportLast, viewportLastSet
}

func broadcastViewportSize(cols, rows int) {
	if cols <= 0 || rows <= 0 {
		return
	}
	vs := ViewportSize{Cols: cols, Rows: rows}

	viewportMu.Lock()
	if viewportLastSet && viewportLast == vs {
		viewportMu.Unlock()
		return
	}
	viewportLast = vs
	viewportLastSet = true
	viewportMu.Unlock()
	api.ViewChanged(cols, rows) // the peer is told in a call
}

// setSelfTermSize updates the cached viewport slot dimensions for the local terminal
// and returns the peer viewport area derived from the current layout math.
func setSelfTermSize(cols, rows int) (peerCols, peerRows int, ok bool) {
	if cols <= 0 || rows <= 0 {
		return 0, 0, false
	}

	if p, ok := callPlaces(cols, rows); ok {
		selfSlotMu.Lock()
		selfViewport = p
		selfSlotMu.Unlock()
		layout := "side by side"
		if p.Stacked {
			layout = "one under the other"
		}
		// Logged when it changes: it is asked for on every frame drawn.
		if key := [4]int{cols, rows, p.Self.Cols, p.Self.Rows}; key != lastSelfLogged.Swap(key) {
			api.LogV("[term] self window %dx%d, the views %s, %dx%d cells (~%dx%d px)",
				cols, rows, layout, p.Self.Cols, p.Self.Rows, p.Self.Cols*4, p.Self.Rows*8)
		}
		peerCols, peerRows := detailSize(p.Peer.Cols, p.Peer.Rows)
		return peerCols, peerRows, true
	}
	if key := [4]int{cols, rows}; key != lastSelfLogged.Swap(key) {
		api.LogV("[term] self window %dx%d", cols, rows)
	}
	return 0, 0, false
}

// lastSelfLogged is the window size and slot last logged.
var lastSelfLogged swapKey

type swapKey struct {
	sync.Mutex
	v [4]int
}

// Swap stores v and returns what was there.
func (k *swapKey) Swap(v [4]int) [4]int {
	k.Lock()
	defer k.Unlock()
	old := k.v
	k.v = v
	return old
}

// SelfSlot returns the current viewport slot dimensions for the local terminal.
func SelfSlot() (cols, rows int, ok bool) {
	selfSlotMu.RLock()
	defer selfSlotMu.RUnlock()
	if selfViewport.Self.Cols <= 0 || selfViewport.Self.Rows <= 0 {
		return 0, 0, false
	}
	cols, rows = detailSize(selfViewport.Self.Cols, selfViewport.Self.Rows)
	return cols, rows, true
}

// startTermImgRenderer запускает рендер луп и возвращает stop-функцию и done-канал.
func startTermImgRenderer(parent context.Context) (func(), <-chan struct{}, error) {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	frameCh := make(chan *term.TerminalFrame, 2)
	setFrameFeed(frameCh)

	terminal, err := term.StartTerminal(frameCh, ctx.Done(), nil)
	if err != nil {
		setFrameFeed(nil)
		close(frameCh)
		close(done)
		cancel()
		return nil, nil, err
	}

	go func() {
		defer close(done)
		defer func() {
			setFrameFeed(nil)
			close(frameCh)
			if terminal != nil {
				<-terminal.Done()
			}
		}()

		var lastCols, lastRows int
		var lastBlink bool
		const poll = 50 * time.Millisecond
		tick := time.NewTicker(poll)
		paused := false
		defer tick.Stop()

		// Frames of both panes arrive independently; a request shortly after
		// a render waits for the rest of renderMinInterval, so one render
		// shows both panes' news instead of each pane triggering its own.
		var lastRender time.Time
		var deferred <-chan time.Time
		// While the terminal has not processed the previous frame, rendering
		// waits for its answer (see term.TerminalBusy) and then draws the
		// latest state once, instead of queueing frames inside the terminal.
		var waiting atomic.Bool
		var renders, waits int
		statsAt := time.Now()
		term.SetTerminalAckHandler(func() {
			if waiting.Swap(false) {
				RequestRedraw()
			}
		})
		defer term.SetTerminalAckHandler(nil)
		render := func() {
			deferred = nil
			if windowHidden.Load() {
				if !paused {
					paused = true
					tick.Stop()
					updateNoiseAnimation(false)
				}
				return
			}
			if paused {
				paused = false
				tick.Reset(poll)
			}
			if term.TerminalBusy() {
				waits++
				waiting.Store(true)
				// The answer may have arrived just before waiting was set.
				if term.TerminalBusy() || !waiting.Swap(false) {
					return
				}
			}
			renderTermFrames()
			lastRender = time.Now()
			renders++
			if now := lastRender; now.Sub(statsAt) >= time.Second {
				acks, mean := term.TerminalAckStats()
				api.LogV("[term] %d frames/s to the terminal, %d answered, mean answer %v, waited %d times",
					renders, acks, mean.Round(time.Millisecond), waits)
				renders, waits, statsAt = 0, 0, now
			}
		}

		// Initial draw so the UI is not blank until the first event arrives.
		render()

		for {
			select {
			case <-ctx.Done():
				return

			case <-redrawCh:
				// Коалесцируем несколько запросов в один.
				for {
					select {
					case <-redrawCh:
						continue
					default:
						break
					}
					break
				}
				if deferred != nil {
					continue // a render is already scheduled
				}
				if wait := renderMinInterval - time.Since(lastRender); wait > 0 {
					deferred = time.After(wait)
					continue
				}
				render()

			case <-deferred:
				render()

			case <-tick.C:
				// A lost status reply must not strand the last pending redraw.
				if waiting.Load() && !term.TerminalBusy() && waiting.Swap(false) {
					render()
				}
				cols, rows, err := term.GetTermSize()
				if err != nil {
					continue
				}
				// Redraw when the cursor blinks, even if no video frame arrives.
				blink := (api.ChatConnected() || homeFieldChosen()) && inputCursorVisible(time.Now())
				if cols != lastCols || rows != lastRows || blink != lastBlink {
					lastCols, lastRows, lastBlink = cols, rows, blink
					render()
				}
			}
		}
	}()

	return cancel, done, nil
}

// renderMinInterval is the shortest time between two renders of the call
// screen (at most 40 per second).
const renderMinInterval = 25 * time.Millisecond

func renderTermFrames() {
	cols, rows, err := term.GetTermSize()
	if err != nil {
		return
	}
	peerCols, peerRows, havePeerViewport := setSelfTermSize(cols, rows)
	setTermSize(cols, rows)
	if havePeerViewport {
		broadcastViewportSize(peerCols, peerRows)
	}
	cv := screenCanvas(cols, rows)
	if pixelMode {
		if show := windowShow.Load(); show != nil {
			(*show)(cv.g)
		}
		return
	}
	data, full := terminal.frame(cv.g)
	data += gfxOutput(cols, rows, full)
	if data != "" {
		enqueueFrame(&term.TerminalFrame{Data: data})
	}
}

// terminal is what the terminal was sent (the renderer's alone).
var terminal termOut

// windowShow is where the window takes the screen (SetWindow).
var windowShow atomic.Pointer[func(*cells.Grid)]

// SetWindow is where the window takes each screen drawn: show keeps g (a
// new one every time) to draw it.
func SetWindow(show func(*cells.Grid)) { windowShow.Store(&show) }

// screenCanvas is the screen as it is now, cols x rows: the call, home or
// the status.
func screenCanvas(cols, rows int) *canvas {
	uiprobe.Grid.Inc()
	cv := newCanvas(cols, rows)
	if api.ChatConnected() {
		if !renderChatScreen(cv, cols, rows) {
			// The call does not fit: say so, rather than leave whatever was
			// on the screen before (the call goes on, its sound too).
			cv = newCanvas(cols, rows)
			renderConnectionScreen(cv, cols, rows, lang.T(lang.LinkActive)+"\n"+lang.T(lang.TooSmall))
		}
	} else if HomeShown() {
		setSelfMenu(false) // the call's menu goes with the call
		homeMoving = false
		renderHomeScreen(cv, cols, rows)
		updateNoiseAnimation(homeMoving) // the call's panes' noise is gone; a picture in motion
	} else {
		setSelfMenu(false) // the call's menu goes with the call
		updateNoiseAnimation(false)
		status := currentStatusMessage()
		if text, on := joinShown(); on {
			status = text
		}
		renderConnectionScreen(cv, cols, rows, status)
	}
	return cv
}

// renderConnectionScreen keeps the pre-call UI focused on connection progress.
// The video and chat layout is shown only after the TCP session handshake.
func renderConnectionScreen(cv *canvas, cols, rows int, status string) {
	if strings.TrimSpace(status) == "" {
		status = lang.T(lang.Standby) + "\n" + lang.T(lang.AwaitSignal)
	}
	buildStatusScreen(cv, cols, rows, status)
}

// renderChatScreen draws the call's video panes, conversation, and input line.
// Every visible cell is rewritten on each call, so the screen is cleared only
// when the layout changes.
func renderChatScreen(cv *canvas, cols, rows int) bool {
	local, _, localAt := localFrameSnapshot()
	remote, _, remoteAt := remoteFrameSnapshot()
	places, ok := callPlaces(cols, rows) // where everything is: a terminal's, the window's, a tablet's, a phone's one layout
	if !ok {
		return false
	}
	chat := places.Chat
	inputRow := chat.Row + chat.Rows - 1
	chatRows := chat.Rows - 2 // the talk's: a blank row over the line typed in
	if chatRows < 1 {
		return false
	}
	// The conversation's columns: some room inside the frames that are drawn.
	chatPad := 0
	switch {
	case pixelMode:
		chatPad = 2
	case gfxHUD:
		chatPad = 1
	}
	chatLeft, chatCols := chat.Col+chatPad, chat.Cols-2*chatPad
	statusClickClearAreas()

	// The screen blank: the borders, the margins, the separators.
	cv.clearAll()

	// The terminal's frames: known before the video, which leaves their
	// cells (the panes' cut corners) to them. What the screen showed there
	// is forgotten, so the video never takes them back by itself.
	var canvas *hudCanvas
	if termHUD {
		canvas = newHUDCanvas()
		pane := func(in hud.Rect, remote, menu bool) {
			face := faceAt(remote)
			_, round := face.Shape(1, 0)
			edge, shine := face.Edge(), face.Shine()
			if menu { // its frame round the items
				edge, shine = look.Edge{}, look.Shine{}
			}
			if gfxHUD {
				gfxScene.Panes = append(gfxScene.Panes, gfxPane(in, remote, round, edge, shine))
				round, edge = 0, look.Edge{} // in characters its cells alone, to stay blank
			} else if menu {
				round = 0
			}
			hudPane(canvas, in, remote, round, edge, shine)
		}
		if gfxHUD {
			gfxBegin()
		}
		pane(places.Self, false, selfMenuOpen())
		pane(places.Peer, true, peerMenuOpen())
		hudWindowBorder(canvas, cols, rows)
		if gfxHUD {
			// The frames go as an image: their cells stay blank, and
			// so do the video's cells outside the frames' inner line.
			gfxBorder()
			canvas.blank()
			for k, c := range gfxVideoMask(gfxScene, gfxGrid(cols, rows)).cells {
				canvas.cells[k] = c
			}
		}
		hudVideoMask = canvas
	}

	now := time.Now()
	localIdle := false
	if selfMenuOpen() {
		writeSelfMenu(cv, places.Self)
	} else {
		localIdle = writeChatPane(cv, local, localAt, localFrameType, lang.T(lang.NoSignal)+" CAM", now, places.Self)
	}
	remoteIdle := false
	switch {
	case peerMenuOpen():
		writePeerMenu(cv, places.Peer)
	case !api.CallSwitchOn(api.CallVideo):
		// Not shown: as a signal lost, the noise, then the test card, its
		// label the usual (V MUTE under the pane).
		remoteIdle = writeChatPane(cv, nil, time.Time{}, remoteFrameType, lang.T(lang.NoSignal)+" NET", now, places.Peer)
	default:
		remoteIdle = writeChatPane(cv, remote, remoteAt, remoteFrameType, lang.T(lang.NoSignal)+" NET", now, places.Peer)
	}
	hudVideoMask = nil
	// Animate the noise while a pane has no signal.
	updateNoiseAnimation(localIdle || remoteIdle)

	// The captions and the ping as every screen of Say reads them: what is switched
	// off in place of its rate (our microphone and camera, the peer's sound
	// and video), the frames a second the core counted.
	ping := callView().Ping()
	selfCap, peerCap := callView().Caption(false), callView().Caption(true)
	la, lv, ra, rv := selfCap.A, selfCap.V, peerCap.A, peerCap.V
	localCaption, remoteCaption := selfCap.Line, peerCap.Line
	if ping.Line != "" && !framed() { // the window shows it between the panes
		remoteCaption += " " + ping.Line
	}
	selfText := writeVideoCaption(cv, places.Captions[0], localCaption, false)
	peerText := writeVideoCaption(cv, places.Captions[1], remoteCaption, true)
	// The rates are switches: a click on A or V turns that side's sound or
	// video off or on (as its menu's items).
	{
		var hits []menuHit
		do := func(key string) func() { return func() { _ = menus.CallMenuDo(key) } }
		hits = captionHits(hits, places.Captions[0].Row, selfText, localCaption, la, lv, do(api.CallMic), do(api.CallCamera))
		hits = captionHits(hits, places.Captions[1].Row, peerText, remoteCaption, ra, rv, do(api.CallSound), do(api.CallVideo))
		setCaptionHits(hits)
	}
	if framed() && places.Stacked {
		// One under the other: each caption on a bracketed line of its own
		// under its view, the route and the ping alone on the row between.
		shown := ping.Short
		if ping.Path != "" && hud.TextWidth(ping.Line) <= places.Ping.Cols {
			shown = ping.Line
		}
		writeGapPing(cv, places.Ping, shown)
		bracketRow(cv, places.Captions[0], selfText)
		bracketRow(cv, places.Captions[1], peerText)
	} else if framed() {
		// One bracketed line under both panes: a block at each outer end,
		// the line running from caption to ping to caption.
		// The ping may spread past the gap, up to a column short of each
		// caption; when the route's name does not fit, the ping goes alone.
		at := places.Ping
		spread := max(0, min(at.Col-selfText[1]-1, peerText[0]-1-(at.Col+at.Cols)))
		if selfText[1] == 0 || peerText[0] == 0 {
			spread = 0
		}
		shown := ping.Short
		if ping.Path != "" && hud.TextWidth(ping.Line) <= at.Cols+2*spread {
			shown = ping.Line
		}
		extra := min(spread, max(0, (hud.TextWidth(shown)-at.Cols+1)/2))
		at.Col, at.Cols = at.Col-extra, at.Cols+2*extra
		pingText := writeGapPing(cv, at, shown)
		bracketRow(cv, hud.Rect{Row: at.Row, Col: chat.Col, Cols: chat.Cols, Rows: 1}, selfText, pingText, peerText)
	}

	messages := callView().Messages()
	input, _ := callView().Input()
	// Our messages sit on the left, the peer's on the right; long messages
	// wrap. A file's line that does something now (take, decline, stop:
	// its Acts) has them on a line of their own under it, on its side.
	type chatLine struct {
		text  string
		local bool
		acts  []model.Act
	}
	var talk []chatLine
	for i := len(messages) - 1; i >= 0 && len(talk) < chatRows; i-- {
		wrapped := hud.TextWrap(sanitizeLine(messages[i].Text), chatCols)
		block := make([]chatLine, 0, len(wrapped)+1)
		for _, l := range wrapped {
			block = append(block, chatLine{text: l, local: messages[i].Local})
		}
		if acts := messages[i].Acts; len(acts) > 0 {
			block = append(block, chatLine{text: chatActsText(acts), local: messages[i].Local, acts: acts})
		}
		talk = append(block, talk...)
	}
	var actsAt []chatActAt
	if len(talk) > chatRows {
		talk = talk[len(talk)-chatRows:]
	}
	for i := 0; i < chatRows; i++ {
		row := chat.Row + i
		cv.at(row, 1).ink(resetInk).clearLine()
		if i >= len(talk) {
			continue
		}
		l := talk[i]
		// Default terminal colours: fixed light colours were unreadable on a
		// light terminal background. Sides tell the speakers apart.
		col := chatLeft
		if !l.local {
			col += max(0, chatCols-hud.TextWidth(l.text))
		}
		cv.at(row, col)
		speaker := look.Peer()
		if l.local {
			speaker = look.Self()
		}
		if len(l.acts) > 0 { // each act: its mark in its colour, its words the speaker's
			for k, a := range l.acts {
				mark, colour := chatActMark(a.Key)
				if k > 0 {
					cv.text(strings.Repeat(" ", chatActGap))
					col += chatActGap
				}
				w := hud.TextWidth(mark + " " + a.Text)
				actsAt = append(actsAt, chatActAt{row: row, col: col, cols: w, local: l.local, key: a.Key})
				if framed() {
					cv.ink(fgInk(colour)).text(mark).ink(fgInk(speaker)).text(" " + a.Text).ink(resetInk)
				} else {
					cv.text(mark + " " + a.Text)
				}
				col += w
			}
			continue
		}
		if framed() { // the window colours the speakers
			cv.ink(fgInk(speaker))
			cv.text(l.text).ink(resetInk)
		} else {
			cv.text(l.text)
		}
	}
	setChatActs(actsAt)

	cursor := " "
	if !menuOpen() { // not while a menu takes the keys
		cursor = inputCursor()
	}
	// The window's paperclip before the line: a file chosen to send (a
	// terminal types or drops its path instead).
	attach := ""
	if pixelMode && chooser() != nil {
		attach = attachSign + " "
	}
	setChatAttach(inputRow, chatLeft, hud.TextWidth(attach))
	// Keep the end of a long input visible, with room for the cursor.
	line := attach + hud.TextTail(sanitizeLine(input), chatCols-1-hud.TextWidth(attach)) + cursor
	cv.at(inputRow, 1).ink(resetInk).clearLine().at(inputRow, chatLeft)
	if framed() {
		cv.ink(fgInk(look.Self()))
	}
	cv.text(line).ink(resetInk)

	// The version, right under the input: in the window the row under the
	// chat's frame (whose bottom right keeps clear of its decoration),
	// otherwise the bottom margin. It ends short of the frame's cut corner.
	box := frameCols(chat)
	if v := shownVersion(); v != "" && hud.TextWidth(v) <= chat.Cols/2 {
		row, end := rows, chat.Col+chat.Cols-1
		if framed() {
			row, end = inputRow+2, box.Col+box.Cols-3
		}
		cv.at(row, end-hud.TextWidth(v)+1).ink(versionInk()).text(v).ink(resetInk)
	}

	if framed() {
		writeChatFrame(cv, canvas, chat, 0)
	}
	setChatFrame(chat.Row-1, box.Col, box.Cols, chat.Rows+2) // its frame's rows too
	if canvas != nil {
		// Written last, over the margins and the rows the chat clears.
		canvas.draw(cv)
	}
	return true
}

// sanitizeLine replaces control characters so a line cannot move the cursor.
func sanitizeLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
}

// writeVideoCaption draws the info bar under a video pane across its full width.
// writeGapPing writes the round trip to the peer in the gap between the
// panes' captions (the window), centred, in the brackets' orange; the gap is
// cleared when there is none yet. It returns the columns the text spans
// (1-based, [from, to)): empty without a ping.
func writeGapPing(cv *canvas, at hud.Rect, ping string) (span [2]int) {
	row, left, width := at.Row, at.Col, at.Cols
	if row <= 0 || left <= 0 || width <= 0 {
		return span
	}
	ping = hud.TextTruncate(sanitizeLine(ping), width)
	pad := width - hud.TextWidth(ping)
	cv.at(row, left).ink(defBgInk.then(fgInk(hudOrange))).text(strings.Repeat(" ", pad/2) + ping + strings.Repeat(" ", pad-pad/2)).ink(resetInk)
	return [2]int{left + pad/2, left + pad/2 + hud.TextWidth(ping)}
}

// writeVideoCaption writes a pane's caption under it, centred: on the
// panel's colours in a terminal; in the window in its owner's accent (the
// peer's for remote), on the window's black.
// It returns the columns the text spans (1-based, [from, to)).
func writeVideoCaption(cv *canvas, at hud.Rect, caption string, remote bool) (span [2]int) {
	row, left, width := at.Row, at.Col, at.Cols
	if row <= 0 || left <= 0 || width <= 0 {
		return span
	}
	// In the window the caption is on a bracketed line (drawn there, from
	// a mark): a line up to the text, a block at the outer end. They need
	// three columns on each side.
	room := width
	if framed() && width >= 7 {
		room = width - 6
	}
	caption = hud.TextTruncate(sanitizeLine(caption), room)
	pad := max(0, width-hud.TextWidth(caption))
	leftPad := pad / 2
	colors := panelColors()
	if framed() {
		self, peer := look.Self(), look.Peer()
		colors = defBgInk.then(fgInk(self))
		if remote {
			colors = defBgInk.then(fgInk(peer))
		}
	}
	cv.at(row, left).ink(colors).text(strings.Repeat(" ", leftPad))
	// What is switched off (AMUTE, VMUTE) inverted: the caption's colour
	// its background, the background its letters.
	for rest := caption; rest != ""; {
		i := strings.Index(rest, "AMUTE")
		if j := strings.Index(rest, "VMUTE"); j >= 0 && (i < 0 || j < i) {
			i = j
		}
		if i < 0 {
			cv.text(rest)
			break
		}
		cv.text(rest[:i]).ink(reverseInk).text(rest[i : i+5]).ink(forwardInk)
		rest = rest[i+5:]
	}
	cv.text(strings.Repeat(" ", pad-leftPad)).ink(resetInk)
	return [2]int{left + leftPad, left + leftPad + hud.TextWidth(caption)}
}

// writeChatPane fills a video slot with the frame (centered and clipped to
// the slot). Without a frame yet, or when frames stopped for longer than
// api.FreezeAfter, it shows animated noise and, after testCardDelay, the
// TV test card, labelled NO SIGNAL. It reports whether the pane has no signal.
func writeChatPane(cv *canvas, frame *codec.TextFrame, updatedAt time.Time, frameType, label string, now time.Time, slot hud.Rect) bool {
	_, round := faceAt(frameType == remoteFrameType).Shape(1, 0)
	return writeVideo(cv, frame, updatedAt, frameType, label, now, slot, round, false)
}

// writeVideo is writeChatPane with the pane's corners round of 100 round (in
// the window, and in a terminal whose frames are an image: the frame's, the
// video cut to them; a frame in characters stays as it is, the video is cut).
func writeVideo(cv *canvas, frame *codec.TextFrame, updatedAt time.Time, frameType, label string, now time.Time, slot hud.Rect, round int, whole bool) bool {
	top, left := slot.Row, slot.Col
	remote := frameType == remoteFrameType
	face := faceAt(remote)
	idle := frame == nil || (!updatedAt.IsZero() && now.Sub(updatedAt) > api.FreezeAfter)
	card := false // the TV's test card, not the snow with the person's picture
	if idle {
		cols, rows := detailSize(slot.Cols, slot.Rows)
		card = updateIdlePatternSlot(frameType, true, now)
		switch {
		case card && pixelMode:
			frame = testCardPixelFrame(cols, rows) // the window: drawn, not glyphs
		case card:
			frame = testCardTextFrame(cols, rows)
		case pixelMode: // the window: a TV's snow, the person's picture on it
			frame = staticPixelFrame(cols, rows, now)
			drawPortrait(frame.Pixels, face, portraitOf(remote, frame.Pixels.W, frame.Pixels.H))
		default:
			frame = portraitTextFrame(cols, rows, face, portraitOf(remote, cols*4, rows*8))
		}
	} else {
		updateIdlePatternSlot(frameType, false, now)
	}
	edge, shine := look.Edge{}, look.Shine{}
	// Fade the entire composite, including the snow behind an idle portrait.
	if !whole {
		edge, shine = face.Edge(), face.Shine()
	}
	cut := !gfxHUD || shine.Neon > 0 // a neon's frame goes round the form and cuts nothing
	if pixelMode {
		// The window draws the frame itself, fitted to the pane.
		writePixelPane(cv, frame, slot, remote, round, edge, shine, false, 0, nil)
	} else if frame != nil && frame.Cols == slot.Cols && frame.Rows == slot.Rows {
		writeTextFrameRegion(cv, dressCells(frame, suitNow(edge, shine, round, cut)), top, left, 0, 0, frame.Cols, frame.Rows)
	} else {
		// The peer may still be encoding for a previous slot size: blank the
		// pane and centre what fits.
		blank := strings.Repeat(" ", slot.Cols)
		for r := 0; r < slot.Rows; r++ {
			cv.at(top+r, left).text(blank)
		}
		if frame != nil {
			visCols, visRows := min(frame.Cols, slot.Cols), min(frame.Rows, slot.Rows)
			offCol, offRow := max(0, (frame.Cols-slot.Cols)/2), max(0, (frame.Rows-slot.Rows)/2)
			writeTextFrameRegion(cv, dressCells(frame, suitNow(edge, shine, round, cut)), top+(slot.Rows-visRows)/2, left+(slot.Cols-visCols)/2, offCol, offRow, visCols, visRows)
		}
	}
	if idle {
		// The label covers a row of pane cells; redraw it under the label
		// next time. With the person's picture in the middle (not the test
		// card), under it.
		at := slot.Rows / 2
		if !card {
			_, ph := portraitSize(face, slot.Cols*4, slot.Rows*8)
			at = slot.Rows/2 + (ph/8+1)/2 + 1 // the picture's height in rows (a cell 4 x 8)
		}
		writeLabelAt(cv, label, top, left, slot.Cols, slot.Rows, at)
	}
	return idle
}

// testCardTextFrame is the TV test card in the terminal's cells: the
// window's picture (testCardPixels) at the cells' pixels, made cells as
// video is (codec.Encoder.SelfView), so that both show the same card.
// Built once for the pane's size, again only when the size changes.
func testCardTextFrame(cols, rows int) *codec.TextFrame {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	testCardCells.Lock()
	defer testCardCells.Unlock()
	if f := testCardCells.frame; f != nil && f.Cols == cols && f.Rows == rows {
		return f
	}
	p := testCardPixels(cols*4, rows*8, 4, 8) // its edges on the cells'
	f := codec.NewEncoder(false, 0, 30, false).Cells(p, cols, rows)
	if f == nil {
		return nil
	}
	testCardCells.frame = f
	return f
}

// testCardCells is the terminal's test card for the size it was built for.
var testCardCells struct {
	sync.Mutex
	frame *codec.TextFrame
}

func clampByte(v int) byte {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return byte(v)
}

func updateNoiseAnimation(active bool) {
	noiseAnimator.Lock()
	defer noiseAnimator.Unlock()
	if active {
		if noiseAnimator.cancel != nil {
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		noiseAnimator.cancel = cancel
		go func() {
			const noiseFrameInterval = time.Second / 20
			ticker := time.NewTicker(noiseFrameInterval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					RequestRedraw()
				}
			}
		}()
	} else {
		if noiseAnimator.cancel != nil {
			noiseAnimator.cancel()
			noiseAnimator.cancel = nil
		}
	}
}

func updateIdlePatternSlot(frameType string, active bool, now time.Time) bool {
	noiseSlots.Lock()
	defer noiseSlots.Unlock()
	slot := noiseSlots.slot(frameType)
	if slot == nil {
		return false
	}
	if !active {
		*slot = noiseSlotState{}
		return false
	}
	if !slot.active {
		slot.active = true
		slot.since = now
		slot.pattern = false
	}
	if slot.pattern {
		return true
	}
	if !slot.since.IsZero() && now.Sub(slot.since) >= testCardDelay {
		slot.pattern = true
		return true
	}
	return false
}

func (s *noiseSlotStore) slot(frameType string) *noiseSlotState {
	switch frameType {
	case localFrameType:
		return &s.local
	case remoteFrameType:
		return &s.remote
	default:
		return nil
	}
}

// statusMarks are the marks a line of the status may begin with, and their
// colours: Say coming into the network (join.go), what is there and what is
// waited for.
var statusMarks = map[string]*[3]int{"✓": &look.Green, "●": &homeGrey}

func buildStatusScreen(cv *canvas, cols, rows int, message string) {
	msg := strings.TrimSpace(message)
	if msg == "" || cols <= 0 || rows <= 0 {
		statusClickClearAreas()
		return
	}

	canvasCols := cols - 2*termBorder
	canvasRows := rows - 2*termBorder
	if canvasCols <= 0 {
		canvasCols = cols
	}
	if canvasRows <= 0 {
		canvasRows = rows
	}

	shown := msg
	if framed() {
		shown = statusHeading(msg)
		// The text fits inside its frame, which leaves the side margins
		// and its own padding.
		canvasCols = max(1, cols-2*termSide-2*statusPadCols)
	}
	// Too long a line is cut in the terminal and wrapped in the window.
	var lines []string
	for _, l := range strings.Split(shown, "\n") {
		l = strings.TrimSpace(l)
		if !framed() {
			lines = append(lines, hud.TextTruncate(l, canvasCols))
			continue
		}
		if mark, rest, ok := strings.Cut(l, " "); ok && statusMarks[mark] != nil { // its text wrapped beside its mark
			for i, t := range hud.TextWrap(rest, max(1, canvasCols-2)) {
				if i == 0 {
					lines = append(lines, mark+" "+t)
				} else {
					lines = append(lines, "  "+t)
				}
			}
			continue
		}
		wrapped := hud.TextWrap(l, canvasCols)
		if len(wrapped) == 0 {
			wrapped = []string{""}
		}
		lines = append(lines, wrapped...)
	}

	// A copyable status has its button a line below it: [ Copy ] in the
	// terminal, bracketed in the window, as wide for Copied as for Copy.
	label := statusCopyButton(msg)
	buttonLine, buttonCols := -1, 0
	if label != "" {
		inner := max(hud.TextWidth(lang.T(lang.Copy)), hud.TextWidth(lang.T(lang.Copied)))
		pad := (inner - hud.TextWidth(label)) / 2
		label = strings.Repeat(" ", pad) + label + strings.Repeat(" ", inner-hud.TextWidth(label)-pad)
		if framed() {
			label = "  " + label + "  "
		} else {
			label = "[ " + label + " ]"
		}
		buttonCols = hud.TextWidth(label)
		lines = append(lines, "", label)
		buttonLine = len(lines) - 1
	}
	// Its items under a line, as a menu's last ones (ring.go): x cancels a
	// call being dialled, ✓ and x answer or decline one ringing.
	acts, chosenAct := statusActions()
	cancelLine := -1 // the first of them
	if len(acts) > 0 {
		if !pixelMode {
			lines = append(lines, "") // the line's own row
		}
		cancelLine = len(lines)
		for _, a := range acts {
			lines = append(lines, a.label())
		}
	}

	// The lines go one under another from the same column, the block of
	// them centred.
	blockCols := 0
	for _, l := range lines {
		blockCols = max(blockCols, min(hud.TextWidth(l), canvasCols))
	}
	blockLeft := termBorder + 1 + max(0, (canvasCols-blockCols)/2)
	if framed() { // centred in the window, as its frame is
		blockLeft = 1 + max(0, (cols-blockCols)/2)
	}

	startRow := termBorder + 1 + max(0, (canvasRows-len(lines))/2)
	if startRow < 1 {
		startRow = 1
	}

	cancelFrom, cancelTo := 0, -1
	cv.clearAll()
	if framed() {
		h := newHUDCanvas()
		if gfxHUD {
			gfxBegin()
			gfxBorder()
		}
		divider := -1
		if cancelLine >= 0 {
			divider = cancelLine
		}
		in := writePixelStatusFrame(cv, h, blockCols, len(lines), startRow, cols, rows, divider)
		cancelFrom, cancelTo = in.Col, in.Col+in.Cols-1
		if cancelLine >= 0 && in.Cols > 0 && termHUD && !gfxHUD { // an image has it (writeChatFrame)
			row := startRow + cancelLine - 1 // the line's own row, joined to the sides
			for c := cancelFrom; c <= cancelTo; c++ {
				h.set(row, c, '─', look.Chat())
			}
			h.tee(row, cancelFrom-1, true, look.Chat())
			h.tee(row, cancelTo+1, false, look.Chat())
		}
		if termHUD {
			hudWindowBorder(h, cols, rows)
			if gfxHUD {
				h.blank()
			}
			h.draw(cv)
		}
	}

	var clickRects []statusClickRect
	var items []statusItemAt
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if k := i - cancelLine; cancelLine >= 0 && k >= 0 && k < len(acts) {
			row := startRow + i
			from, to := cancelFrom, cancelTo
			if to < from { // no frame: the mark alone, centred
				from, to = 1+(cols-1)/2, 1+(cols-1)/2
			}
			mid := from + (to-from)/2
			at := mid - hud.TextWidth(acts[k].label())/2 // centred, its text after the mark
			if k == chosenAct {                          // chosen: on a block of its mark's colour, the mark and text the block's text's
				homePut(cv, row, from, cols, strings.Repeat(" ", to-from+1), homeChosen(acts[k].colour)) // its mark's colour
				homePut(cv, row, at, cols, acts[k].label(), homeChosen(acts[k].colour))
			} else { // the active menu's: the mark its own colour, the text the frame's inverted (Интерфейс 7, 8)
				homePut(cv, row, at, cols, acts[k].mark, homeNormal().then(homeFg(acts[k].colour)))
				if acts[k].text != "" {
					homePut(cv, row, at+hud.TextWidth(acts[k].mark)+1, cols, acts[k].text, homeNormal().then(homeFg(look.Brick(look.Chat()))))
				}
			}
			items = append(items, statusItemAt{row, from, to})
			continue
		}
		row := startRow + i
		if row > rows-termBorder {
			break
		}
		if hud.TextWidth(line) > canvasCols {
			line = hud.TextTruncate(line, canvasCols)
		}
		cv.at(row, blockLeft)
		if framed() {
			cv.ink(fgInk(look.Brick(look.Chat()))) // its bricks' colour
		}
		cv.text(line)
		if mark, _, ok := strings.Cut(line, " "); ok && framed() && statusMarks[mark] != nil {
			cv.at(row, blockLeft).ink(fgInk(*statusMarks[mark])).text(mark)
		}
		if i == buttonLine {
			if framed() {
				writePixelBracket(cv, row, blockLeft, buttonCols, [2]int{2, buttonCols - 2})
			}
			clickRects = append(clickRects, statusClickRect{
				row:      row,
				startCol: blockLeft,
				endCol:   blockLeft + buttonCols - 1,
			})
		}
	}
	cv.ink(resetInk)
	setStatusItems(items)

	if len(clickRects) > 0 {
		statusClickUpdateAreas(clickRects)
	} else {
		statusClickClearAreas()
	}
}

// writeTextFrameRegion draws the visCols×visRows sub-rectangle of frame that
// starts at (offCol, offRow) with its top-left corner at (startRow, startCol).
func writeTextFrameRegion(cv *canvas, frame *codec.TextFrame, startRow, startCol, offCol, offRow, visCols, visRows int) {
	if frame == nil {
		return
	}
	cols := frame.Cols
	rows := frame.Rows
	total := cols * rows
	if cols <= 0 || rows <= 0 {
		return
	}
	if len(frame.Glyphs) < total || len(frame.FgYCbCr) < total*3 || len(frame.BgYCbCr) < total*3 {
		return
	}
	if offCol < 0 || offRow < 0 || visCols <= 0 || visRows <= 0 {
		return
	}
	visCols = min(visCols, cols-offCol)
	visRows = min(visRows, rows-offRow)
	ansi := ansiColors()
	for vr := 0; vr < visRows; vr++ {
		r := offRow + vr
		row := startRow + vr
		for c := offCol; c < offCol+visCols; c++ {
			idx := r*cols + c
			col := startCol + c - offCol
			if hudVideoMask.has(row, col) {
				continue // a frame's cut corner
			}
			fg := frame.FgYCbCr[idx*3 : idx*3+3]
			bg := frame.BgYCbCr[idx*3 : idx*3+3]
			br, bgCol, bb := videoDisplayRGB(bg[0], bg[1], bg[2])
			cell := screenCell{bg: [3]int{br, bgCol, bb}, set: true}

			glyphIndex := int(frame.Glyphs[idx])
			cell.r = ' '
			text := ""
			if glyphIndex >= 0 && glyphIndex < len(glyphCodepoints) {
				cell.r = rune(glyphCodepoints[glyphIndex])
				text = glyphTexts[glyphIndex]
			}
			blank := isBlankGlyph(cell.r)
			if blank {
				cell.fg = cell.bg // the foreground of an empty glyph is invisible
			} else {
				fr, fgCol, fb := videoDisplayRGB(fg[0], fg[1], fg[2])
				cell.fg = [3]int{fr, fgCol, fb}
			}
			pen := cells.Cell{Text: text, Fg: rgb(cell.fg), Bg: rgb(cell.bg)}
			if ansi {
				quantizeCell(&cell, blank, r, c)
				cv.g.Put(row-1, col-1, cell.r, cells.Cell{Fg: rgb(cell.fg), Bg: rgb(cell.bg), Bold: ansiIndex(cell.fg) >= 8})
				continue
			}
			cv.g.Set(row-1, col-1, pen)
		}
	}
}

// isBlankGlyph reports whether a glyph shows only its background.
func isBlankGlyph(r rune) bool {
	return r == ' ' || r == '\u00a0'
}

func ycbcrToRGB(y, cb, cr byte) (int, int, int) {
	Y := float64(y)
	Cb := float64(cb) - 128.0
	Cr := float64(cr) - 128.0
	r := clampColor(Y + 1.402*Cr)
	g := clampColor(Y - 0.344136*Cb - 0.714136*Cr)
	b := clampColor(Y + 1.772*Cb)
	return r, g, b
}

// A small display-only gamma lift reveals detail in dark video cells. The
// lookup keeps it cheap when the renderer converts both colours of each glyph.
const videoDisplayGamma = 0.9

var videoGammaY = func() [256]byte {
	var table [256]byte
	for y := range table {
		table[y] = byte(clampColor(255 * math.Pow(float64(y)/255, videoDisplayGamma)))
	}
	return table
}()

// The chroma's terms of ycbcrToRGB by value (the same products: the same
// colours), for FrameRGBRow.
var crR, cbG, crG, cbB = func() (r, g1, g2, b [256]float64) {
	for v := range 256 {
		c := float64(v) - 128.0
		r[v], g1[v], g2[v], b[v] = 1.402*c, 0.344136*c, 0.714136*c, 1.772*c
	}
	return
}()

// FrameRGBRow is FrameRGB over a row: y, cb, cr into dst's RGBA (alpha
// 255), the colour filter read once.
func FrameRGBRow(dst, y, cb, cr []byte) {
	cf := activeColorFilter.Load()
	cb, cr = cb[:len(y)], cr[:len(y)]
	dst = dst[:4*len(y)]
	for i, v := range y {
		Y := float64(videoGammaY[v])
		r, g, b := clampColor(Y+crR[cr[i]]), clampColor(Y-cbG[cb[i]]-crG[cr[i]]), clampColor(Y+cbB[cb[i]])
		if cf != nil {
			r, g, b = cf.apply(r, g, b)
		}
		o := dst[4*i : 4*i+4 : 4*i+4]
		o[0], o[1], o[2], o[3] = byte(r), byte(g), byte(b), 255
	}
}

func videoDisplayRGB(y, cb, cr byte) (int, int, int) {
	r, g, b := ycbcrToRGB(videoGammaY[y], cb, cr)
	return applyColorFilter(r, g, b)
}

// DisplayColorFilter is the colour filter FrameRGB applies (on: one is
// set), for a renderer that does FrameRGB's work itself (the window's GPU
// path): its contrast, strength and tint as colorFilterSpec.apply takes them.
func DisplayColorFilter() (on bool, contrast, strength float64, tint [3]int) {
	cf := activeColorFilter.Load()
	if cf == nil {
		return false, 1, 0.5, [3]int{}
	}
	contrast, strength = cf.contrast, cf.strength
	if contrast <= 0 {
		contrast = 1
	}
	if strength <= 0 {
		strength = 0.5
	}
	return true, contrast, min(1, strength), cf.tint
}

// DisplayGamma is the display gamma FrameRGB and FrameY lift the luma by.
const DisplayGamma = videoDisplayGamma

func applyColorFilter(r, g, b int) (int, int, int) {
	spec := activeColorFilter.Load()
	if spec == nil {
		return r, g, b
	}
	return spec.apply(r, g, b)
}

func (cf *colorFilterSpec) apply(r, g, b int) (int, int, int) {
	if cf == nil {
		return r, g, b
	}
	luminance := 0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)
	contrast := cf.contrast
	if contrast <= 0 {
		contrast = 1
	}
	adj := clampColor((luminance-128)*contrast + 128)
	mono := float64(adj)
	strength := cf.strength
	if strength <= 0 {
		strength = 0.5
	}
	if strength > 1 {
		strength = 1
	}
	intensity := mono / 255.0
	colorMix := func(target int) int {
		colorComponent := float64(target) * intensity
		baseComponent := mono * (1 - strength)
		return clampColor(baseComponent + colorComponent*strength)
	}
	return colorMix(cf.tint[0]), colorMix(cf.tint[1]), colorMix(cf.tint[2])
}

func clampColor(v float64) int {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return int(v + 0.5)
}

// writeLabelAt writes label across row at (from the frame's top), in the
// middle of the frame's width.
func writeLabelAt(cv *canvas, label string, startRow, startCol, frameCols, frameRows, at int) {
	label = strings.TrimSpace(label)
	if label == "" || frameCols <= 0 || frameRows <= 0 {
		return
	}
	label = " " + label + " "
	runes := []rune(label)
	maxWidth := frameCols
	if maxWidth < 1 {
		return
	}
	if len(runes) > maxWidth {
		runes = runes[:maxWidth]
	}
	width := len(runes)
	if width == 0 {
		return
	}
	pad := maxWidth - width
	leftPad := pad / 2
	row := startRow + min(max(at, 0), frameRows-1)
	col := startCol + leftPad
	if col < startCol {
		col = startCol
	}
	cv.at(row, col).ink(panelColors()).text(string(runes)).ink(resetInk)
}

// callPlaces is where the call screen's parts are on a screen of cols x
// rows cells, with the margins as they are now.
func callPlaces(cols, rows int) (hud.CallPlaces, bool) {
	return hud.CallLayout(cols, rows, callMargins())
}

// stackedCall: the call laid out as a phone's (SetStacked); shownRows:
// the screen's rows in view (CallRows), the rest under them scrolled to.
var (
	stackedCall atomic.Bool
	shownRows   atomic.Int32
	coveredRows atomic.Int32 // at the top, the system's (SetCovered)
)

// SetStacked lays the call out as a phone's: the views one under the
// other, the route and the ping between them, the chat under them (under
// the screen, when there is no room for it: scrolled to).
func SetStacked(on bool) {
	stackedCall.Store(on)
	RequestRedraw()
}

// SetCovered: so many rows at the screen's top are covered by the system (a
// phone's clock and camera): a call's views begin under them.
func SetCovered(rows int) {
	if coveredRows.Swap(int32(rows)) != int32(rows) {
		RequestRedraw()
	}
}

// CallRows is how many rows the screen has with shown rows of it in view,
// cols wide (gui.Input.Rows): a phone's call more, its chat under the
// views, the window's margin under it.
func CallRows(cols, shown int) int {
	shownRows.Store(int32(shown))
	if !stackedCall.Load() || !api.ChatConnected() {
		return shown
	}
	p, ok := callPlaces(cols, shown)
	if !ok {
		return shown
	}
	return max(shown, p.Chat.Row+p.Chat.Rows+hud.WindowCall.Border) // its last row and its frame, the margin
}

// callMargins are the call screen's margins as they are now (the window's,
// a terminal's with frames or without), for hud.CallLayout.
func callMargins() hud.CallMargins {
	ratio, _ := look.FaceShape(1, 0)
	peer, _ := faceAt(true).Shape(1, 0)
	if stackedCall.Load() {
		m := hud.WindowCall // the window's, whatever its shape
		m.Stacked, m.Shown, m.Ratio, m.PeerRatio, m.Top = true, int(shownRows.Load()), ratio, peer, int(coveredRows.Load())
		return m
	}
	return hud.CallMargins{Border: termBorder, Side: termSide, Gap: termGap, Separator: termSeparator, Framed: framed(), Ratio: ratio, PeerRatio: peer,
		MaxCols: codec.MaxFrameCols, MaxRows: codec.MaxFrameRows}
}
