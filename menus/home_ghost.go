package menus

import (
	"context"
	"log"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/device"
	"github.com/svanichkin/saycore/ghost"
)

// ---- ghost mode («режим призрак») in the settings ----
//
// Settings → Режим призрак → Голос: the voices (Призрак, Робот, the user's
// own, + to add one with random knobs), the one calls use ticked, and
// Образец, what they are heard on. Moving onto a voice plays its name
// through it; entering one makes it the voice and loops the sample through
// it while its knobs are tuned, each value heard as the cursor comes onto
// it, the loop not restarted.

// voiceItem is Settings → Голос: ghost mode's voices (its picture's are in
// Внешность: ghostLookItems).
func (a *homeApp) voiceItem() menu.Item {
	return menu.Item{Key: "voices", Text: lang.T(lang.GhostVoice) + chosenVoice(), Name: lang.T(lang.GhostVoice), Open: a.ghostVoicesMenu, Leave: ghostPreview.stop}
}

// ghostLookItems are the picture's settings (in Внешность): what it hides
// and with what, each as "name value", opening its choices; for the eyes,
// whether their rectangle turns with them (Enter turns it).
func (a *homeApp) ghostLookItems() []menu.Item {
	items := []menu.Item{
		{Key: "cover", Text: lang.T(lang.GhostCover) + " " + lang.T(ghostCoverName[ghost.Cover()]), Name: lang.T(lang.GhostCover), Inline: true, Open: func() []menu.Item {
			return ghostChoiceMenu(ghost.Covers, ghostCoverName, ghost.Cover(), ghost.SetCover, func(v, was string) { ghost.Try(true, v, was) })
		}},
	}
	if ghost.Cover() == ghost.CoverEyes {
		on := ghost.Tilt()
		items = append(items, menu.Item{Key: "tilt", Text: lang.T(lang.GhostTilt), State: menu.SwitchOf(on), Do: func() { ghost.SetTilt(!on) }})
	}
	return append(items,
		menu.Item{Key: "fill", Text: lang.T(lang.GhostFill) + " " + lang.T(ghostFillName[ghost.Fill()]), Name: lang.T(lang.GhostFill), Inline: true, Open: func() []menu.Item {
			return ghostChoiceMenu(ghost.Fills, ghostFillName, ghost.Fill(), ghost.SetFill, func(v, was string) { ghost.Try(false, v, was) })
		}})
}

// What ghost mode's picture hides and with what, by their keys.
var (
	ghostCoverName = map[string]lang.Key{ghost.CoverEyes: lang.GhostCoverEyes, ghost.CoverFace: lang.GhostCoverFace}
	ghostFillName  = map[string]lang.Key{ghost.FillBlack: lang.GhostFillBlack, ghost.FillAccent: lang.GhostFillAccent, ghost.FillNoise: lang.GhostNoise, ghost.FillMosaic: lang.GhostFillMosaic}
)

