package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/svanichkin/saycore/device"
)

// The live bench: a page of this computer's own (127.0.0.1, a secret in its
// address) with the camera and a tick for each net, any of them at once, for
// comparing them on the same frames. Each net ticked runs on its own, always
// on the newest frame, so a slow one is seen to lag. The program ends by
// itself when the page is closed.

//go:embed stand.html
var standPage []byte

// A standNet is a net of the list (nets.json). Kind: "own" (Path: the net's
// .blz, or a pair's: pupil+eyes+least+wide), "blazeface", "landmarks", or "child" (Path: a program that answers
// "stream name least"). Points under Min are not sent; Thr is the page's
// threshold at first (0.05 false points a frame on the recording).
type standNet struct {
	Name  string  `json:"name"`
	Title string  `json:"title"`
	Kind  string  `json:"kind"`
	Path  string  `json:"path,omitempty"`
	Thr   float64 `json:"thr"`
	Min   float64 `json:"min"`
	Max   float64 `json:"max"`
}

// start gives the net's run on a frame (RGB, and YCbCr as the camera gave
// it) and what ends it.
func (n standNet) start() (func(rgb, ycc []byte, w, h int) ([][5]float64, error), func(), error) {
	if n.Kind != "child" {
		arg := n.Name
		if n.Kind == "own" {
			arg = n.Name + "=" + n.Path
		}
		_, runs, err := netRuns([]string{arg}, n.Min)
		if err != nil {
			return nil, nil, err
		}
		return func(rgb, _ []byte, w, h int) ([][5]float64, error) { return runs[n.Name](rgb, w, h), nil }, func() {}, nil
	}
	cmd := exec.Command(n.Path, "stream", n.Name, fmt.Sprint(n.Min))
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}
	r := bufio.NewReader(out)
	return func(_, ycc []byte, w, h int) (v [][5]float64, err error) {
			msg := binary.LittleEndian.AppendUint16(nil, uint16(w))
			msg = append(binary.LittleEndian.AppendUint16(msg, uint16(h)), ycc...)
			if _, err := in.Write(msg); err != nil {
				return nil, err
			}
			line, err := r.ReadString('\n')
			if err != nil {
				return nil, err
			}
			for _, p := range strings.Split(strings.TrimSpace(line), ";") {
				var e [5]float64
				if _, err := fmt.Sscan(p, &e[0], &e[1], &e[4]); err == nil {
					v = append(v, e)
				}
			}
			return v, nil
		}, func() {
			in.Close()
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}, nil
}

type standFrame struct {
	id       uint32
	rgb, ycc []byte
	w, h     int
	at       time.Time
}

// A stand is the bench's server.
type stand struct {
	nets []standNet
	key  string

	mu      sync.Mutex
	viewers map[chan []byte]bool
	stops   map[string]context.CancelFunc // the nets that run
	frames  map[string]chan standFrame
	running sync.WaitGroup
	seen    time.Time // when a page was last open
}

func newStand(nets []standNet) *stand {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return &stand{nets: nets, key: hex.EncodeToString(b), viewers: map[chan []byte]bool{},
		stops: map[string]context.CancelFunc{}, frames: map[string]chan standFrame{}, seen: time.Now()}
}

// send gives a message (its kind, its bytes) to the pages; one that does not
// keep up loses it.
func (s *stand) send(kind byte, b []byte) {
	msg := binary.LittleEndian.AppendUint32(nil, uint32(len(b)+1))
	msg = append(append(msg, kind), b...)
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.viewers {
		select {
		case c <- msg:
		default:
		}
	}
}

func (s *stand) sendJSON(v any) {
	b, _ := json.Marshal(v)
	s.send('R', b)
}

