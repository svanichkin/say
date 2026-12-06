package api

import (
	"context"
	"image/color"
	"sync"

	"github.com/svanichkin/say/codec"
	"github.com/svanichkin/say/core/screen"
	"github.com/svanichkin/say/mediactrl"
	"github.com/svanichkin/say/network/udp"
)

// Video is where the call's pictures go (the app's view): each frame as
// width x height RGBA pixels, 4 bytes a pixel, rows top to bottom. The
// slice is the app's to keep. Frame: the peer's; Self: our camera's.
type Video interface {
	Frame(width, height int, rgba []byte)
	Self(width, height int, rgba []byte)
}

// The size we ask the peer's video at, in Say's cells (4x8 pixels each):
// only its shape counts, as the smooth coder sends the middle of the
// camera's picture in that shape at the camera's own size, and gocam takes
// 352x288 (its smallest preset). 88x36 cells is that shape: nothing cut.
const (
	videoCols = 88
	videoRows = 36
)

var (
	videoMu sync.Mutex
	video   Video
)

// SetVideo gives the app's view the peer's frames (nil: none).
func SetVideo(v Video) {
	videoMu.Lock()
	video = v
	videoMu.Unlock()
}

// peerFrame is the phone's screen's SetRemote: the peer's picture, as RGBA, to the view.
func peerFrame(f *codec.TextFrame) {
	videoMu.Lock()
	v := video
	videoMu.Unlock()
	if v == nil || f == nil || f.Pixels == nil {
		return
	}
	p := f.Pixels
	if p.W <= 0 || p.H <= 0 || len(p.Y) < p.W*p.H || len(p.Cb) < p.W*p.H || len(p.Cr) < p.W*p.H {
		return
	}
	v.Frame(p.W, p.H, rgba(p))
}

// selfFrame is udp's self sink: our camera's frame (Y Cb Cr packed) to the
// view, mirrored left to right, as Say's self view (pixelSelfView): a
// mirror, as one sees oneself; the peer gets the frame as it is.
func selfFrame(f codec.Frame) {
	videoMu.Lock()
	v := video
	videoMu.Unlock()
	w, h := f.Width, f.Height
	n := w * h
	if v == nil || n <= 0 || len(f.Data) < 3*n {
		return
	}
	out := make([]byte, 4*n)
	for y := range h {
		for x := range w {
			s, d := 3*(y*w+w-1-x), 4*(y*w+x)
			r, g, b := color.YCbCrToRGB(f.Data[s], f.Data[s+1], f.Data[s+2])
			out[d], out[d+1], out[d+2], out[d+3] = r, g, b, 255
		}
	}
	v.Self(w, h, out)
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

// setupMedia readies the calls' sound and picture for a phone: the
// system's voice processing (its echo cancelling, as FaceTime's), video on,
// in pixels (the smooth coder), the phone's app the screen.
func setupMedia() {
	screen.Set(phone{})
	udp.Configure(true, true)
	udp.SetMicrophone(true)
	udp.SetSystemVoice(true)
	_ = udp.SetVideoCodec("smooth", 0, 0)
	udp.SetSelfSink(selfFrame)
}

// phone is the phone's app as the core's screen (core/screen): it draws
// pixels, as Say's window does (the peer's video decoded to its pixels,
// never to a terminal's cells); the peer's frames go to its view
// (peerFrame), ours come raw (selfFrame); a call rings through CallKit
// (tcp.SetRingHook), not here.
type phone struct{}

func (phone) Pixels() bool                                      { return true }
func (phone) Mono() bool                                        { return false }
func (phone) SelfSlot() (int, int, bool)                        { return 0, 0, false }
func (phone) SetLocal(*codec.TextFrame) bool                    { return false }
func (phone) SetRemote(f *codec.TextFrame) bool                 { peerFrame(f); return false }
func (phone) ClearFrames()                                      {}
func (phone) Redraw()                                           {}
func (phone) Start(context.Context)                             {}
func (phone) Ringing(string, bool, bool, func(yes, ghost bool)) {}
func (phone) RingingOver()                                      {}

// SetCamera turns our video on or off in a call (the phone held to the ear:
// off): off, the peer sees our pane lose the signal and hears us still; on,
// the picture comes back from a keyframe.
func SetCamera(on bool) { mediactrl.SetVideoEnabled(on) }
