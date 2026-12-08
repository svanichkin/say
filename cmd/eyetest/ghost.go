package main

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"github.com/svanichkin/saycore/look"
	"io"
	"log"
	"os"
	"time"

	"github.com/svanichkin/saycore/ghost"
)

// ghostRun gives a recording's frames (recordframes' format, 28.3 a second)
// to ghost mode's cover: a line "frame,shown,x0,y0,x1,y1,angle" per rectangle (one
// of zeros when there is none) to csv; the frames given on to out.
func ghostRun(in, csv, out string) error {
	f, err := os.Open(in)
	if err != nil {
		return err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	c, err := os.Create(csv)
	if err != nil {
		return err
	}
	defer c.Close()
	lines := bufio.NewWriter(c)
	frames := bufio.NewWriter(io.Discard)
	if out != "" {
		o, err := os.Create(out)
		if err != nil {
			return err
		}
		defer o.Close()
		frames = bufio.NewWriterSize(o, 1<<20)
	}
	e := ghost.NewEyes()
	e.Accent = [3]int{0, 200, 120}
	e.Noise = func(w, h int) []byte { return look.StaticPixels(w, h, time.Now()).Y }
	ghost.SetCover(os.Getenv("GHOST_COVER")) // eyes, face
	ghost.SetTilt(os.Getenv("GHOST_TILT") != "")
	ghost.SetFill(os.Getenv("GHOST_FILL")) // black, accent, noise, mosaic
	for n := 0; ; n++ {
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
		p, shown := e.Frame(b, W, H, time.Duration(float64(n)/28.3*1e9))
		on, rects := 0, []ghost.Box{{}}
		if shown {
			on, rects = 1, e.Rects()
		}
		for _, q := range rects {
			fmt.Fprintf(lines, "%d,%d,%.1f,%.1f,%.1f,%.1f,%.4f\n", n, on, q.X0, q.Y0, q.X1, q.Y1, q.A)
		}
		if _, err := frames.Write(append(h[:], p...)); err != nil {
			return err
		}
	}
	log.Printf("frames looked through: %d", e.Searches)
	if err := frames.Flush(); err != nil {
		return err
	}
	return lines.Flush()
}