// tick turns a net on or off.
func (s *stand) tick(name string, on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	stop := s.stops[name]
	if !on && stop != nil {
		stop()
		delete(s.stops, name)
		delete(s.frames, name)
	}
	if !on || stop != nil {
		return
	}
	for _, n := range s.nets {
		if n.Name != name {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		c := make(chan standFrame, 1)
		s.stops[name], s.frames[name] = cancel, c
		s.running.Add(1)
		go func() {
			defer s.running.Done()
			s.work(ctx, n, c)
		}()
	}
}

func (s *stand) work(ctx context.Context, n standNet, frames <-chan standFrame) {
	type result struct {
		Net    string       `json:"net"`
		ID     uint32       `json:"id"`
		Ms     float64      `json:"ms"`  // the net alone
		Lag    float64      `json:"lag"` // from the camera's taking the frame to the answer
		Points [][5]float64 `json:"points"`
		Err    string       `json:"err,omitempty"`
	}
	run, end, err := n.start()
	if err != nil {
		s.sendJSON(result{Net: n.Name, Err: err.Error()})
		return
	}
	defer end()
	for {
		select {
		case <-ctx.Done():
			return
		case f := <-frames:
			t := time.Now()
			v, err := run(f.rgb, f.ycc, f.w, f.h)
			if err != nil {
				s.sendJSON(result{Net: n.Name, Err: err.Error()})
				return
			}
			if ctx.Err() != nil {
				return
			}
			now := time.Now()
			s.sendJSON(result{Net: n.Name, ID: f.id, Ms: now.Sub(t).Seconds() * 1000, Lag: now.Sub(f.at).Seconds() * 1000, Points: v})
		}
	}
}

// feed gives the camera's frames to the pages and the nets that run.
func (s *stand) feed(src <-chan device.CameraFrame) {
	var id uint32
	for f := range src {
		ycc := append([]byte(nil), f.Data[:3*f.Width*f.Height]...)
		id++
		sf := standFrame{id, toRGB(ycc), ycc, f.Width, f.Height, f.CapturedAt}
		im := image.NewRGBA(image.Rect(0, 0, f.Width, f.Height))
		for i := range f.Width * f.Height {
			copy(im.Pix[4*i:], sf.rgb[3*i:3*i+3])
			im.Pix[4*i+3] = 255
		}
		var b bytes.Buffer
		_ = binary.Write(&b, binary.LittleEndian, id)
		_ = jpeg.Encode(&b, im, &jpeg.Options{Quality: 88})
		s.send('F', b.Bytes()) // before any net's answer for it
		s.mu.Lock()
		for _, c := range s.frames {
			select { // the newest only
			case <-c:
			default:
			}
			c <- sf
		}
		s.mu.Unlock()
	}
}

func (s *stand) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	host, _, _ := net.SplitHostPort(r.Host)
	if host != "127.0.0.1" || r.URL.Query().Get("key") != s.key {
		http.Error(w, "no", http.StatusForbidden)
		return
	}
	switch r.URL.Path {
	case "/":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(standPage)
	case "/nets":
		_ = json.NewEncoder(w).Encode(s.nets)
	case "/tick":
		if r.Method != http.MethodPost {
			http.Error(w, "POST", http.StatusMethodNotAllowed)
			return
		}
		s.tick(r.URL.Query().Get("net"), r.URL.Query().Get("on") == "1")
	case "/stream":
		c := make(chan []byte, 60)
		s.mu.Lock()
		s.viewers[c] = true
		s.mu.Unlock()
		defer func() {
			s.mu.Lock()
			delete(s.viewers, c)
			s.seen = time.Now()
			s.mu.Unlock()
		}()
		w.Header().Set("Content-Type", "application/octet-stream")
		w.(http.Flusher).Flush()
		for {
			select {
			case <-r.Context().Done():
				return
			case m := <-c:
				if _, err := w.Write(m); err != nil {
					return
				}
				w.(http.Flusher).Flush()
			}
		}
	default:
		http.NotFound(w, r)
	}
}

// alone: no page has been open for this long.
func (s *stand) alone() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.viewers) > 0 {
		return 0
	}
	return time.Since(s.seen)
}

// runStand serves the bench until the page is closed or Ctrl+C.
func runStand(list string, src func(context.Context) (<-chan device.CameraFrame, error), open bool) error {
	b, err := os.ReadFile(list)
	if err != nil {
		return err
	}
	var nets []standNet
	if err := json.Unmarshal(b, &nets); err != nil {
		return err
	}
	nets = slices.DeleteFunc(nets, func(n standNet) bool { // not trained yet
		if n.Path == "" {
			return false
		}
		for p := range strings.SplitSeq(n.Path, "+") { // a pair has its two files and two numbers
			if _, err := os.Stat(p); err != nil && (p == n.Path || strings.HasSuffix(p, ".blz")) {
				return true
			}
		}
		return false
	})
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	frames, err := src(ctx)
	if err != nil {
		return err
	}
	s := newStand(nets)
	srv := &http.Server{Handler: s}
	go func() { _ = srv.Serve(l) }()
	fed := make(chan struct{})
	go func() { s.feed(frames); close(fed) }()
	url := fmt.Sprintf("http://%s/?key=%s", l.Addr(), s.key)
	log.Print(url)
	if open {
		_ = exec.Command("open", url).Start()
	}
	opened := false
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case <-fed:
			cancel()
		case <-time.After(500 * time.Millisecond):
		}
		a := s.alone()
		opened = opened || a == 0
		if opened && a > 4*time.Second || a > time.Minute { // a reload fits in
			cancel()
		}
	}
	for _, n := range nets {
		s.tick(n.Name, false)
	}
	s.running.Wait() // the child programs ended
	_ = srv.Close()
	<-fed
	log.Print("the bench is closed")
	return nil
}

// recorded plays a recording (recordframes' format) round and round as a
// camera would, 28 frames a second.
func recorded(path string) func(context.Context) (<-chan device.CameraFrame, error) {
	return func(ctx context.Context) (<-chan device.CameraFrame, error) {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		out := make(chan device.CameraFrame)
		go func() {
			defer close(out)
			defer f.Close()
			t := time.NewTicker(time.Second / 28)
			defer t.Stop()
			for {
				if _, err := f.Seek(0, io.SeekStart); err != nil {
					return
				}
				r, n := bufio.NewReaderSize(f, 1<<20), 0
				for ; ; n++ {
					var h [4]byte
					if _, err := io.ReadFull(r, h[:]); err != nil {
						break
					}
					w, hh := int(binary.LittleEndian.Uint16(h[:2])), int(binary.LittleEndian.Uint16(h[2:]))
					b := make([]byte, 3*w*hh)
					if _, err := io.ReadFull(r, b); err != nil {
						break
					}
					select {
					case <-ctx.Done():
						return
					case <-t.C:
					}
					select {
					case <-ctx.Done():
						return
					case out <- device.CameraFrame{Data: b, Width: w, Height: hh, CapturedAt: time.Now()}:
					}
				}
				if n == 0 {
					return
				}
			}
		}()
		return out, nil
	}
}
