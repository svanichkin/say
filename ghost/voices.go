package ghost

import (
	"encoding/json"
	"errors"
	"log"
	"math/rand"
	"os"
	"slices"
	"strconv"
	"sync"
)

// A Knob is one of a voice's settings, as the menu shows it: its values to
// choose from, in order.
type Knob struct {
	Key    string
	Values []float64
	// Format shows a value ("55 Hz").
	Format func(v float64) string
}

func percent(v float64) string { return strconv.Itoa(int(v*100+0.5)) + "%" }

// Knobs are a voice's settings, in the menu's order. Variability and depth
// each move several of the mask's ranges at once (varySteps, depthSteps).
var Knobs = []Knob{
	{"pitch", []float64{35, 45, 55, 65, 80, 100, 120, 150}, func(v float64) string { return strconv.Itoa(int(v)) + " Hz" }},
	{"formant", []float64{0.8, 0.85, 0.9, 0.95, 1, 1.05, 1.1, 1.2}, func(v float64) string { return "×" + strconv.FormatFloat(v, 'f', 2, 64) }},
	{"vary", []float64{0, 0.15, 0.3, 0.5, 0.65, 0.8, 1}, percent},
	{"depth", []float64{0, 0.25, 0.5, 0.75, 1}, percent},
	{"metal", []float64{0, 0.15, 0.25, 0.35, 0.5, 0.7}, percent},
	{"soft", []float64{0, 0.2, 0.4, 0.55, 0.65, 0.75}, percent},
	{"whisper", []float64{0, 0.25, 0.5, 0.75, 1}, percent},
	{"glitch", []float64{0, 0.25, 0.5, 0.75, 1}, percent},
	{"source", []float64{SourceSaw, SourceSquare, SourcePulse, SourceNoise}, func(v float64) string { return SourceNames[int(v)] }},
	{"steps", []float64{0, 1, 2, 5}, func(v float64) string { return strconv.Itoa(int(v)) }},
	{"radio", []float64{0, 0.25, 0.5, 0.75, 1}, percent},
	{"echo", []float64{0, 0.25, 0.5, 0.75}, percent},
	{"tremolo", []float64{0, 0.25, 0.5, 0.75, 1}, percent},
}

// SourceNames are the knob "source"'s values as keys (the menu names them
// in its language).
var SourceNames = []string{"saw", "square", "pulse", "noise"}

// glitchSteps: the chance a 20 ms piece repeats, up to how many times, the
// chance it drops out; by the knob "glitch"'s values.
var glitchSteps = [][3]float64{
	{0, 0, 0},        // none
	{0.008, 1, 0},    // now and then
	{0.02, 2, 0.005}, //
	{0.04, 3, 0.015}, // a bad link
	{0.07, 3, 0.03},  // a broken one
}

// varySteps: how far the pitch wanders (of itself), the seconds between its
// targets, the chance of a jump; by the knob "vary"'s values.
var varySteps = [][3]float64{
	{0, 4, 0},       // steady
	{0.04, 4, 0},    // the robot
	{0.1, 3, 0},     //
	{0.2, 3, 0.01},  //
	{0.35, 3, 0.02}, // the ghost
	{0.5, 2, 0.05},  //
	{0.5, 1, 0.1},   // wild
}

// depthSteps: the chorus of detuned voices and the square an octave below;
// by the knob "depth"'s values.
var depthSteps = [][2]float64{
	{0, 0},      // one voice
	{0.15, 0.3}, //
	{0.3, 0.6},  // the ghost: a bass under it
	{0.6, 0.75}, //
	{1, 0.9},    // bass and a chorus
}

// Values are a voice's knobs, by Knob.Key.
type Values map[string]float64

// The voices that come with Say: "ghost", the low bass robot (the
// default), and "robot", a near-monotone computer.
var builtin = map[string]Values{
	"ghost": {"pitch": 55, "formant": 0.9, "vary": 0.65, "depth": 0.5, "metal": 0.25, "soft": 0.65, "whisper": 0.5, "glitch": 0,
		"source": SourceSaw, "steps": 0, "radio": 0, "echo": 0, "tremolo": 0},
	"robot": {"pitch": 100, "formant": 1.05, "vary": 0.15, "depth": 0, "metal": 0.5, "soft": 0.4, "whisper": 0.5, "glitch": 0,
		"source": SourceSaw, "steps": 0, "radio": 0, "echo": 0, "tremolo": 0},
}

