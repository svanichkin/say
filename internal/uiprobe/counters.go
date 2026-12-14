// Package uiprobe counts UI work in builds tagged uiprobe. Each process
// samples its own totals. Normal builds inline the increments away.
package uiprobe

import "sync/atomic"

type counter struct{ total atomic.Uint64 }

func (c *counter) Inc() {
	if Enabled {
		c.total.Add(1)
	}
}

var (
	Home, Grid, Draw, Frame, PreviewStart, PreviewStop counter
)

type Counts struct {
	Home, Grid, Draw, Frame, PreviewStart, PreviewStop uint64
}

func Read() Counts {
	return Counts{Home.total.Load(), Grid.total.Load(), Draw.total.Load(), Frame.total.Load(), PreviewStart.total.Load(), PreviewStop.total.Load()}
}
