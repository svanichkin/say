package tones

import (
	"github.com/svanichkin/say/menus"
	"sync"

	"github.com/svanichkin/saycore/device"
)

// Warm opens the tones' device aside: a ring then starts at once.
func Warm() { device.WarmTones(Rate) }

var menuSounds = sync.OnceValue(func() map[string][]int16 {
	m := map[string][]int16{}
	for _, s := range MenuSounds {
		m[s.Name] = s.Make()
	}
	return m
})

// Menu plays the menu's sound name (MenuSounds) over whatever plays, while
// the menu's sounds are on.
func Menu(name string) {
	if pcm := menuSounds()[name]; pcm != nil && menus.MenuSoundsOn() {
		device.PlayEffect(pcm, Rate)
	}
}

// PlayRing plays the ring, round and round, until stop.
func PlayRing() (stop func()) { return device.PlayTone(Ring(), Rate, true) }

// Caller is what the caller hears in Say (menus.SetSounds): the ring while
// the call is dialled, the fail sound when it is not taken.
type Caller struct {
	mu   sync.Mutex
	stop func()
}

func (c *Caller) RingBack(on bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stop != nil {
		c.stop()
		c.stop = nil
	}
	if on {
		c.stop = PlayRing()
	}
}

func (c *Caller) NotTaken() { device.PlayTone(Fail(), Rate, false) }
