package ui

import (
	"bufio"
	"strings"
	"testing"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/internal/session"
	"github.com/svanichkin/saycore/api"
)

// Enter through each input path and inspect the application session.
// There is no listener here. Clear the core's early-answer slot after each case.
func TestActionParity(t *testing.T) {
	for _, mode := range []string{"System", "Classic", "ANSI", "Kitty"} {
		for index, label := range []string{"accept", "ghost", "decline"} {
			t.Run(mode+"/"+label, func(t *testing.T) {
				var state session.Calls
				defer session.Bind(&state)()
				defer api.HangUp()
				state.Incoming("Test", "peer")
				yes, ghost := index != 2, index == 1
				if mode == "System" {
					model.Answer(yes, ghost)
					model.Answer(!yes, false)
				} else {
					old := gfxHUD
					setGraphics(mode == "Kitty")
					defer setGraphics(old)
					calls := 0
					answers(t, func(a, g bool) {
						calls++
						if a != yes || g != ghost {
							t.Errorf("answer %t %t", a, g)
						}
						model.Answer(a, g)
					})
					Ringing("Test", "peer", false, false)
					defer RingingOver()
					if mode == "Classic" {
						statusGrid(100, 32, currentStatusMessage())
						items := drawnItems()
						if len(items) != 3 {
							t.Fatalf("items %v", items)
						}
						for range 2 {
							statusClick(items[index].from, items[index].row)
						}
					} else {
						statusANSI(100, 32, currentStatusMessage())
						input := terminalInput{key: chatKey}
						input.read(t.Context(), bufio.NewReader(strings.NewReader(strings.Repeat("\x1b[B", index)+"\r\r")))
					}
					if calls != 1 {
						t.Fatalf("answers %d", calls)
					}
				}
				state.RingingOver()
				want := session.Answering
				if !yes {
					want = session.Rejected
				}
				if got := state.Snapshot(); got.Phase != want || got.Number != 1 || got.Host != "peer" {
					t.Fatalf("session %+v", got)
				}
			})
		}
	}
}
