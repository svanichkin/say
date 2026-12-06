package api

import (
	"image/color"
	"sync"

	"github.com/svanichkin/say/codec"
	"github.com/svanichkin/say/network/udp"
)

// Video is where the peer's picture goes (the app's view): each frame as
// width x height RGBA pixels, 4 bytes a pixel, rows top to bottom. The
// slice is the app's to keep.
type Video interface {
	Frame(width, height int, rgba []byte)
}

// The size we ask the peer to send its video at, in Say's cells (a cell is
// some 4x8 pixels of the smooth coder): 480x360 pixels, enough for a phone
// and light on the network.
const (
	videoCols = 120
	videoRows = 45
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

// peerFrame is udp's frame sink: the peer's picture, as RGBA, to the view.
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
// in pixels (the smooth coder), the peer's frames to the app.
func setupMedia() {
	udp.Configure(true, true)
	udp.SetMicrophone(true)
	udp.SetSystemVoice(true)
	_ = udp.SetVideoCodec("smooth", 0, 0)
	udp.SetFrameSink(peerFrame)
}
