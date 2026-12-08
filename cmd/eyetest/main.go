// Command eyetest tries the face finder (package face: BlazeFace) on the
// camera, the way ghost mode would cover the eyes: the camera's frames as a
// call takes them (352×288), a face found, its pupils, a black rectangle
// over both eyes, level, growing with them; no face: the frame marked (a
// call would send nothing then, and the peer's pane would show noise). It
// records the result as a video and reports how often a face was found and
// how long it took.
//
//	go run ./cmd/eyetest -out eyes.mp4 -for 15s   # -live: in a window
package main

import (
	"context"
	"flag"
	"fmt"
	"image/color"
	"log"
	"math"
	"os"
	"os/exec"
	"time"

	"github.com/svanichkin/saycore/device"
	"github.com/svanichkin/saycore/face"
)

func main() {
	out := flag.String("out", "eyes.mp4", "the video to write")
	dur := flag.Duration("for", 15*time.Second, "how long to record")
	debug := flag.Bool("debug", true, "draw the face's box and the pupils too")
	live := flag.Bool("live", false, "show it live in a window (ffplay) instead of writing a video")
	netPath := flag.String("net", "", "Say's own eye net (eyes.blz from train.py) in place of MediaPipe's")
	thr := flag.Float64("thr", 0.4, "with -net: the eyes scored at least this")
	bar := flag.Bool("bar", true, "draw the black rectangle (off: only the boxes of what was found)")
	benchIn := flag.String("bench", "", "run the nets named after the flags (blazeface, landmarks, name=file.blz) on this recording, to -out")
	timeIt := flag.String("time", "", "with -bench: time the nets on the frames from,to (as 300,700)")
	recDir := flag.String("rec", "", "record the scenes for measuring to this folder, with spoken prompts")
	ghostIn := flag.String("ghost", "", "ghost mode's cover on this recording: a line per frame and rectangle to -out, and the frames given on to -ghostout")
	ghostOut := flag.String("ghostout", "", "with -ghost: the frames given on (recordframes' format)")
	standList := flag.String("stand", "", "the live bench: a page with the camera and a tick for each net of this list (nets.json)")
	standIn := flag.String("in", "", "with -stand: this recording in place of the camera")
	standOpen := flag.Bool("open", true, "with -stand: open the page in the browser")
	flag.Parse()
	if *standList != "" {
		src := device.StartCameraStream
		if *standIn != "" {
			src = recorded(*standIn)
		}
		if err := runStand(*standList, src, *standOpen); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *benchIn != "" && *timeIt != "" {
		var a, b int
		if _, err := fmt.Sscanf(*timeIt, "%d,%d", &a, &b); err != nil {
			log.Fatal(err)
		}
		if err := benchTime(*benchIn, flag.Args(), *thr, a, b, 3); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *ghostIn != "" {
		if err := ghostRun(*ghostIn, *out, *ghostOut); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *benchIn != "" {
		if err := bench(*benchIn, *out, flag.Args(), *thr); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *recDir != "" {
		if err := record(*recDir, device.StartCameraStream, false); err != nil {
			log.Fatal(err)
		}
		return
	}

	if *netPath != "" {
		data, err := os.ReadFile(*netPath)
		if err != nil {
			log.Fatal(err)
		}
		if eyeNet, err = face.LoadEyeNet(data); err != nil {
			log.Fatal(err)
		}
		eyeThr = *thr
	}

	ctx, cancel := context.WithTimeout(context.Background(), *dur+3*time.Second)
	defer cancel()
	frames, err := device.StartCameraStream(ctx)
	if err != nil {
		log.Fatal(err)
	}

	var enc *exec.Cmd
	var pipe interface{ Write([]byte) (int, error) }
	var w, h int
	start := time.Now()
	var n, found, pupils int
	var spent time.Duration
	var sums [3]float64 // the camera's red, green and blue, for its colour cast
	var last rect
	var lastAt time.Time
	for f := range frames {
		if time.Since(start) > *dur {
			break
		}
		if enc == nil {
			w, h = f.Width, f.Height
			enc = exec.Command("ffmpeg", "-loglevel", "error", "-y", "-f", "rawvideo", "-pix_fmt", "rgb24",
				"-s", fmt.Sprintf("%dx%d", w, h), "-r", "15", "-i", "-", "-pix_fmt", "yuv420p", *out)
			if *live { // a window, twice the size, as it comes
				enc = exec.Command("ffplay", "-loglevel", "error", "-window_title", "eyetest", "-x", fmt.Sprint(2*w), "-y", fmt.Sprint(2*h),
					"-fflags", "nobuffer", "-framedrop", "-f", "rawvideo", "-pixel_format", "rgb24",
					"-video_size", fmt.Sprintf("%dx%d", w, h), "-framerate", "30", "-i", "-")
			}
			in, err := enc.StdinPipe()
			if err != nil {
				log.Fatal(err)
			}
			pipe = in
			if err := enc.Start(); err != nil {
				log.Fatal(err)
			}
			defer func() { in.Close(); _ = enc.Wait() }()
		}
		if f.Width != w || f.Height != h {
			continue
		}
		n++
		img := toRGB(f.Data[:3*w*h])
		for i, v := range img {
			sums[i%3] += float64(v)
		}
		t0 := time.Now()
		r, ok, dbg := find(img, w, h)
		gotPupils := ok
		spent += time.Since(t0)
		if ok {
			found++
			if gotPupils {
				pupils++
			}
			if !lastAt.IsZero() && time.Since(lastAt) < time.Second {
				r = last.toward(r, 0.5) // smoothed, so it does not shake
			}
			last, lastAt = r, time.Now()
		}
		switch {
		case !*bar:
		case ok || time.Since(lastAt) < time.Second: // lost for a moment: where it was
			fill(img, w, h, last, [3]byte{0, 0, 0})
		default: // no face: a call sends nothing (the frame here tinted red)
			for i := 0; i < len(img); i += 3 {
				img[i] = byte(min(255, int(img[i])/2+100))
				img[i+1] /= 3
				img[i+2] /= 3
			}
		}
		if *debug {
			for _, b := range dbg.boxes {
				box(img, w, h, b, [3]byte{0, 220, 60})
			}
		}
		if *debug && dbg.face.w > 0 {
			box(img, w, h, dbg.face, [3]byte{0, 220, 60})
			for _, p := range dbg.pupils {
				fill(img, w, h, rect{p[0], p[1], 1, 1}, [3]byte{255, 220, 0})
			}
		}
		if _, err := pipe.Write(img); err != nil {
			break // the window closed: the totals all the same
		}
	}
	if n == 0 {
		log.Fatal("no frames from the camera")
	}
	fmt.Printf("frames %d: a face in %d (%.0f%%), pupils in %d (%.0f%%); %.2f ms a frame\n",
		n, found, 100*float64(found)/float64(n), pupils, 100*float64(pupils)/float64(n),
		float64(spent.Microseconds())/1000/float64(n))
	px := float64(n * w * h)
	fmt.Printf("mean red %.0f green %.0f blue %.0f\n", sums[0]/px, sums[1]/px, sums[2]/px)
	fmt.Println(*out)
}

type rect struct{ x, y, w, h int }

func (a rect) toward(b rect, k float64) rect {
	mix := func(p, q int) int { return int(math.Round(float64(p)*(1-k) + float64(q)*k)) }
	return rect{mix(a.x, b.x), mix(a.y, b.y), mix(a.w, b.w), mix(a.h, b.h)}
}

type debugInfo struct {
	face   rect
	pupils [][2]int
	boxes  []rect // our net's eyes
}

var (
	eyeNet *face.EyeNet
	eyeThr float64
)

// tracker follows the face (package face: BlazeFace, then the landmarks
// model on the face turned level).
var tracker face.Tracker

// find gives the rectangle over the eyes: level, round both eyes' contours
// and irises with a margin, growing as they do.
func find(rgb []byte, w, h int) (rect, bool, debugInfo) {
	var dbg debugInfo
	if eyeNet != nil { // our own net: round every eye it found
		eyes := eyeNet.Find(rgb, w, h, eyeThr)
		if len(eyes) == 0 {
			return rect{}, false, dbg
		}
		x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		for _, e := range eyes {
			x0, y0, x1, y1 = math.Min(x0, e.X0), math.Min(y0, e.Y0), math.Max(x1, e.X1), math.Max(y1, e.Y1)
			dbg.boxes = append(dbg.boxes, rect{int(e.X0), int(e.Y0), int(e.X1 - e.X0), int(e.Y1 - e.Y0)})
		}
		m := math.Max(x1-x0, y1-y0) * 0.2
		return rect{int(x0 - m), int(y0 - m), int(x1 - x0 + 2*m), int(y1 - y0 + 2*m)}, true, dbg
	}
	b, pts, ok := tracker.Eyes(rgb, w, h)
	if !ok {
		return rect{}, false, dbg
	}
	for _, p := range pts {
		dbg.pupils = append(dbg.pupils, [2]int{int(p[0]), int(p[1])})
	}
	bw, bh := b[2]-b[0], b[3]-b[1]
	m := math.Max(bw, bh) * 0.15 // a margin, so lashes and brows at their edge are covered
	x0, y0, x1, y1 := b[0]-m, b[1]-m-0.5*bh, b[2]+m, b[3]+m
	return rect{int(x0), int(y0), int(x1 - x0), int(y1 - y0)}, true, dbg
}

// toRGB: the camera's frames are YCbCr 4:4:4 (full range, BT.601), whatever
// device.CameraFrame says; a window and the nets take RGB.
func toRGB(ycc []byte) []byte {
	out := make([]byte, len(ycc))
	for i := 0; i+2 < len(ycc); i += 3 {
		out[i], out[i+1], out[i+2] = color.YCbCrToRGB(ycc[i], ycc[i+1], ycc[i+2])
	}
	return out
}

func fill(img []byte, w, h int, r rect, c [3]byte) {
	for y := max(0, r.y); y < min(h, r.y+r.h); y++ {
		for x := max(0, r.x); x < min(w, r.x+r.w); x++ {
			i := 3 * (y*w + x)
			img[i], img[i+1], img[i+2] = c[0], c[1], c[2]
		}
	}
}

func box(img []byte, w, h int, r rect, c [3]byte) {
	fill(img, w, h, rect{r.x, r.y, r.w, 1}, c)
	fill(img, w, h, rect{r.x, r.y + r.h - 1, r.w, 1}, c)
	fill(img, w, h, rect{r.x, r.y, 1, r.h}, c)
	fill(img, w, h, rect{r.x + r.w - 1, r.y, 1, r.h}, c)
}
