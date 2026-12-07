package udp

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/svanichkin/say/device"
	"github.com/svanichkin/say/mediactrl"
)

// The camera runs only while it is on: off as the call begins, no frames;
// turned on, frames; turned off, none again; the channel closes as the
// call ends.
func TestCameraWhileOn(t *testing.T) {
	var y4m bytes.Buffer
	w, h := 32, 24
	fmt.Fprintf(&y4m, "YUV4MPEG2 W%d H%d F30:1 C444\n", w, h)
	for range 300 {
		y4m.WriteString("FRAME\n")
		y4m.Write(bytes.Repeat([]byte{120}, 3*w*h))
	}
	path := filepath.Join(t.TempDir(), "cam.y4m")
	os.WriteFile(path, y4m.Bytes(), 0o644)
	device.SetCameraFile(path)
	defer device.SetCameraFile("")
	defer mediactrl.SetVideoEnabled(true)

	frameWithin := func(d time.Duration, in <-chan device.CameraFrame) bool {
		deadline := time.After(d)
		for {
			select {
			case f, ok := <-in:
				if ok && f.Data != nil {
					return true
				}
				if !ok {
					return false
				}
			case <-deadline:
				return false
			}
		}
	}
	mediactrl.SetVideoEnabled(false)
	ctx, cancel := context.WithCancel(context.Background())
	in := cameraWhileOn(ctx)
	if frameWithin(300*time.Millisecond, in) {
		t.Fatal("a frame with the camera off")
	}
	mediactrl.SetVideoEnabled(true)
	if !frameWithin(2*time.Second, in) {
		t.Fatal("no frame with the camera turned on")
	}
	mediactrl.SetVideoEnabled(false)
	time.Sleep(100 * time.Millisecond)
	for len(in) > 0 { // one on its way as it stopped
		<-in
	}
	if frameWithin(300*time.Millisecond, in) {
		t.Fatal("a frame with the camera turned off")
	}
	cancel()
	select {
	case _, ok := <-in:
		for ok {
			_, ok = <-in
		}
	case <-time.After(2 * time.Second):
		t.Fatal("not closed as the call ended")
	}
}
