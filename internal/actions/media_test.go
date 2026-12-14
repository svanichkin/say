package actions

import (
	"testing"

	"github.com/svanichkin/saycore/api"
)

func TestMediaCommands(t *testing.T) {
	for _, key := range []string{api.CallMic, api.CallCamera, api.CallGhost, api.CallSound, api.CallVideo} {
		t.Run(key, func(t *testing.T) {
			state := true
			count := 0
			m := Media{On: func(k string) bool {
				if k != key {
					t.Fatal(k)
				}
				return state
			},
				Toggle: func(k string) bool {
					if k != key {
						t.Fatal(k)
					}
					count++
					state = !state
					return state
				}}
			if on, err := m.Turn(key); on || err != nil || count != 1 {
				t.Fatalf("off %t %v count %d", on, err, count)
			}
			if on, err := m.Turn(key); !on || err != nil || count != 2 {
				t.Fatalf("on %t %v count %d", on, err, count)
			}
			m.Toggle = func(string) bool { count++; return state }
			if on, err := m.Turn(key); !on || err == nil || count != 3 {
				t.Fatalf("failed toggle %t %v count %d", on, err, count)
			}
			if _, err := m.Turn(api.CallHangUp); err == nil || count != 3 {
				t.Fatal("unexpected media command")
			}
		})
	}
}
