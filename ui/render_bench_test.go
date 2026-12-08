package ui

import (
	"math/rand"
	"testing"
	"time"
)

// BenchmarkPaneFullRender draws a full 98x58 pane (a 200x60 terminal).
func BenchmarkPaneFullRender(b *testing.B) {
	frame := randomTextFrame(rand.New(rand.NewSource(1)), 98, 58)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		cv := newCanvas(100, 60)
		writeTextFrameRegion(cv, frame, 2, 2, 0, 0, frame.Cols, frame.Rows)
		var t termOut
		t.frame(cv.g, time.Now())
	}
}
