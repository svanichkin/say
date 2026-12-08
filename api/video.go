package api

import (
	"context"
	"image/color"
	"log"
	"sync"
	"time"

	"github.com/svanichkin/say/codec"
	"github.com/svanichkin/say/core/screen"
	"github.com/svanichkin/say/core/selfview"
	"github.com/svanichkin/say/device"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/mediactrl"
	"github.com/svanichkin/say/network/udp"
)

// Video is where the call's pictures go (the app's view): each frame as
// width x height RGBA pixels, 4 bytes a pixel, rows top to bottom. The
// slice is the app's to keep. Frame: the peer's; Self: our camera's.
type Video interface {
	Frame(width, height int, rgba []byte)
	Self(width, height int, rgba []byte)
	// Gone: no frame of the peer's (peer) or of ours came for
	// screen.FreezeAfter: its picture is gone (the camera off, the video
	// lost or not shown) until frames come again; not the last one frozen.
	Gone(peer bool)
}

// The size we ask the peer's video at, in Say's cells (4x8 pixels each):
// only its shape counts, as the smooth coder sends the middle of the
// camera's picture in that shape at the camera's own size, and gocam takes
// 352x288 (its smallest preset). 88x36 cells is that shape: nothing cut.
const (
	videoCols = 88
	videoRows = 36
)

// VideoWidth and VideoHeight are the peer's video's pixels as the app
// asks for it (videoCols x videoRows cells, 4 x 8 each): its snow's too
// (Noise), as Say's window draws the snow at its picture's pixels.
const (
	VideoWidth  = videoCols * 4
	VideoHeight = videoRows * 8
)

// SetCameraFile makes a video file the camera, in a loop (a .y4m or
// .frames, as say's -camera FILE; "": the camera again): an app's
// screenshots and tests, with no camera to point.
func SetCameraFile(path string) { device.SetCameraFile(path) }

// Picture is where a video's frames go: width x height RGBA pixels, 4
// bytes a pixel, rows top to bottom; the slice is the watcher's to keep.
type Picture func(width, height int, rgba []byte)

var (
	videoMu   sync.Mutex
	videoStop func() // the view SetVideo gave, watching
)

// SetVideo gives the app's view the call's frames (nil: none): the peer's
// (Frame) and ours as sent (Self).
func SetVideo(v Video) {
	videoMu.Lock()
	defer videoMu.Unlock()
	if videoStop != nil {
		videoStop()
		videoStop = nil
	}
	if v != nil {
		var seen [2]freshness // the peer's, ours
		peer := WatchPeer(func(w, h int, rgba []byte) { seen[0].note(); v.Frame(w, h, rgba) })
		self := watchCallSelf(func(w, h int, rgba []byte) { seen[1].note(); v.Self(w, h, rgba) })
		done := make(chan struct{})
		go func() {
			t := time.NewTicker(screen.FreezeAfter / 4)
			defer t.Stop()
			for {
				select {
				case <-done:
					return
				case <-t.C:
					for i := range seen {
						if seen[i].gone() {
							v.Gone(i == 0)
						}
					}
				}
			}
		}()
		videoStop = func() { peer(); self(); close(done) }
	}
}

// freshness is when a view's last frame came: gone once, when no other
// came for screen.FreezeAfter.
type freshness struct {
	mu   sync.Mutex
	last time.Time
	told bool // its going told
}

func (f *freshness) note() {
	f.mu.Lock()
	f.last, f.told = time.Now(), false
	f.mu.Unlock()
}

// gone reports, once, that the frames stopped.
func (f *freshness) gone() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.told || f.last.IsZero() || time.Since(f.last) <= screen.FreezeAfter {
		return false
	}
	f.told = true
	return true
}

// WatchPeer gives f the peer's video in a call until stop; none while it
// is not shown (its menu's Their video off: the frames still come and are
// decoded, shown again at once).
func WatchPeer(f Picture) (stop func()) {
	return screen.WatchRemote(func(tf *codec.TextFrame) {
		if tf == nil || tf.Pixels == nil || !mediactrl.PeerVideoShown() {
			return
		}
		p := tf.Pixels
		if p.W <= 0 || p.H <= 0 || len(p.Y) < p.W*p.H || len(p.Cb) < p.W*p.H || len(p.Cr) < p.W*p.H {
			return
		}
		f(p.W, p.H, rgba(p))
	})
}

// WatchSelf gives f our own video until stop, mirrored left to right (a
// mirror, as one sees oneself; the peer gets it as it is): in a call, what
// is sent; outside, the camera covered as ghost mode covers it (its
// Appearance: the camera on while watched, core/selfview).
func WatchSelf(f Picture) (stop func()) {
	call := watchCallSelf(f)
	look := selfview.Watch(func(fr codec.Frame) { mirrored(fr, f) })
	return func() { call(); look() }
}

// WatchLook gives f our camera as ghost mode's Appearance shows it
// (core/selfview: covered as a call in ghost mode covers it, the choice
// under the cursor tried at once), made for the screen's pane of the size
// slot says (false: not shown now, nothing made), until stop.
func WatchLook(slot func() (cols, rows int, ok bool), f func(*codec.TextFrame)) (stop func()) {
	var mu sync.Mutex
	enc := udp.NewSelfViewEncoder()
	return selfview.Watch(func(fr codec.Frame) {
		cols, rows, ok := slot()
		if !ok {
			return
		}
		mu.Lock()
		tf, err := udp.SelfView(fr, cols, rows, enc)
		mu.Unlock()
		if err != nil {
			log.Printf("[ghost] the settings' picture: %v", err)
			return
		}
		f(tf)
	})
}

