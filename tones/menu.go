package tones

import "math"

// The menus' sounds: short and quiet, in the ring's key (E minor) and its
// voices (a pulse lead, a triangle), one family. Each is mono at Rate,
// played once.
//
//	MenuMove    the cursor onto another item: a tick
//	MenuOpen    a column opened: two notes up
//	MenuBack    back a column: the same two down
//	MenuClose   x, back to the first column: a falling sweep
//	MenuTick    a new tick (a voice, a sample, a value chosen): a fifth
//	MenuOn      a switch turned on: two notes up, brighter
//	MenuOff     a switch turned off: two notes down, duller
//	MenuCopied  copied: a soft double tick
//	MenuNo      not now, not valid, to fill first: a short low buzz
//	MenuAdd     +: up with a click
//	MenuArm     − pressed once ("Delete forever"): two low notes, a warning
//	MenuDelete  − pressed again, deleted: a drop
//	MenuSet     a field set (Enter): a soft chime
//	MenuType    a letter typed in a field, or rubbed out: a key's click

// menuLevel scales them all: 30% of how loud they were first made.
const menuLevel = 0.3

// MenuMove is the cursor's tick: a 15 ms blip, high, very quiet.
func MenuMove() []int16 {
	buf := make([]float64, int(0.03*Rate))
	blip(buf, 0, 0.015, 91, 0.25, 0.6) // G6
	return pcm(buf, menuLevel*0.12)
}

// MenuOpen is two notes up, a fourth: B5 then E6.
func MenuOpen() []int16 {
	buf := make([]float64, int(0.11*Rate))
	blip(buf, 0, 0.045, 83, 0.5, 1)
	blip(buf, 0.045, 0.06, 88, 0.5, 1)
	return pcm(buf, menuLevel*0.22)
}

// MenuBack is MenuOpen turned round: E6 then B5.
func MenuBack() []int16 {
	buf := make([]float64, int(0.11*Rate))
	blip(buf, 0, 0.045, 88, 0.5, 1)
	blip(buf, 0.045, 0.06, 83, 0.5, 1)
	return pcm(buf, menuLevel*0.2)
}

// MenuClose is a falling sweep on a triangle, an octave in 120 ms.
func MenuClose() []int16 {
	buf := make([]float64, int(0.14*Rate))
	phase := 0.0
	for i := 0; i < int(0.12*Rate); i++ {
		t := float64(i) / Rate
		phase += hz(84-12*t/0.12) / Rate
		add(buf, 0, i, env(t, 0.12)*triangle(phase, t))
	}
	return pcm(buf, menuLevel*0.22)
}

// MenuTick is a fifth struck together, E6 and B6, the chosen.
func MenuTick() []int16 {
	buf := make([]float64, int(0.16*Rate))
	blip(buf, 0, 0.15, 88, 0.5, 0.6)
	blip(buf, 0, 0.15, 95, 0.25, 0.4)
	triNote(buf, 0, 0.15, 76, 0.4)
	return pcm(buf, menuLevel*0.25)
}

// MenuOn is two notes up, a major third then on to the fifth: bright.
func MenuOn() []int16 {
	buf := make([]float64, int(0.13*Rate))
	blip(buf, 0, 0.05, 83, 0.25, 1)    // B5
	blip(buf, 0.05, 0.07, 90, 0.25, 1) // F#6
	return pcm(buf, menuLevel*0.22)
}

// MenuOff is two notes down, on a wider pulse: duller.
func MenuOff() []int16 {
	buf := make([]float64, int(0.13*Rate))
	blip(buf, 0, 0.05, 83, 0.5, 1)    // B5
	blip(buf, 0.05, 0.07, 76, 0.5, 1) // E5
	return pcm(buf, menuLevel*0.2)
}

// MenuCopied is two soft ticks, 50 ms apart.
func MenuCopied() []int16 {
	buf := make([]float64, int(0.09*Rate))
	triNote(buf, 0, 0.03, 95, 1)
	triNote(buf, 0.05, 0.03, 95, 1)
	return pcm(buf, menuLevel*0.16)
}

// MenuNo is a short low buzz, rattling as the fail sound does, a fifth of
// its length.
func MenuNo() []int16 {
	buf := make([]float64, int(0.13*Rate))
	rattle := func(t float64) float64 { return 52 + float64(int(t*50)%2) }
	voice(buf, 0.12, 0.6, func(p, _ float64) float64 { return pulse(p, 0.5) }, rattle)
	return pcm(buf, menuLevel*0.18)
}

// MenuAdd is a click, then a rise from E5 to E6.
func MenuAdd() []int16 {
	buf := make([]float64, int(0.13*Rate))
	blip(buf, 0, 0.006, 100, 0.5, 0.6)
	phase := 0.0
	for i := 0; i < int(0.1*Rate); i++ {
		t := float64(i) / Rate
		phase += hz(76+12*t/0.1) / Rate
		add(buf, 0.01, i, 0.7*env(t, 0.1)*pulse(phase, 0.25))
	}
	return pcm(buf, menuLevel*0.2)
}

// MenuArm is two low notes, a minor second apart: a warning.
func MenuArm() []int16 {
	buf := make([]float64, int(0.22*Rate))
	blip(buf, 0, 0.09, 64, 0.5, 1)  // E4
	blip(buf, 0.1, 0.1, 65, 0.5, 1) // F4
	return pcm(buf, menuLevel*0.22)
}

// MenuDelete is a drop: a pulse falling two octaves, fast, to nothing.
func MenuDelete() []int16 {
	buf := make([]float64, int(0.2*Rate))
	phase := 0.0
	for i := 0; i < int(0.18*Rate); i++ {
		t := float64(i) / Rate
		phase += hz(76-24*math.Sqrt(t/0.18)) / Rate
		add(buf, 0, i, env(t, 0.18)*pulse(phase, 0.5))
	}
	return pcm(buf, menuLevel*0.22)
}

// MenuSet is a soft chime: E6 on a triangle, the fifth faint over it.
func MenuSet() []int16 {
	buf := make([]float64, int(0.18*Rate))
	triNote(buf, 0, 0.17, 88, 0.8)
	triNote(buf, 0.01, 0.15, 95, 0.3)
	return pcm(buf, menuLevel*0.2)
}

// MenuType is a key's click: 8 ms of a high triangle, the softest of
// them, a little different each time it is made (MenuTypes).
func MenuType() []int16 {
	buf := make([]float64, Rate*12/1000)
	triNote(buf, 0, 0.008, 98, 1)
	return pcm(buf, menuLevel*0.1)
}

// MenuSounds are the menus' sounds by name (to hear them, and the tests).
var MenuSounds = []struct {
	Name string
	Make func() []int16
}{
	{"move", MenuMove}, {"open", MenuOpen}, {"back", MenuBack}, {"close", MenuClose},
	{"tick", MenuTick}, {"on", MenuOn}, {"off", MenuOff}, {"copied", MenuCopied},
	{"no", MenuNo}, {"add", MenuAdd}, {"arm", MenuArm}, {"delete", MenuDelete},
	{"set", MenuSet}, {"type", MenuType},
}

// blip adds a short pulse note (duty d, level a) at s, dur long, no vibrato.
func blip(buf []float64, s, dur, midi, d, a float64) {
	note(buf, s, dur, midi, d, a, 0)
}

// triNote adds a triangle note (as tri, which is the bass's).
func triNote(buf []float64, s, dur, midi, a float64) {
	tri(buf, s, dur, midi, a)
}
