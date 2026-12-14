//go:build sayintegration

package app

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/svanichkin/say/internal/actions"
	"github.com/svanichkin/say/internal/session"
	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"
	"github.com/svanichkin/saycore/core/screen"
)

// The API owns a process-global transport. Use two isolated processes and
// exchange only their freshly generated addresses over the test directory.
// This test never dials an address from configuration or the address book.
func TestTwoNodeSession(t *testing.T) { runPair(t, false) }

func runPair(t *testing.T, mobileReceiver bool) {
	t.Helper()
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	for _, name := range []string{"one", "two"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var output bytes.Buffer
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestPairParticipant$", "-test.v", "-test.timeout=80s")
			cmd.Env = append(os.Environ(), "SAY_PAIR_DIR="+dir, "SAY_PAIR_NAME="+name)
			if mobileReceiver && name == "two" {
				cmd.Env = append(cmd.Env, "SAY_PAIR_RECEIVER=mobile")
			} else {
				cmd.Env = append(cmd.Env, "SAY_PAIR_RECEIVER=desktop")
			}
			cmd.Stdout, cmd.Stderr = &output, &output
			if err := cmd.Run(); err != nil {
				cancel()
				t.Errorf("node %s: %v\n%s", name, err, output.String())
				return
			}
			t.Logf("node %s connected and ended", name)
		}()
	}
	wg.Wait()
}

type participant struct {
	*calls
	peer           string
	started, ended chan string
}

func (p *participant) Ringing(who, host string, video, ghost, first bool) {
	if host != p.peer || video {
		go api.Answer(false, false)
		return
	}
	p.calls.Ringing(who, host, video, ghost, first)
	go actions.Current().Answer(true, false)
}
func (p *participant) CallStarted(host string) {
	p.calls.CallStarted(host)
	p.started <- host
}
func (p *participant) CallEnded(host string) {
	p.calls.CallEnded(host)
	p.ended <- host
}

func TestPairParticipant(t *testing.T) {
	root, name := os.Getenv("SAY_PAIR_DIR"), os.Getenv("SAY_PAIR_NAME")
	if root == "" || (name != "one" && name != "two") {
		t.Skip("only run by a two-node test")
	}
	other := "one"
	if name == "one" {
		other = "two"
	}
	dir := t.TempDir()
	const port = 17778
	settings := &api.Settings{AudioCodec: "opus", VideoCodec: "smooth", Microphone: false, NoLAN: true, NoDirect: true,
		Key: filepath.Join(dir, "key.json"), Menu: filepath.Join(dir, "menu.json"), Contacts: dir, ContactsFixed: true, Port: port}
	if err := api.Configure(settings); err != nil {
		t.Fatal(err)
	}
	defer api.Stop()
	api.SetCamera(false)
	api.SetCameraFile(filepath.Join(dir, "unused.y4m"))
	if err := menus.StartMenu(); err != nil {
		t.Fatal(err)
	}
	var state session.Calls
	defer session.Bind(&state)()
	defer installDesktop()()
	if err := api.Start(); err != nil {
		t.Fatal(err)
	}
	if err := api.WaitOnline(t.Context(), 30*time.Second); err != nil {
		t.Fatal(err)
	}
	self := api.Address()
	if net.ParseIP(self) == nil {
		t.Fatal("missing test identity")
	}
	publish := func(stage string) {
		path := filepath.Join(root, name+stage)
		if err := os.WriteFile(path+".tmp", []byte(self), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(path+".tmp", path); err != nil {
			t.Fatal(err)
		}
	}
	await := func(stage string) string {
		for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); {
			data, err := os.ReadFile(filepath.Join(root, other+stage))
			if err == nil && net.ParseIP(string(data)) != nil {
				return string(data)
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("waiting for peer: %s", stage)
		return ""
	}
	publish("address")
	peer := await("address")
	if self == peer {
		t.Fatal("duplicate profile")
	}
	OnRing(new(hiddenRing))
	p := &participant{calls: &calls{state: &state, self: self, play: func() func() { return nil }}, peer: peer, started: make(chan string, 2), ended: make(chan string, 2)}
	var listener api.Events = p
	var mobile mobileEvents
	if os.Getenv("SAY_PAIR_RECEIVER") == "mobile" {
		mobile = make(mobileEvents, 16)
		listener = mobile
	}
	if err := api.ListenOn(listener, port); err != nil {
		t.Fatal(err)
	}
	publish("ready")
	await("ready")
	if mobile != nil {
		mobile.accept(t, peer)
		publish("switched")
		await("switched")
		mobile.expect(t, "CallEnded", peer)
		return
	}
	original := screen.Get()
	if name == "one" {
		if err := actions.Current().DialAddress(fmt.Sprintf("[%s]:%d", peer, port), api.WayVoice, false); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case host := <-p.started:
		if host != peer || state.Snapshot().Phase != session.Connected {
			t.Fatal("unexpected call")
		}
	case <-time.After(35 * time.Second):
		t.Fatalf("no connection, phase %d", state.Snapshot().Phase)
	}
	call := state.Snapshot()
	UseGridScreen()
	UseSystemScreen()
	api.SetViewShape(640, 360)
	if api.Address() != self || screen.Get() != original || state.Snapshot() != call {
		t.Fatal("session changed during switch")
	}
	publish("switched")
	await("switched")
	if name == "one" {
		actions.Current().HangUp()
	}
	select {
	case host := <-p.ended:
		if host != peer {
			t.Fatal("wrong peer ended")
		}
	case <-time.After(12 * time.Second):
		t.Fatal("no end")
	}
}
