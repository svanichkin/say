package api

import (
	"errors"
	"time"

	"github.com/svanichkin/say/codec"
	"github.com/svanichkin/say/core/home"
	"github.com/svanichkin/say/device"
	"github.com/svanichkin/say/ghost"
	"github.com/svanichkin/say/network/udp"
)

// Ghost mode's voices (the settings' «Призрак»: the menu changes them) and
// its cover of our camera's picture.

// GhostVoice is a voice of ghost mode: its id, its name ("": «Голос N»)
// and its knobs' values by key.
type GhostVoice struct {
	ID     string             `json:"id"`
	Name   string             `json:"name,omitempty"`
	Values map[string]float64 `json:"values"`
}

// GhostVoiceOf is the voice id (false: none such).
func GhostVoiceOf(id string) (GhostVoice, bool) {
	v, ok := ghost.Get(id)
	if !ok {
		return GhostVoice{}, false
	}
	return GhostVoice{ID: v.ID, Name: v.Name, Values: v.Values}, true
}

// GhostChosen is the id of the voice calls are in.
func GhostChosen() string { return ghost.Chosen() }

// GhostKnobs is how many knobs a voice has (its settings' lines before
// Ресет).
func GhostKnobs() int { return len(ghost.Knobs) }

// DemoGhostSound plays the voices' samples (the menu's, as the cursor
// comes onto a voice or a value) with play, as for screenshots and tests:
// heard nowhere, or counted; nil: on the tones' device again.
func DemoGhostSound(play func(gen func([]int16), rate int) (stop func())) {
	if play == nil {
		play = device.PlayStream
	}
	home.GhostPlayStream = play
}

// GhostStill is a still picture of our camera's (fr) covered as ghost mode
// covers it in a call, made for a pane of cols x rows cells, as for a
// screenshot; an error when no face is found in it.
func GhostStill(fr codec.Frame, cols, rows int) (*codec.TextFrame, error) {
	e := ghost.NewEyes()
	var out []byte
	shown := false
	for i := range 12 { // found, and sure of: a second's frames
		out, shown = e.Frame(fr.Data, fr.Width, fr.Height, time.Duration(i)*time.Second/30)
	}
	if !shown {
		return nil, errors.New("say: no face found in the picture")
	}
	return udp.SelfView(codec.Frame{Data: out, Width: fr.Width, Height: fr.Height}, cols, rows, udp.NewSelfViewEncoder())
}