// ghostChoiceMenu: the choices, the one kept ticked; each tried in the
// camera's picture while the cursor is on it (try(k, ""); leaving it,
// try("", k)).
func ghostChoiceMenu(keys []string, names map[string]lang.Key, at string, set func(string), try func(v, was string)) (items []menu.Item) {
	for _, k := range keys {
		items = append(items, menu.Item{Key: "c:" + k, Text: lang.T(names[k]), Tick: k == at, Start: k == at, Do: func() { set(k) },
			Hover: func() { try(k, "") }, Unhover: func() { try("", k) }})
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

// ghostVoiceName is a voice's name in the list.
func ghostVoiceName(v ghost.Voice) string {
	switch v.ID {
	case "ghost":
		return lang.T(lang.GhostNameGhost)
	case "robot":
		return lang.T(lang.GhostNameRobot)
	}
	if v.Name != "" {
		return v.Name
	}
	return lang.T(lang.GhostVoiceN, v.N)
}

// ghostVoicesMenu: Образец first, then the voices, the chosen one ticked,
// and + to add one.
func (a *homeApp) ghostVoicesMenu() []menu.Item {
	chosen := ghost.Chosen()
	items := []menu.Item{{Key: "sample", Text: lang.T(lang.GhostSample) + " " + lang.T(ghostSampleName[ghost.Sample()]), Name: lang.T(lang.GhostSample), Inline: true, Open: a.ghostSampleMenu, Leave: ghostPreview.stop}}
	for i, v := range ghost.Voices() {
		id := v.ID
		var token atomic.Int64 // Hover and Unhover may run on different goroutines
		items = append(items, menu.Item{
			Key: "v:" + id, Text: ghostVoiceName(v), Tick: id == chosen, Start: id == chosen, Apart: i == 0, // set off from Образец
			Open:    func() []menu.Item { return a.ghostKnobsMenu(id) },
			Do:      func() { ghost.Choose(id) }, // chosen without its knobs (a system look's menu of them)
			Enter:   func() { ghostEnterVoice(id) },
			Leave:   ghostLeaveVoice,
			Hover:   func() { token.Store(ghostPreview.play(ghost.NamePCM(id), ptr(ghostParams(id)), false)) },
			Unhover: func() { ghostPreview.stopIf(token.Load()) },
		})
	}
	items = append(items, menu.Item{Key: "+", Act: menu.ActAdd, Bottom: true, Do: func() {
		id := ghost.Add()
		ghostEnterVoice(id)
		menu.Get().OpenKey("v:" + id)
	}})
	return append(items, menu.BackItem(), menu.CloseItem())
}

func ghostParams(id string) ghost.Params {
	if v, ok := ghost.Get(id); ok {
		return v.Values.Params()
	}
	return ghost.ChosenParams()
}

// ghostEditing is the voice being tuned and its knobs as they were when it
// was entered (Ресет).
var ghostEditing struct {
	sync.Mutex
	id   string
	from ghost.Values
}

// ghostEnterVoice makes id the voice calls use, keeps its knobs for Ресет
// and loops the sample through it.
func ghostEnterVoice(id string) {
	v, ok := ghost.Get(id)
	if !ok {
		return
	}
	ghost.Choose(id)
	ghostEditing.Lock()
	ghostEditing.id, ghostEditing.from = id, v.Values
	ghostEditing.Unlock()
	ghostPreview.play(ghost.SamplePCM(), ptr(v.Values.Params()), true)
}

func ghostLeaveVoice() {
	ghostEditing.Lock()
	ghostEditing.id, ghostEditing.from = "", nil
	ghostEditing.Unlock()
	ghostPreview.stop()
}

// ghostKnobsMenu: a voice of the user's its name first (a field, «Голос N»
// while it has none), then the knobs as "name value", each opening its
// values; Рандом, Ресет, По умолчанию (Призрак's), − (the user's own).
func (a *homeApp) ghostKnobsMenu(id string) []menu.Item {
	v, ok := ghost.Get(id)
	if !ok {
		return []menu.Item{menu.BackItem(), menu.CloseItem()}
	}
	var items []menu.Item
	if !v.Builtin() {
		items = append(items, menu.Item{Key: "name", Field: &menu.Field{
			Value: v.Name, Placeholder: lang.T(lang.GhostVoiceN, v.N),
			Set: func(name string) { ghost.Rename(id, strings.TrimSpace(name)) },
		}})
	}
	for _, k := range ghost.Knobs {
		k := k
		cur := v.Values[k.Key]
		items = append(items, menu.Item{
			Key: "k:" + k.Key, Text: lang.T(ghostKnobName[k.Key]) + " " + ghostFormat(k, cur), Name: lang.T(ghostKnobName[k.Key]), Scale: true,
			Open: func() []menu.Item { return a.ghostValuesMenu(id, k) },
			// the values column closed: what was heard is what is kept
			Leave: func() { ghostPreview.set(ghostParams(id)) },
		})
	}
	set := func(vals ghost.Values) {
		ghost.SetValues(id, vals)
		ghostPreview.set(vals.Params())
	}
	items = append(items,
		menu.Item{Key: "random", Text: lang.T(lang.GhostRandom), Apart: true, Do: func() { set(ghost.Random()) }},
		menu.Item{Key: "reset", Text: lang.T(lang.GhostReset), Do: func() {
			ghostEditing.Lock()
			from := ghostEditing.from
			ghostEditing.Unlock()
			if from != nil {
				set(from)
			}
		}})
	if id == "ghost" {
		items = append(items, menu.Item{Key: "default", Text: lang.T(lang.GhostDefault), Do: func() {
			if f, ok := ghost.Factory(id); ok {
				set(f)
			}
		}})
	}
	if !v.Builtin() {
		items = append(items, menu.Item{Key: "del", Act: menu.ActDelete, Bottom: true, Danger: true, Confirm: lang.T(lang.HomeDeleteForever), Do: func() {
			ghost.Delete(id)
			ghostPreview.stop()
			menu.Get().BackTo("v:" + ghost.Chosen())
		}})
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

// ghostValuesMenu: a knob's values, the voice's ticked; each heard as the
// cursor comes onto it, kept when chosen.
func (a *homeApp) ghostValuesMenu(id string, k ghost.Knob) []menu.Item {
	v, ok := ghost.Get(id)
	if !ok {
		return []menu.Item{menu.BackItem(), menu.CloseItem()}
	}
	at := k.Nearest(v.Values[k.Key])
	var items []menu.Item
	for i, x := range k.Values {
		x := x
		with := func() ghost.Values {
			cur, _ := ghost.Get(id)
			cur.Values[k.Key] = x
			return cur.Values
		}
		items = append(items, menu.Item{
			Key: "val:" + strconv.Itoa(i), Text: ghostFormat(k, x), Tick: i == at, Start: i == at,
			Hover: func() { ghostPreview.set(with().Params()) },
			Do:    func() { ghost.SetValues(id, with()) },
		})
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

var ghostKnobName = map[string]lang.Key{
	"pitch": lang.GhostPitch, "formant": lang.GhostFormant, "vary": lang.GhostVary,
	"depth": lang.GhostDepth, "metal": lang.GhostMetal, "soft": lang.GhostSoft,
	"whisper": lang.GhostWhisper, "glitch": lang.GhostGlitch, "source": lang.GhostSource,
	"steps": lang.GhostSteps, "radio": lang.GhostRadio, "echo": lang.GhostEcho,
	"tremolo": lang.GhostTremolo,
}

// ghostSampleMenu: what the voices are heard on: a generated female or
// male voice, or our own once recorded; Записать records it. Each is heard
// as it is, no voice over it, as the cursor comes onto it.
func (a *homeApp) ghostSampleMenu() []menu.Item {
	cur := ghost.Sample()
	var items []menu.Item
	add := func(key string, name lang.Key) {
		var token atomic.Int64 // Hover and Unhover may run on different goroutines
		items = append(items, menu.Item{
			Key: key, Text: lang.T(name), Tick: key == cur, Start: key == cur,
			Do:      func() { ghost.SetSample(key) },
			Hover:   func() { token.Store(ghostPreview.play(ghost.SampleOf(key), nil, false)) },
			Unhover: func() { ghostPreview.stopIf(token.Load()) },
		})
	}
	add(ghost.SampleFemale, lang.GhostSampleFemale)
	add(ghost.SampleMale, lang.GhostSampleMale)
	add(ghost.SampleOwn, lang.GhostSampleOwn) // none recorded yet: heard as the male one until Записать
	if cur == ghost.SampleOwn {               // our own chosen: it is recorded (again)
		items = append(items, menu.Item{Key: "record", Text: lang.T(lang.GhostRecord), Apart: true, Do: ghostRecord})
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

// ghostRecordFor is how long our own sample is.
const ghostRecordFor = 5 * time.Second

// ghostRecord records our own sample from the microphone (aside: the menu
// goes on, "Говорите…" shown meanwhile), keeps it and makes it the sample.
func ghostRecord() {
	ghostPreview.stop()
	menu.Get().Flash("record", lang.T(lang.GhostSpeak))
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), ghostRecordFor)
		defer cancel()
		frames, err := device.StartMicrophoneStream(ctx, ghost.Rate, 1)
		if err != nil {
			log.Printf("[ghost] recording: %v", err)
			menu.Get().Flash("record", lang.T(lang.GhostNoMic))
			return
		}
		var pcm []int16
		for f := range frames {
			pcm = append(pcm, f.Samples...)
			if len(pcm) >= int(ghostRecordFor.Seconds())*ghost.Rate {
				break
			}
		}
		if len(pcm) == 0 {
			menu.Get().Flash("record", lang.T(lang.GhostNoMic))
			return
		}
		if err := ghost.SaveOwnSample(pcm); err != nil {
			log.Printf("[ghost] the sample not kept: %v", err)
			return
		}
		ghost.SetSample(ghost.SampleOwn)
		menu.Refresh()
		menu.Get().Flash("record", lang.T(lang.GhostRecorded))
		ghostPreview.play(pcm, nil, false)
	}()
}

// GhostPlayStream plays a stream on the tones' device (a test's own: a
// screenshot's, heard nowhere).
var GhostPlayStream = ghostSpeakers()

// ghostSpeakers is where the voices' samples are played: the tones' device;
// in a test (go test), nowhere: a test going through the menus is not heard.
func ghostSpeakers() func(gen func([]int16), rate int) (stop func()) {
	if testing.Testing() {
		return func(func([]int16), int) func() { return func() {} }
	}
	return device.PlayStream
}

// ghostPreview plays a sample through a voice on the tones' device, the
// voice changeable as it plays (set). One at a time: a new one replaces it.
var ghostPreview ghostPlayer

type ghostPlayer struct {
	mu    sync.Mutex
	n     int64 // the playing one's token
	mask  *ghost.Mask
	stopF func()
}

// play starts pcm through p (nil: as it is), round and round when loop,
// and returns its token (stopIf).
func (g *ghostPlayer) play(pcm []int16, p *ghost.Params, loop bool) int64 {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.stopF != nil {
		g.stopF()
	}
	g.n++
	var mask *ghost.Mask
	if p != nil {
		mask = ghost.NewMask(time.Now().UnixNano(), *p)
	}
	g.mask = mask
	if len(pcm) == 0 {
		g.stopF = nil
		return g.n
	}
	// 8 kHz through the mask, 10 ms at a time, up to the tones' rate.
	src := make([]int16, ghost.Rate/100)
	var buf []int16 // masked, not yet played
	pos, done := 0, false
	token, tail := g.n, 0 // after the end: the echo's and the mask's tail, then it stops itself
	step := float64(ghost.Rate) / float64(device.ToneRate)
	var at float64 // the read position in buf, in 8 kHz samples
	gen := func(dst []int16) {
		for i := range dst {
			for int(at)+1 >= len(buf) {
				// drop what is played, mask the next 10 ms
				drop := min(int(at), len(buf))
				buf = append(buf[:0], buf[drop:]...)
				at -= float64(drop)
				for j := range src {
					if pos >= len(pcm) {
						if loop {
							pos = 0
						} else {
							done = true
						}
					}
					if done {
						src[j] = 0
						continue
					}
					src[j] = pcm[pos]
					pos++
				}
				if mask != nil {
					mask.Process(src)
				}
				if done {
					if tail++; tail == 60 { // 0.6 s of tail
						go g.stopIf(token)
					}
				}
				buf = append(buf, src...)
			}
			j := int(at)
			t := at - float64(j)
			dst[i] = int16(float64(buf[j])*(1-t) + float64(buf[j+1])*t)
			at += step
		}
	}
	g.stopF = GhostPlayStream(gen, device.ToneRate)
	return g.n
}

// set changes the voice of what plays.
func (g *ghostPlayer) set(p ghost.Params) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.mask != nil {
		g.mask.SetParams(p)
	}
}

func (g *ghostPlayer) stop() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.stopLocked()
}

// stopIf stops what plays if it is still token's.
func (g *ghostPlayer) stopIf(token int64) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.n == token {
		g.stopLocked()
	}
}

func (g *ghostPlayer) stopLocked() {
	if g.stopF != nil {
		g.stopF()
	}
	g.stopF, g.mask = nil, nil
	g.n++
}

func ptr(p ghost.Params) *ghost.Params { return &p }

// ghostFormat is a knob's value as the menu shows it: the sources named in
// its language, steps of 0 "off".
func ghostFormat(k ghost.Knob, v float64) string {
	switch k.Key {
	case "source":
		return lang.T(map[string]lang.Key{"saw": lang.GhostSaw, "square": lang.GhostSquare,
			"pulse": lang.GhostPulse, "noise": lang.GhostNoise}[k.Format(v)])
	case "steps":
		if v == 0 {
			return lang.T(lang.GhostOff)
		}
	}
	return k.Format(v)
}

// ghostSampleName names the samples (shown after Образец голоса).
var ghostSampleName = map[string]lang.Key{
	ghost.SampleFemale: lang.GhostSampleFemale,
	ghost.SampleMale:   lang.GhostSampleMale,
	ghost.SampleOwn:    lang.GhostSampleOwn,
}

// chosenVoice is the voice chosen, after Голос (" " and its name; "" none).
func chosenVoice() string {
	id := ghost.Chosen()
	for _, v := range ghost.Voices() {
		if v.ID == id {
			return " " + ghostVoiceName(v)
		}
	}
	return ""
}

// DemoGhostSound plays the voices' samples (as the cursor comes onto a
// voice or a value) with play, as for screenshots and tests: heard
// nowhere, or counted; nil: where they are played again (ghostSpeakers).
func DemoGhostSound(play func(gen func([]int16), rate int) (stop func())) {
	if play == nil {
		play = ghostSpeakers()
	}
	GhostPlayStream = play
}
