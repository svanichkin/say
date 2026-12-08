// Package api is Say's core for the interfaces drawn around it: first the
// phones' apps (mobile), bound with gomobile into a static framework
// for iOS and an .aar for Android: the Go core (the Yggdrasil node, and in steps the calls,
// Babe's video, the voice, the contacts) with an API of plain types; the
// apps around it are native (PushKit and CallKit, FCM and
// ConnectionService), as a phone's calls must be.
//
// Its first step: the node up, its address, and the push token registered
// with the relay, so a call wakes the phone.
//
//	gomobile bind -tags nobignum -target ios ./api
//	gomobile bind -tags nobignum -target android ./api
package api

import (
	"context"
	"errors"
	"github.com/svanichkin/say/logs"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/svanichkin/say/network"
	"github.com/svanichkin/say/network/relay"
)

var (
	mu sync.Mutex
	tr network.Transport
)

// relayTimeout bounds a talk with the relay; RegisterPush tries again,
// relayGap apart, for registerFor (a node just up may not have its way to
// the relay yet).
const (
	relayTimeout = 20 * time.Second
	relayGap     = 3 * time.Second
	registerFor  = 2 * time.Minute
)

// Start brings the Yggdrasil node up, its key where Configure said (a
// phone's: Configure(PhoneSettings(dir, contactsDir)) first): the address
// is for good. The menu made before (StartMenu) goes online with it.
func Start() error {
	s := configured()
	if s == nil {
		return errors.New("say: not configured (Configure)")
	}
	mu.Lock()
	if tr != nil {
		mu.Unlock()
		return nil
	}
	t, err := network.SetupTransport(network.TransportYggdrasil, s.Verbose, s.Key)
	if err != nil {
		mu.Unlock()
		return err
	}
	tr = t
	mu.Unlock()
	log.Printf("[api] core %s", s.Version)
	menuOnline()
	return nil
}

// Address is the phone's Yggdrasil address ("" before Start): the one on
// its card, the one a call wakes.
func Address() string {
	mu.Lock()
	defer mu.Unlock()
	if tr == nil {
		return ""
	}
	return tr.LocalAddr()
}

// WaitReady waits until the node has found the network (at most seconds).
func WaitReady(seconds int) error {
	t, err := transport()
	if err != nil {
		return err
	}
	return t.WaitReady(context.Background(), time.Duration(seconds)*time.Second)
}

// RegisterPush gives the relay the token Apple or Google gave the app
// (platform "apns" or "fcm"; sandbox: APNs' development server, a debug
// build's): a call to this phone's address then wakes it. Call it at each
// start, and when the token changes.
func RegisterPush(platform, token string, sandbox bool) error {
	t, err := transport()
	if err != nil {
		return err
	}
	end := time.Now().Add(registerFor)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), relayTimeout)
		err = relay.Register(ctx, t.DialTCP, platform, token, sandbox)
		cancel()
		if err == nil || time.Now().Add(relayGap).After(end) {
			notePush(err) // Settings → Diagnostics
			return err
		}
		time.Sleep(relayGap)
	}
}

// UnregisterPush: no more pushes to this phone (the user turned them off).
func UnregisterPush() error {
	t, err := transport()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), relayTimeout)
	defer cancel()
	return relay.Unregister(ctx, t.DialTCP)
}

// Stop brings the node down.
func Stop() {
	stopMenu()
	stopCalls()
	mu.Lock()
	defer mu.Unlock()
	if tr != nil {
		tr.Close()
		tr = nil
	}
}

func transport() (network.Transport, error) {
	mu.Lock()
	defer mu.Unlock()
	if tr == nil {
		return nil, errors.New("say: not started")
	}
	return tr, nil
}

// Logger takes the core's log, line by line (the app's console).
type Logger interface {
	Log(line string)
}

type logWriter struct{ l Logger }

func (w logWriter) Write(p []byte) (int, error) {
	w.l.Log(strings.TrimRight(string(p), "\n"))
	return len(p), nil
}

// LogV writes a line to Say's log when it is verbose (a screen's own
// news, beside the core's).
func LogV(format string, args ...any) { logs.LogV(format, args...) }

// SetLogger sends the core's log to l (nil: the default, stderr).
func SetLogger(l Logger) {
	if l == nil {
		log.SetOutput(os.Stderr)
		return
	}
	log.SetOutput(logWriter{l})
	log.SetFlags(log.Lmicroseconds)
}
