package actions

import (
	"fmt"

	"github.com/svanichkin/saycore/api"
)

// Media reads the result from the core. For example, the ghost switch
// can remain unchanged when there is no longer a connection.
type Media struct {
	On     func(string) bool
	Toggle func(string) bool
}

func CallMedia() Media { return Media{On: api.CallSwitchOn, Toggle: api.TurnCallSwitch} }

func (m Media) Turn(key string) (bool, error) {
	switch key {
	case api.CallMic, api.CallCamera, api.CallSound, api.CallVideo, api.CallGhost:
	default:
		return false, fmt.Errorf("unknown media switch %q", key)
	}
	before := m.On(key)
	after := m.Toggle(key)
	if after == before {
		return m.On(key), fmt.Errorf("media switch %q unchanged", key)
	}
	return after, nil
}
