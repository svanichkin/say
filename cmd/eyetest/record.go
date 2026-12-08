package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/svanichkin/saycore/device"
)

// The scenes of a recording every eye finder is then measured on: what the
// voice says, how long to get ready, how long to record.
var scenes = []struct {
	name, say   string
	ready, rec_ time.Duration
}{
	{"straight", "Смотрите прямо в камеру, спокойно", 4 * time.Second, 12 * time.Second},
	{"yaw", "Медленно поворачивайте голову влево и вправо, до конца", 4 * time.Second, 14 * time.Second},
	{"pitch", "Медленно вверх и вниз", 4 * time.Second, 12 * time.Second},
	{"roll", "Наклоняйте голову к плечам, влево и вправо", 4 * time.Second, 12 * time.Second},
	{"fast", "Быстро и резко двигайте головой во все стороны", 4 * time.Second, 12 * time.Second},
	{"talk", "Говорите, улыбайтесь, моргайте, закрывайте глаза", 4 * time.Second, 12 * time.Second},
	{"near", "Подвиньтесь вплотную к камере", 5 * time.Second, 10 * time.Second},
	{"far", "Отойдите на два, три метра", 8 * time.Second, 12 * time.Second},
	{"hand", "Вернитесь. Закрывайте лицо рукой, уходите наполовину за край кадра", 8 * time.Second, 14 * time.Second},
	{"away", "Уйдите из кадра совсем", 5 * time.Second, 8 * time.Second},
	{"back", "Вернитесь в кадр и сядьте прямо", 0, 10 * time.Second},
	{"dark", "Выключите свет. Смотрите прямо и поворачивайте голову", 15 * time.Second, 16 * time.Second},
}

// record writes dir/scenes.frames (the camera's frames as recordframes
// writes them: uint16 LE width and height, then Y, Cb, Cr) and
// dir/scenes.csv (frame, scene, when the camera took it and when it came, ns
// from the start). The getting-ready time of each scene is written too, as
// "-", for the camera to settle in the same recording.
func record(dir string, src func(context.Context) (<-chan device.CameraFrame, error), quiet bool) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	fp := filepath.Join(dir, "scenes.frames")
	if _, err := os.Stat(fp); err == nil {
		return fmt.Errorf("%s is there already", fp)
	}
	out, err := os.Create(fp)
	if err != nil {
		return err
	}
	defer out.Close()
	w := bufio.NewWriterSize(out, 1<<20)
	cf, err := os.Create(filepath.Join(dir, "scenes.csv"))
	if err != nil {
		return err
	}
	defer cf.Close()
	fmt.Fprintln(cf, "frame,scene,captured_ns,came_ns")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	frames, err := src(ctx)
	if err != nil {
		return err
	}
	var view *exec.Cmd
	var vin io.WriteCloser
	defer func() {
		if vin != nil {
			vin.Close()
			_ = view.Wait()
		}
	}()
	start := time.Now()
	n := 0
	for _, sc := range scenes {
		if !quiet {
			log.Printf("%s: %s", sc.name, sc.say)
			_ = exec.Command("/usr/bin/say", "-v", "Milena", sc.say).Start()
		}
		until := time.Now().Add(sc.ready)
		name := "-"
		for phase := 0; phase < 2; phase++ {
			if phase == 1 {
				name, until = sc.name, time.Now().Add(sc.rec_)
				if !quiet {
					_ = exec.Command("/usr/bin/afplay", "/System/Library/Sounds/Tink.aiff").Start()
				}
			}
			for time.Now().Before(until) {
				f, ok := <-frames
				if !ok {
					return fmt.Errorf("the camera stopped")
				}
				came := time.Now()
				var h [4]byte
				binary.LittleEndian.PutUint16(h[:2], uint16(f.Width))
				binary.LittleEndian.PutUint16(h[2:], uint16(f.Height))
				_, _ = w.Write(h[:])
				if _, err := w.Write(f.Data[:3*f.Width*f.Height]); err != nil {
					return err
				}
				fmt.Fprintf(cf, "%d,%s,%d,%d\n", n, name, f.CapturedAt.Sub(start).Nanoseconds(), came.Sub(start).Nanoseconds())
				n++
				if quiet {
					continue
				}
				if view == nil {
					view = exec.Command("ffplay", "-loglevel", "error", "-window_title", "eyetest: recording", "-x", fmt.Sprint(2*f.Width), "-y", fmt.Sprint(2*f.Height),
						"-fflags", "nobuffer", "-framedrop", "-f", "rawvideo", "-pixel_format", "rgb24", "-video_size", fmt.Sprintf("%dx%d", f.Width, f.Height), "-framerate", "30", "-i", "-")
					if vin, err = view.StdinPipe(); err != nil {
						return err
					}
					if err := view.Start(); err != nil {
						return err
					}
				}
				if _, err := vin.Write(toRGB(f.Data[:3*f.Width*f.Height])); err != nil {
					return fmt.Errorf("the window was closed: recording stopped after %d frames", n)
				}
			}
		}
	}
	if err := w.Flush(); err != nil {
		return err
	}
	log.Printf("recorded %d frames (%.1f a second) to %s", n, float64(n)/time.Since(start).Seconds(), dir)
	return nil
}
