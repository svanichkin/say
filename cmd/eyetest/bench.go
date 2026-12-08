package main

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/svanichkin/saycore/face"
)

// bench runs the eye finders on a recording (recordframes' format) and
// writes a line per eye found: net,frame,x,y,width,height,score (pixels of
// the frame, width 0: not told), to a CSV; nets is "name=file.blz" for our
// own nets, "blazeface" and "landmarks" for MediaPipe's.
func bench(in, out string, nets []string, thr float64) error {
	f, err := os.Open(in)
	if err != nil {
		return err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	o, err := os.Create(out)
	if err != nil {
		return err
	}
	defer o.Close()
	w := bufio.NewWriter(o)
	order, runs, err := netRuns(nets, thr)
	if err != nil {
		return err
	}
	n := 0
	for ; ; n++ {
		var h [4]byte
		if _, err := io.ReadFull(r, h[:]); err == io.EOF {
			break
		} else if err != nil {
			return err
		}
		W, H := int(binary.LittleEndian.Uint16(h[:2])), int(binary.LittleEndian.Uint16(h[2:]))
		b := make([]byte, 3*W*H)
		if _, err := io.ReadFull(r, b); err != nil {
			return err
		}
		rgb := toRGB(b)
		for _, name := range order {
			for _, e := range runs[name](rgb, W, H) {
				fmt.Fprintf(w, "%s,%d,%.1f,%.1f,%.1f,%.1f,%.4f\n", name, n, e[0], e[1], e[2], e[3], e[4])
			}
		}
	}
	log.Printf("%d frames", n)
	for _, name := range order {
		if s, ok := looked[name]; ok {
			log.Printf("%s: the eye finder looked at %.1f%% of the pixels", name, 100*float64(s[0])/float64(s[1]))
		}
	}
	return w.Flush()
}

// A run finds the eyes in a frame: x, y, width, height, score each.
type run func(rgb []byte, w, h int) [][5]float64

// looked is each pair's pixels given to the eye finder, and the frames'. The live
// bench runs its nets at once.
var (
	lookedMu sync.Mutex
	looked   = map[string][2]int{}
)

// loadPair makes a pair of its parts: the files, the face's least score, the
// piece's side in the face's sizes.
func loadPair(p []string) (*face.Pair, error) {
	a, err := os.ReadFile(p[0])
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p[1])
	if err != nil {
		return nil, err
	}
	n := &face.Pair{}
	if n.Pupil, err = face.LoadPupil(a); err != nil {
		return nil, err
	}
	if n.Eyes, err = face.LoadEyeNet(b); err != nil {
		return nil, err
	}
	if n.Least, err = strconv.ParseFloat(p[2], 64); err != nil {
		return nil, err
	}
	n.Wide, err = strconv.ParseFloat(p[3], 64)
	return n, err
}

