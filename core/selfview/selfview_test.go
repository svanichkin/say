package selfview

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/svanichkin/say/codec"
	"github.com/svanichkin/say/device"
)

// Our picture to two watchers from a recording played as the camera (no
// camera here): both get frames; one gone, the other still does; both
// gone, the camera stops.
func TestWatch(t *testing.T) {
	var y4m bytes.Buffer
	w, h := 32, 24
	fmt.Fprintf(&y4m, "YUV4MPEG2 W%d H%d F30:1 C444\n", w, h)
	for range 200 {
		y4m.WriteString("FRAME\n")
		y4m.Write(bytes.Repeat([]byte{120}, 3*w*h))
	}
	path := filepath.Join(t.TempDir(), "cam.y4m")
	os.WriteFile(path, y4m.Bytes(), 0o644)
	device.SetCameraFile(path)
	defer device.SetCameraFile("")

	var a, b atomic.Int32
	stopA := Watch(func(f codec.Frame) {
		if f.Width == w && f.Height == h {
			a.Add(1)
		}
	})
	stopB := Watch(func(codec.Frame) { b.Add(1) })
	wait := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); !ok(); {
			if time.Now().After(end) {
				t.Fatalf("%s: not in 5 s", what)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	wait("frames to both", func() bool { return a.Load() > 2 && b.Load() > 2 })
	stopA()
	was := a.Load()
	nb := b.Load()
	wait("frames to the one left", func() bool { return b.Load() > nb+2 })
	if a.Load() != was {
		t.Fatal("a watcher gone still told")
	}
	stopB()
	wait("the camera stopped", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return !running
	})
}