// The watchers of our frames in a call (udp's self sink, set while there
// are any).
var (
	selfMu       sync.Mutex
	selfWatchers = map[*Picture]struct{}{}
)

func watchCallSelf(f Picture) (stop func()) {
	p := &f
	selfMu.Lock()
	selfWatchers[p] = struct{}{}
	if len(selfWatchers) == 1 {
		udp.SetSelfSink(callSelf)
	}
	selfMu.Unlock()
	return func() {
		selfMu.Lock()
		delete(selfWatchers, p)
		if len(selfWatchers) == 0 {
			udp.SetSelfSink(nil)
		}
		selfMu.Unlock()
	}
}

// callSelf is udp's self sink: our frame as sent, to each watcher.
func callSelf(fr codec.Frame) {
	selfMu.Lock()
	ws := make([]Picture, 0, len(selfWatchers))
	for p := range selfWatchers {
		ws = append(ws, *p)
	}
	selfMu.Unlock()
	for _, f := range ws {
		mirrored(fr, f)
	}
}

// mirrored gives f the frame (Y Cb Cr packed) as RGBA, mirrored left to
// right, as Say's self view (pixelSelfView).
func mirrored(fr codec.Frame, f Picture) {
	w, h := fr.Width, fr.Height
	n := w * h
	if n <= 0 || len(fr.Data) < 3*n {
		return
	}
	out := make([]byte, 4*n)
	for y := range h {
		for x := range w {
			s, d := 3*(y*w+w-1-x), 4*(y*w+x)
			r, g, b := color.YCbCrToRGB(fr.Data[s], fr.Data[s+1], fr.Data[s+2])
			out[d], out[d+1], out[d+2], out[d+3] = r, g, b, 255
		}
	}
	f(w, h, out)
}

// rgba is p (Y, Cb, Cr, 4:4:4) as RGBA, as Say's window turns it.
func rgba(p *codec.Pixels) []byte {
	n := p.W * p.H
	out := make([]byte, n*4)
	for i := 0; i < n; i++ {
		r, g, b := color.YCbCrToRGB(p.Y[i], p.Cb[i], p.Cr[i])
		out[i*4], out[i*4+1], out[i*4+2], out[i*4+3] = r, g, b, 255
	}
	return out
}

// NoisePixels is a w x h picture of the no-signal snow now, as pixels (a
// screen in Go draws it, its effects tone it).
func NoisePixels(w, h int) *codec.Pixels { return look.StaticPixels(w, h, time.Now()) }

// Noise is a w x h picture of the no-signal snow now (look.StaticPixels:
// the window's own), as RGBA: what a view shows under a person's portrait
// while there is no video (a voice call, a camera off).
func Noise(w, h int) []byte {
	p := look.StaticPixels(w, h, time.Now())
	if p == nil {
		return nil
	}
	return rgba(p)
}

// phone is the phone's app as the core's screen (core/screen): it draws
// pixels, as Say's window does (the peer's video decoded to its pixels,
// never to a terminal's cells); the frames go to its view as watched
// (SetVideo); a call rings through CallKit (Listen's Events), not here.
type phone struct{}

func (phone) Pixels() bool                    { return true }
func (phone) Mono() bool                      { return false }
func (phone) SelfSlot() (int, int, bool)      { return 0, 0, false }
func (phone) View() (int, int, bool)          { return videoCols, videoRows, true }
func (phone) SetLocal(*codec.TextFrame) bool  { return false }
func (phone) SetRemote(*codec.TextFrame) bool { return false }
func (phone) ClearFrames()                    {}
func (phone) ClearLocal()                     {}
func (phone) Redraw()                         {}
func (phone) Start(context.Context)           {}

// SetCamera turns our video on or off in a call (the phone held to the ear:
// off): off, the peer sees our pane lose the signal and hears us still; on,
// the picture comes back from a keyframe.
func SetCamera(on bool) { mediactrl.SetVideoEnabled(on) }

// SetMicrophone turns our microphone on or off in a call (CallKit's mute:
// the same switch as the call menu's Microphone).
func SetMicrophone(on bool) { mediactrl.SetCaptureEnabled(on) }

// Frames is where a watched video's frames go, for an app (WatchOwn,
// WatchOther): width x height RGBA pixels, rows top to bottom, the app's
// to keep.
type Frames interface {
	Frame(width, height int, rgba []byte)
}

// Watching is a video watched by an app: Stop ends it.
type Watching struct {
	mu   sync.Mutex
	stop func()
}

// Stop stops the watching (again: nothing).
func (w *Watching) Stop() {
	if w == nil {
		return
	}
	w.mu.Lock()
	stop := w.stop
	w.stop = nil
	w.mu.Unlock()
	if stop != nil {
		stop()
	}
}

// WatchOwn is WatchSelf for an app (our video: in a call what is sent,
// outside it ghost mode's Appearance, the camera on while watched).
func WatchOwn(f Frames) *Watching {
	if f == nil {
		return &Watching{}
	}
	return &Watching{stop: WatchSelf(f.Frame)}
}

// WatchOther is WatchPeer for an app (the peer's video in a call).
func WatchOther(f Frames) *Watching {
	if f == nil {
		return &Watching{}
	}
	return &Watching{stop: WatchPeer(f.Frame)}
}