// Params makes the mask's ranges from a voice's knobs.
func (v Values) Params() Params {
	// each one of its knob's values (a file edited by hand cannot make
	// the mask divide by nothing or read outside its window)
	get := func(k string) float64 {
		x, ok := v[k]
		if !ok {
			x = builtin["ghost"][k]
		}
		if kn := knob(k); len(kn.Values) > 0 {
			return kn.Values[kn.Nearest(x)]
		}
		return x
	}
	pitch, formant := get("pitch"), get("formant")
	vary := varySteps[knob("vary").Nearest(get("vary"))]
	depth := depthSteps[knob("depth").Nearest(get("depth"))]
	glitch := glitchSteps[knob("glitch").Nearest(get("glitch"))]
	spread := vary[0]
	return Params{
		PitchLo: pitch * (1 - spread/2), PitchHi: pitch * (1 + spread/2),
		WarpLo: formant - 0.05, WarpHi: formant + 0.05,
		ChordHi: depth[0], Sub: depth[1],
		// the comb sweeps as widely as the pitch wanders: still for a
		// steady voice, moving for a wandering one
		CombLo: 3, CombHi: 3 + 3*min(1, spread/0.35),
		CombFb: get("metal"),
		FricZC: 0.3, FricMix: get("whisper"),
		Smooth: 1 - get("soft"),
		Pace:   vary[1], JumpP: vary[2],
		StutterP: glitch[0], StutterMax: int(glitch[1]), DropP: glitch[2],
		Source: int(get("source")), Steps: get("steps"),
		Radio: get("radio"), Echo: get("echo"), Tremolo: get("tremolo"),
	}
}

func knob(key string) Knob {
	for _, k := range Knobs {
		if k.Key == key {
			return k
		}
	}
	return Knob{}
}

func (v Values) clone() Values {
	c := make(Values, len(v))
	for k, x := range v {
		c[k] = x
	}
	return c
}

// A Voice is one in the settings' list: a built-in one ("ghost", "robot")
// or the user's own ("u2"…, named by N: «Голос 2»).
type Voice struct {
	ID     string `json:"id"`
	N      int    `json:"n,omitempty"`
	Name   string `json:"name,omitempty"` // the user's name for it ("": «Голос N»)
	Values Values `json:"values"`
}

// Builtin reports whether the voice came with Say.
func (v Voice) Builtin() bool { _, ok := builtin[v.ID]; return ok }

// The samples a voice is heard on in the settings.
const (
	SampleFemale = "female"
	SampleMale   = "male"
	SampleOwn    = "own"
)

type settings struct {
	Voice  string  `json:"voice,omitempty"` // the chosen one's ID
	Voices []Voice `json:"voices,omitempty"`
	Sample string  `json:"sample,omitempty"`
	// Cover, Fill and Tilt: what the picture hides, with what, and whether
	// the eyes' rectangle turns with them (eyes.go).
	Cover string `json:"cover,omitempty"`
	Fill  string `json:"fill,omitempty"`
	Tilt  bool   `json:"tilt,omitempty"`
	// For: by address, calls with it in ghost mode (the choice made last,
	// calling or answering).
	For map[string]bool `json:"for,omitempty"`
}

var store struct {
	sync.Mutex
	path string
	s    settings
}

// Load reads the voices' settings from path (none yet: the built-in
// voices, "ghost" chosen).
func Load(path string) error {
	store.Lock()
	defer store.Unlock()
	store.path = path
	store.s = settings{}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		fixLocked()
		return err
	}
	if err != nil { // none yet
		fixLocked()
		return nil
	}
	if err = json.Unmarshal(data, &store.s); err != nil {
		// kept aside, not written over by the next change
		store.s = settings{}
		if rerr := os.Rename(path, path+".bad"); rerr != nil {
			store.path = "" // nothing is written then
		}
	}
	fixLocked()
	return err
}

// fixLocked puts the built-in voices first (their factory values where
// missing) and makes sure one is chosen.
func fixLocked() {
	have := map[string]bool{}
	for _, v := range store.s.Voices {
		have[v.ID] = true
	}
	for _, id := range []string{"robot", "ghost"} {
		if !have[id] {
			store.s.Voices = append([]Voice{{ID: id, Values: builtin[id].clone()}}, store.s.Voices...)
		}
	}
	for i := range store.s.Voices {
		if store.s.Voices[i].Values == nil {
			store.s.Voices[i].Values = Values{}
		}
	}
	slices.SortStableFunc(store.s.Voices, func(a, b Voice) int { return rank(a) - rank(b) })
	if indexLocked(store.s.Voice) < 0 {
		store.s.Voice = "ghost"
	}
	if !slices.Contains(Covers, store.s.Cover) {
		store.s.Cover = CoverEyes
	}
	if !slices.Contains(Fills, store.s.Fill) {
		store.s.Fill = FillBlack
	}
	if store.s.Sample == "" {
		store.s.Sample = SampleMale
	}
}

func rank(v Voice) int {
	switch v.ID {
	case "ghost":
		return 0
	case "robot":
		return 1
	}
	return 2 + v.N
}

func indexLocked(id string) int {
	return slices.IndexFunc(store.s.Voices, func(v Voice) bool { return v.ID == id })
}

func saveLocked() {
	if store.path == "" {
		return
	}
	data, err := json.MarshalIndent(store.s, "", "  ")
	if err == nil {
		tmp := store.path + ".tmp"
		if err = os.WriteFile(tmp, append(data, '\n'), 0o600); err == nil {
			err = os.Rename(tmp, store.path)
		}
	}
	if err != nil {
		log.Printf("[ghost] the voices not kept: %v", err)
	}
}

