package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/svanichkin/say/internal/uitest"
	"github.com/svanichkin/say/term"
	"github.com/svanichkin/say/ui"
	"github.com/svanichkin/saycore/api"
	"github.com/svanichkin/saycore/core/screen"
)

// The node is offline. The screen registry, menu subscriptions and session
// control flow are real. The registry is inspected only in these tests.
func offlineSession(t *testing.T, trace func(string), listening func(*Session)) error {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s := &Session{ctx: ctx, cancel: cancel, opts: &AppOptions{ListenPort: 7777}}
	return s.serve(sessionNode{
		start: func() error { trace("start"); return nil },
		stop:  func() { trace("stop") },
		waitOnline: func(_ context.Context, d time.Duration) error {
			if d != 30*time.Second {
				t.Errorf("unexpected timeout %s", d)
			}
			trace("online")
			return nil
		},
		address: func() string { return uitest.Self },
		listenOn: func(e api.Events, port int) error {
			if e == nil || port != 7777 {
				t.Fatal("missing events or wrong port")
			}
			trace("listen")
			listening(s)
			s.Quit()
			return nil
		},
		hangUp: func() { trace("hangup") },
	})
}

func TestSessionOwnership(t *testing.T) {
	if uitest.Isolate(t, "desktop") == "" {
		return
	}
	ui.SetPixelMode()
	UseSystemScreen()
	var events []string
	err := offlineSession(t, func(event string) { events = append(events, event) }, func(s *Session) {
		for range 2 {
			UseGridScreen()
			ui.StartHome(func() {})
			ui.UseHome()
			ui.HomeGo("contacts")
			if !slices.Equal(ui.HomeAt(), []string{"contacts"}) {
				t.Fatal("new view did not open")
			}
			if !errors.Is(s.serve(sessionNode{}), errAlreadyServed) {
				t.Fatal("duplicate Serve allowed")
			}
			UseSystemScreen()
			ui.StopHome()
			if s.ctx.Err() != nil {
				t.Fatal("closing view quit session")
			}
		}
	})
	if err != nil || !slices.Equal(events, []string{"start", "online", "listen", "hangup", "stop"}) {
		t.Fatalf("session: %v, %v", events, err)
	}
}

func TestCoreCallSequence(t *testing.T) {
	mode := uitest.Isolate(t, "desktop", "terminal")
	if mode == "" {
		return
	}
	term.SetWindow(func() (int, int) { return 100, 32 })
	if mode == "desktop" {
		ui.SetPixelMode()
		UseSystemScreen()
	} else {
		ui.SetColorFilter("red")
		UseGridScreen()
	}
	var events []string
	record := func(event string) {
		sc := screen.Get()
		sink := "system"
		if sc == ui.Screen() {
			sink = "grid"
		}
		cols, rows, ok := sc.View()
		if !ok || cols < 1 || rows < 1 {
			t.Fatalf("%s: no viewport", event)
		}
		events = append(events, fmt.Sprintf("%s %s pixels=%t mono=%t %dx%d", event, sink, sc.Pixels(), sc.Mono(), cols, rows))
	}
	err := offlineSession(t, record, func(s *Session) {
		if mode == "desktop" {
			UseGridScreen()
			record("attach")
			UseSystemScreen()
			api.SetViewShape(640, 360)
			record("resize")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Log(events)
	var want []string
	if mode == "desktop" {
		for _, e := range []string{"start", "online", "listen"} {
			want = append(want, e+" system pixels=true mono=false 88x36")
		}
		want = append(want, "attach grid pixels=true mono=false 43x18")
		for _, e := range []string{"resize", "hangup", "stop"} {
			want = append(want, e+" system pixels=true mono=false 88x24")
		}
	} else {
		for _, e := range []string{"start", "online", "listen", "hangup", "stop"} {
			want = append(want, e+" grid pixels=false mono=true 48x23")
		}
	}
	if !slices.Equal(events, want) {
		t.Fatalf("want %v", want)
	}
}

func TestSessionStartupFailure(t *testing.T) {
	for _, step := range []string{"start", "wait", "listen"} {
		t.Run(step, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			s := &Session{ctx: ctx, cancel: cancel, opts: &AppOptions{Mode: ModeClient}}
			failure := errors.New("offline")
			stopped := 0
			err := s.serve(sessionNode{
				start: func() error {
					if step == "start" {
						return failure
					}
					return nil
				},
				stop: func() { stopped++ },
				waitOnline: func(context.Context, time.Duration) error {
					if step == "wait" {
						return failure
					}
					return nil
				},
				address:  func() string { return "" },
				listenOn: func(api.Events, int) error { return failure },
				hangUp:   func() { t.Error("unexpected hangup during startup") },
			})
			want := 1
			if step == "start" {
				want = 0
			}
			if !errors.Is(err, failure) || stopped != want {
				t.Fatalf("error %v, stops %d, want %d", err, stopped, want)
			}
			ui.SetStatusMessage("")
		})
	}
}