// netRuns makes the runs of the nets named, in order.
func netRuns(nets []string, thr float64) (order []string, runs map[string]run, err error) {
	runs = map[string]run{}
	for _, n := range nets {
		name, path := n, ""
		for i := range n {
			if n[i] == '=' {
				name, path = n[:i], n[i+1:]
				break
			}
		}
		order = append(order, name)
		switch {
		case strings.Contains(path, "+"): // pupil+eye finder+least face score+piece's side
			p := strings.Split(path, "+")
			if len(p) != 4 {
				return nil, nil, fmt.Errorf("pair %s: want pupil+eyes+least+wide", n)
			}
			net, err := loadPair(p)
			if err != nil {
				return nil, nil, err
			}
			runs[name] = func(rgb []byte, w, h int) (v [][5]float64) {
				eyes, size := net.Find(rgb, w, h, thr)
				lookedMu.Lock()
				s := looked[name]
				looked[name] = [2]int{s[0] + size, s[1] + w*h}
				lookedMu.Unlock()
				for _, e := range eyes {
					v = append(v, [5]float64{(e.X0 + e.X1) / 2, (e.Y0 + e.Y1) / 2, e.X1 - e.X0, e.Y1 - e.Y0, e.Score})
				}
				return
			}
		case path != "":
			b, err := os.ReadFile(path)
			if err != nil {
				return nil, nil, err
			}
			if strings.HasSuffix(path, "-face.blz") { // BlazeFace's pupil
				net, err := face.LoadPupil(b)
				if err != nil {
					return nil, nil, err
				}
				runs[name] = func(rgb []byte, w, h int) (v [][5]float64) {
					if f, ok := net.Find(rgb, w, h, thr); ok {
						for _, e := range f.Eyes {
							v = append(v, [5]float64{e[0], e[1], 0, 0, f.Score})
						}
					}
					return
				}
				continue
			}
			net, err := face.LoadEyeNet(b)
			if err != nil {
				return nil, nil, err
			}
			runs[name] = func(rgb []byte, w, h int) (v [][5]float64) {
				for _, e := range net.Find(rgb, w, h, thr) {
					v = append(v, [5]float64{(e.X0 + e.X1) / 2, (e.Y0 + e.Y1) / 2, e.X1 - e.X0, e.Y1 - e.Y0, e.Score})
				}
				return
			}
		case name == "blazeface":
			runs[name] = func(rgb []byte, w, h int) (v [][5]float64) {
				if f, ok := face.Find(rgb, w, h); ok {
					for _, e := range f.Eyes {
						v = append(v, [5]float64{e[0], e[1], 0, 0, f.Score})
					}
				}
				return
			}
		case name == "landmarks":
			var t face.Tracker
			runs[name] = func(rgb []byte, w, h int) (v [][5]float64) {
				_, p, ok := t.Eyes(rgb, w, h)
				if !ok || len(p) < 32 {
					return
				}
				for k := 0; k < 2; k++ { // the contours: 16 points an eye
					x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
					for _, q := range p[16*k : 16*k+16] {
						x0, y0, x1, y1 = math.Min(x0, q[0]), math.Min(y0, q[1]), math.Max(x1, q[0]), math.Max(y1, q[1])
					}
					v = append(v, [5]float64{(x0 + x1) / 2, (y0 + y1) / 2, x1 - x0, y1 - y0, 1})
				}
				return
			}
		default:
			return nil, nil, fmt.Errorf("net %s not known", n)
		}
	}
	return order, runs, nil
}

// benchTime runs each net alone on a stretch of a recording (frames from up
// to to), rounds times in turn, and prints a frame's time: the median, the
// 95th percentile. The frames are decoded to RGB beforehand.
func benchTime(in string, nets []string, thr float64, from, to, rounds int) error {
	f, err := os.Open(in)
	if err != nil {
		return err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	var rgb [][]byte
	W, H := 0, 0
	for n := 0; n < to; n++ {
		var h [4]byte
		if _, err := io.ReadFull(r, h[:]); err != nil {
			return err
		}
		W, H = int(binary.LittleEndian.Uint16(h[:2])), int(binary.LittleEndian.Uint16(h[2:]))
		b := make([]byte, 3*W*H)
		if _, err := io.ReadFull(r, b); err != nil {
			return err
		}
		if n >= from {
			rgb = append(rgb, toRGB(b))
		}
	}
	names, runs, err := netRuns(nets, thr)
	if err != nil {
		return err
	}
	took := map[string][]float64{}
	for round := 0; round <= rounds; round++ { // the first one warms up
		for _, name := range names {
			for _, b := range rgb {
				t := time.Now()
				runs[name](b, W, H)
				if round > 0 {
					took[name] = append(took[name], time.Since(t).Seconds()*1000)
				}
			}
		}
	}
	for _, name := range names {
		v := took[name]
		sort.Float64s(v)
		m := v[len(v)/2]
		fmt.Printf("%-12s median %7.2f ms  95%% %7.2f ms  %6.0f a second\n", name, m, v[len(v)*95/100], 1000/m)
	}
	return nil
}
