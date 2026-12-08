package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/svanichkin/saycore/device"
)

// A recording keeps the frames as the camera gave them, byte for byte, and a
// line for each.
func TestRecord(t *testing.T) {
	old := scenes
	defer func() { scenes = old }()
	scenes = scenes[:2]
	for i := range scenes {
		scenes[i].ready, scenes[i].rec_ = 30*time.Millisecond, 60*time.Millisecond
	}
	src := func(ctx context.Context) (<-chan device.CameraFrame, error) {
		c := make(chan device.CameraFrame)
		go func() {
			for i := 0; ; i++ {
				d := bytes.Repeat([]byte{byte(i)}, 3*4*2)
				select {
				case c <- device.CameraFrame{Data: d, Width: 4, Height: 2, CapturedAt: time.Now()}:
				case <-ctx.Done():
					return
				}
				time.Sleep(5 * time.Millisecond)
			}
		}()
		return c, nil
	}
	dir := filepath.Join(t.TempDir(), "r")
	if err := record(dir, src, true); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "scenes.frames"))
	csv, _ := os.ReadFile(filepath.Join(dir, "scenes.csv"))
	lines := strings.Split(strings.TrimSpace(string(csv)), "\n")
	if len(b)%(4+24) != 0 || len(lines)-1 != len(b)/28 {
		t.Fatalf("%d bytes, %d lines", len(b), len(lines))
	}
	for i := 0; i < len(b)/28; i++ {
		f := b[28*i:]
		if f[0] != 4 || f[2] != 2 || f[4] != byte(i) || f[27] != byte(i) {
			t.Fatalf("frame %d: % x", i, f[:28])
		}
	}
	for _, want := range []string{",-,", ",straight,", ",yaw,"} {
		if !strings.Contains(string(csv), want) {
			t.Fatalf("no %s", want)
		}
	}
	if err := record(dir, src, true); err == nil {
		t.Fatal("overwrote a recording")
	}
}