// Voices are the voices in the list's order (copies).
func Voices() []Voice {
	store.Lock()
	defer store.Unlock()
	out := make([]Voice, len(store.s.Voices))
	for i, v := range store.s.Voices {
		v.Values = v.Values.clone()
		out[i] = v
	}
	return out
}

// Get is the voice id (a copy).
func Get(id string) (Voice, bool) {
	store.Lock()
	defer store.Unlock()
	i := indexLocked(id)
	if i < 0 {
		return Voice{}, false
	}
	v := store.s.Voices[i]
	v.Values = v.Values.clone()
	return v, true
}

// Chosen is the ID of the voice calls are in.
func Chosen() string {
	store.Lock()
	defer store.Unlock()
	return store.s.Voice
}

// Choose makes id the voice calls are in.
func Choose(id string) {
	store.Lock()
	defer store.Unlock()
	if indexLocked(id) >= 0 && store.s.Voice != id {
		store.s.Voice = id
		saveLocked()
	}
}

// ChosenParams are the chosen voice's mask (a call's).
func ChosenParams() Params {
	store.Lock()
	defer store.Unlock()
	if i := indexLocked(store.s.Voice); i >= 0 {
		return store.s.Voices[i].Values.Params()
	}
	return builtin["ghost"].Params()
}

// SetValues gives the voice id these knobs (the menu's change, Random,
// Reset, the factory values).
func SetValues(id string, v Values) {
	store.Lock()
	defer store.Unlock()
	if i := indexLocked(id); i >= 0 {
		store.s.Voices[i].Values = v.clone()
		saveLocked()
	}
}

// Rename gives a voice of the user's a name ("": back to «Голос N»).
func Rename(id, name string) {
	store.Lock()
	defer store.Unlock()
	if i := indexLocked(id); i >= 0 && !store.s.Voices[i].Builtin() && store.s.Voices[i].Name != name {
		store.s.Voices[i].Name = name
		saveLocked()
	}
}

// Factory are a built-in voice's values as Say comes with them.
func Factory(id string) (Values, bool) {
	v, ok := builtin[id]
	if !ok {
		return nil, false
	}
	return v.clone(), true
}

// Random is a voice's knobs at random, each one of its values.
func Random() Values {
	v := Values{}
	for _, k := range Knobs {
		v[k.Key] = k.Values[rand.Intn(len(k.Values))]
	}
	return v
}

// Add makes a voice of the user's with random knobs, numbered after the
// highest (2 for the first), and returns its ID.
func Add() string {
	store.Lock()
	defer store.Unlock()
	n := 1
	for _, v := range store.s.Voices {
		n = max(n, v.N)
	}
	n++
	id := "u" + strconv.Itoa(n)
	store.s.Voices = append(store.s.Voices, Voice{ID: id, N: n, Values: Random()})
	saveLocked()
	return id
}

// Delete removes a voice of the user's (the built-in ones stay); calls
// go back to "ghost" if it was theirs.
func Delete(id string) {
	store.Lock()
	defer store.Unlock()
	i := indexLocked(id)
	if i < 0 || store.s.Voices[i].Builtin() {
		return
	}
	store.s.Voices = slices.Delete(store.s.Voices, i, i+1)
	if store.s.Voice == id {
		store.s.Voice = "ghost"
	}
	saveLocked()
}

// For reports whether calls with host were last in ghost mode.
func For(host string) bool {
	store.Lock()
	defer store.Unlock()
	return store.s.For[host]
}

// SetFor keeps whether the call with host is in ghost mode.
func SetFor(host string, on bool) {
	store.Lock()
	defer store.Unlock()
	if store.s.For[host] == on {
		return
	}
	if on {
		if store.s.For == nil {
			store.s.For = map[string]bool{}
		}
		store.s.For[host] = true
	} else {
		delete(store.s.For, host)
	}
	saveLocked()
}

// Sample is which sample the voices are heard on in the settings.
func Sample() string {
	store.Lock()
	defer store.Unlock()
	return store.s.Sample
}

// SetSample chooses the sample (SampleFemale, SampleMale, SampleOwn).
func SetSample(s string) {
	store.Lock()
	defer store.Unlock()
	if store.s.Sample != s {
		store.s.Sample = s
		saveLocked()
	}
}

// OwnSamplePath is where our own recorded sample is kept (8 kHz mono
// 16-bit), beside the voices' settings.
func OwnSamplePath() string {
	store.Lock()
	defer store.Unlock()
	if store.path == "" {
		return ""
	}
	return store.path + ".sample"
}

// Nearest is the index of the knob's value closest to v.
func (k Knob) Nearest(v float64) int {
	best := 0
	for i, x := range k.Values {
		if abs(x-v) < abs(k.Values[best]-v) {
			best = i
		}
	}
	return best
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
