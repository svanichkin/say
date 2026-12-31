package model

import (
	"math"
	"strconv"
	"time"

	"github.com/svanichkin/saycore/api"
)

// Caption is what stands under a view in a call, as Say reads its figures
// (api.Figures): Line all of it ("30fps TX↑ A2kBps V12kBps"), A and V its
// sound's and video's parts (their rates, or AMUTE, VMUTE: switched off);
// and the same as figures apart, shown by the view's switches: FPS "30
// fps", Audio and Video "2 kBps" ("": switched off).
type Caption struct {
	Line  string `json:"line"`
	A     string `json:"a"`
	V     string `json:"v"`
	FPS   string `json:"fps"`
	Audio string `json:"audio,omitempty"`
	Video string `json:"video,omitempty"`
	// Off tells that our microphone is off, while we speak all the same (as
	// the system hears it); Line reads it then.
	Off string `json:"off,omitempty"`
}

func captionOf(f api.Figures, peer bool) Caption {
	c := Caption{A: "AMUTE", V: "VMUTE", FPS: strconv.Itoa(f.FPS) + " fps"}
	if f.AudioOn {
		c.A, c.Audio = "A"+rate(f.Audio, ""), rate(f.Audio, " ")
	}
	if f.VideoOn {
		c.V, c.Video = "V"+rate(f.Video, ""), rate(f.Video, " ")
	}
	way := " TX↑ "
	if peer {
		way = " RX↓ "
	}
	c.Line = strconv.Itoa(f.FPS) + "fps" + way + c.A + " " + c.V
	return c
}

// rate is a rate as shown: "12kBps", "300Bps", "0Bps" (gap between the
// figure and its unit).
func rate(kBps float64, gap string) string {
	if kBps <= 0 {
		return "0" + gap + "Bps"
	}
	if k := int(math.Round(kBps)); k > 0 {
		return strconv.Itoa(k) + gap + "kBps"
	}
	return strconv.Itoa(int(math.Round(kBps*1024))) + gap + "Bps"
}

// Ping is the peer's route and the time there and back, between the views
// ("" each when not known): Path "P2P", Latency as a figure apart "42 ms";
// as a caption reads it, Line the route and the time "P2P 42ms", Short the
// time alone "42ms" (where the route does not fit).
type Ping struct {
	Path    string `json:"path,omitempty"`
	Latency string `json:"latency,omitempty"`
	Line    string `json:"line,omitempty"`
	Short   string `json:"short,omitempty"`
}

func pingOf(path string, rtt time.Duration) Ping {
	p := Ping{Path: path}
	if rtt <= 0 {
		return p
	}
	ms := strconv.Itoa(max(1, int(math.Round(float64(rtt)/float64(time.Millisecond)))))
	p.Latency, p.Short, p.Line = ms+" ms", ms+"ms", ms+"ms"
	if path != "" {
		p.Line = path + " " + p.Short
	}
	return p
}
