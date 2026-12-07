package core

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/svanichkin/say/conf"
	"github.com/svanichkin/say/contacts"
	"github.com/svanichkin/say/core/callstate"
	"github.com/svanichkin/say/network"
	"github.com/svanichkin/say/network/relay"
	"github.com/svanichkin/say/network/tcp"
	"github.com/svanichkin/say/network/udp"
)

// Calls are Say's calls on a node, whoever draws them (Say's window and
// terminal, a phone's app): the media port, the calls taken (Serve), the
// calls made (Dial, Redial), a phone woken for one (Wake). What a screen
// shows of a call made comes to it as DialEvents; of a call's media, as
// OnMedia.
type Calls struct {
	t     network.Transport
	view  *tcp.TermSizeSync
	pc    net.PacketConn
	media tcp.MediaSessionFactory

	mu   sync.Mutex
	stop func() error
}

// MediaHooks tell a screen of a call's media: Before, as it is about to
// begin (the peer's address: the screen's colours for it); Started, once
// it runs, with a channel closed when it ends. Either may be nil.
type MediaHooks struct {
	Before  func(peerHost string)
	Started func(peerHost string, done <-chan struct{})
}

// NewCalls binds the calls' media port on t (port: Say's, both TCP and
// UDP); view is the size this side shows the peer's video at (told to the
// peer at each call's start) and where the peer's request of ours goes.
func NewCalls(t network.Transport, port int, view *tcp.TermSizeSync, hooks MediaHooks) (*Calls, error) {
	pc, err := t.ListenUDP(port)
	if err != nil {
		return nil, fmt.Errorf("udp listen failed: %w", err)
	}
	c := &Calls{t: t, view: view, pc: pc}
	c.media = func(peerHost string, remote *net.UDPAddr, peer tcp.PeerInfo) (tcp.MediaSession, error) {
		// Every call starts with the default audio buffers (-audio
		// changes last one call). Where the peer is only matters for the
		// log: a LAN peer means multicast found a direct link.
		udp.ResetAudioSettings()
		if hooks.Before != nil {
			hooks.Before(peerHost)
		}
		if t.IsLocalPeer(peerHost) {
			log.Printf("[p2p] peer %s is in the local network (direct link)", peerHost)
		} else {
			log.Printf("[p2p] peer %s is reached over the internet", peerHost)
		}
		// We decode the peer's voice with the codec it announced (an
		// older peer announces none and expects ours). Ghost mode, ours in
		// this call: our voice masked (package ghost).
		udp.SetGhostVoice(tcp.CallGhost())
		sess, err := udp.StartSession(pc, remote, peer.AudioCodec, peer.Proto, peer.MonoView)
		if err != nil {
			return nil, err
		}
		if hooks.Started != nil {
			hooks.Started(peerHost, sess.Done())
		}
		go logCallHealth(peerHost, sess.Done()) // DEBUG-TEMP
		go showPeerPath(t, peerHost, sess.Done())
		// The call's ghost mode, turned in the call's menu too (ghost.go);
		// the caller asks for a direct link unless either side is in ghost
		// mode (it would show each the other's IP address); it lasts as
		// long as the call.
		return StartCallGhost(sess, t, peerHost, remote != nil, peer.Ghost), nil
	}
	return c, nil
}

// LocalAddr is the media port's address.
func (c *Calls) LocalAddr() net.Addr { return c.pc.LocalAddr() }

// Serve takes calls on port; nameOf names a caller by its address (nil:
// none, the name it gives); ring asks the user about a call ringing (nil:
// calls are declined).
func (c *Calls) Serve(port int, nameOf func(host string) string, ring tcp.RingHook) error {
	ln, err := c.t.ListenTCP(port)
	if err != nil {
		return fmt.Errorf("listen failed: %w", err)
	}
	stop, err := tcp.StartSignalServerTCP(ln, nameOf, ring, port, c.view, c.media)
	if err != nil {
		ln.Close()
		return err
	}
	c.mu.Lock()
	c.stop = stop
	c.mu.Unlock()
	return nil
}

// Close stops taking calls and closes the media port.
func (c *Calls) Close() {
	c.mu.Lock()
	stop := c.stop
	c.stop = nil
	c.mu.Unlock()
	if stop != nil {
		_ = stop()
	}
	c.pc.Close()
}

// DialStep is where a call made is.
type DialStep int

const (
	DialCalling      DialStep = iota // a try begins (Attempt: its number)
	DialRingingThere                 // it rings at the peer's
	DialConnected                    // answered: the call is on
	DialLost                         // the call dropped (Redial: dialled again)
	DialBusy                         // the line busy (Redial: again in Retry)
	DialFailed                       // a try failed (Err; Redial: again in Retry; Dial: Retry 0, no more)
	DialIncompatible                 // the versions cannot talk (Err): no more tries
)

// DialEvent is what a screen shows of a call made.
type DialEvent struct {
	Step    DialStep
	Target  string // the peer as shown (PeerAddr)
	Attempt int
	Retry   time.Duration
	Err     error
}

// A phone asleep (the relay wakes it) is woken as it is called, and
// dialled until wakeFor has passed, a try at most every wakeGap: a phone
// takes some seconds to wake, start Say and find its routes.
const (
	wakeFor     = 45 * time.Second
	wakeGap     = 3 * time.Second
	wakeTimeout = 25 * time.Second // the relay's answer, a token signed with it included
)

// Wake asks the relay to wake host for our call (self: our address).
func (c *Calls) Wake(ctx context.Context, self, host string) {
	ctx, cancel := context.WithTimeout(ctx, wakeTimeout)
	defer cancel()
	start := time.Now()
	if err := relay.Wake(ctx, c.t.DialTCP, self, host); err != nil {
		if !errors.Is(err, relay.ErrUnavailable) && ctx.Err() == nil {
			log.Printf("[relay] wake of %s: %v", host, err)
		}
		return
	}
	log.Printf("[relay] %s woken in %v", host, time.Since(start).Round(time.Millisecond))
}

// NotTaken reports whether a call was not taken there: the line busy, the
// call declined or unanswered. No redial.
func NotTaken(err error) bool {
	return errors.Is(err, tcp.ErrPeerBusy) || errors.Is(err, tcp.ErrDeclined) || errors.Is(err, tcp.ErrNoAnswer)
}

// dialResult is a dial's outcome (tcp.StartSignalClientTCP's).
type dialResult struct {
	stop   func() error
	done   <-chan struct{}
	hungUp func() bool
	err    error
}

// signal is a dial and its handshake (tcp.StartSignalClientTCP over c's
// network; a test's own).
var signal = func(c *Calls, ctx context.Context, host string, port int, ringing func()) (stop func() error, done <-chan struct{}, hungUp func() bool, err error) {
	return tcp.StartSignalClientTCP(ctx, conf.HostnameOr("me"), host, port, c.view, c.media, c.t.DialTCP, ringing)
}

// dial runs a dial and its handshake aside (they have their own timeouts,
// up to 10 s each, and take no context), so that ctx's end does not wait
// for them: a connection that still comes up afterwards is hung up.
func (c *Calls) dial(ctx context.Context, host string, port int, ringing func()) (dialResult, error) {
	dialed := make(chan dialResult, 1)
	go func() {
		stop, done, hungUp, err := signal(c, ctx, host, port, ringing)
		dialed <- dialResult{stop, done, hungUp, err}
	}()
	select {
	case <-ctx.Done():
		go func() {
			if r := <-dialed; r.err == nil {
				r.stop()
			}
		}()
		return dialResult{}, ctx.Err()
	case r := <-dialed:
		return r, nil
	}
}

// Dial makes a call (the home screen's): a few tries while the line cannot
// be reached (woken: a phone waking up, tried until wakeFor has passed),
// then the call until either side hangs up or it drops; no redial. ctx
// ends it at any time.
func (c *Calls) Dial(ctx context.Context, d contacts.Device, woken bool, ev func(DialEvent)) error {
	target := PeerAddr(d.Host, d.Port)
	res, err := c.connect(ctx, d, woken, ev)
	if err != nil {
		failed(err, target, ev)
		return err
	}
	return talk(ctx, res, target, ev)
}

// DialAll calls a person's devices at once (woken[i]: device i a phone
// waking up): each dialled as Dial dials one, the first to answer is the
// call and the others' dials are given up (their lines closed: it stops
// ringing there). The screen hears one call: calling, ringing there (the
// first to ring), answered. None answering: why, by what matters most
// (declined, busy, unanswered, the versions, the last reason).
func (c *Calls) DialAll(ctx context.Context, ds []contacts.Device, woken []bool, ev func(DialEvent)) error {
	if len(ds) == 0 {
		return errors.New("no device to call")
	}
	if len(ds) == 1 {
		return c.Dial(ctx, ds[0], woken[0], ev)
	}
	type outcome struct {
		i   int
		res dialResult
		err error
	}
	first := PeerAddr(ds[0].Host, ds[0].Port)
	var calling, ringing sync.Once
	one := func(e DialEvent) { // one call to the screen, whichever device
		switch e.Step {
		case DialCalling:
			calling.Do(func() { ev(DialEvent{Step: DialCalling, Target: first, Attempt: 1}) })
		case DialRingingThere:
			ringing.Do(func() { ev(DialEvent{Step: DialRingingThere, Target: first}) })
		}
	}
	results := make(chan outcome, len(ds))
	cancels := make([]context.CancelFunc, len(ds))
	for i, d := range ds {
		dctx, cancel := context.WithCancel(ctx)
		cancels[i] = cancel
		go func() {
			res, err := c.connect(dctx, d, woken[i], one)
			results <- outcome{i, res, err}
		}()
	}
	defer func() {
		for _, cancel := range cancels {
			cancel()
		}
	}()
	var errs []error
	for n := 0; n < len(ds); n++ {
		r := <-results
		if r.err != nil {
			errs = append(errs, r.err)
			continue
		}
		for j, cancel := range cancels { // answered here: the others stop ringing
			if j != r.i {
				cancel()
			}
		}
		go func(left int) { // one that came up all the same is hung up
			for range left {
				if o := <-results; o.err == nil {
					o.res.stop()
				}
			}
		}(len(ds) - n - 1)
		target := PeerAddr(ds[r.i].Host, ds[r.i].Port)
		log.Printf("[p2p] answered on %s of %d devices", target, len(ds))
		return talk(ctx, r.res, target, ev)
	}
	err := worst(errs)
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	failed(err, first, ev)
	return err
}

// worst is why no device took the call: declined, busy, unanswered, the
// versions, else the last reason.
func worst(errs []error) error {
	var incompatible *tcp.IncompatibleError
	for _, want := range []func(error) bool{
		func(e error) bool { return errors.Is(e, tcp.ErrDeclined) },
		func(e error) bool { return errors.Is(e, tcp.ErrPeerBusy) },
		func(e error) bool { return errors.Is(e, tcp.ErrNoAnswer) },
		func(e error) bool { return errors.As(e, &incompatible) },
	} {
		for _, e := range errs {
			if want(e) {
				return e
			}
		}
	}
	return errs[len(errs)-1]
}

// connect dials d until it answers: a few tries while the line cannot be
// reached (woken: a phone waking up, tried until wakeFor has passed); not
// taken there (busy, declined, unanswered) or other versions: at once.
func (c *Calls) connect(ctx context.Context, d contacts.Device, woken bool, ev func(DialEvent)) (dialResult, error) {
	tries := 3
	if woken {
		tries = 1 << 30
	}
	began := time.Now()
	target := PeerAddr(d.Host, d.Port)
	for attempt := 1; ; attempt++ {
		// One call to the user: its tries are not shown (a mesh route is
		// often found only on the second).
		ev(DialEvent{Step: DialCalling, Target: target, Attempt: 1})
		res, err := c.dial(ctx, d.Host, d.Port, func() { ev(DialEvent{Step: DialRingingThere, Target: target}) })
		if err != nil {
			return dialResult{}, err
		}
		if res.err == nil {
			return res, nil
		}
		var incompatible *tcp.IncompatibleError
		if errors.As(res.err, &incompatible) || NotTaken(res.err) || attempt >= tries || woken && time.Since(began) >= wakeFor {
			return dialResult{}, res.err
		}
		log.Printf("[p2p] dial %s failed: %v", target, res.err)
		wait := time.Duration(attempt) * time.Second
		if woken && wait > wakeGap {
			wait = wakeGap
		}
		select {
		case <-ctx.Done():
			return dialResult{}, ctx.Err()
		case <-time.After(wait):
		}
	}
}

// failed tells the screen why a call made did not come about: the versions
// cannot talk, or it could not be reached; not taken there or given up by
// us, nothing (the home screen at once).
func failed(err error, target string, ev func(DialEvent)) {
	var incompatible *tcp.IncompatibleError
	switch {
	case errors.As(err, &incompatible):
		ev(DialEvent{Step: DialIncompatible, Target: target, Err: err})
	case NotTaken(err), errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
	default:
		ev(DialEvent{Step: DialFailed, Target: target, Err: err})
	}
}

// talk is a call answered, until either side hangs up, it drops or ctx
// ends.
func talk(ctx context.Context, res dialResult, target string, ev func(DialEvent)) error {
	ev(DialEvent{Step: DialConnected, Target: target})
	log.Printf("[p2p] dial established to %s", target)
	select {
	case <-ctx.Done():
	case <-res.done:
	}
	res.stop()
	log.Printf("[p2p] the call with %s is over", target)
	return nil
}

// Redial calls host (an address on the command line) and dials again
// while the line drops, until either side hangs up, the call is not taken,
// or ctx ends.
func (c *Calls) Redial(ctx context.Context, host string, port int, ev func(DialEvent)) error {
	const (
		initialDelay = time.Second
		maxDelay     = 15 * time.Second
	)
	target := PeerAddr(host, port)
	delay := initialDelay
	for attempt := 1; ; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		ev(DialEvent{Step: DialCalling, Target: target, Attempt: attempt})
		dialStarted := time.Now() // DEBUG-TEMP
		res, err := c.dial(ctx, host, port, func() { ev(DialEvent{Step: DialRingingThere, Target: target}) })
		if err != nil {
			return err
		}
		if res.err == nil {
			ev(DialEvent{Step: DialConnected, Target: target})
			log.Printf("[p2p] dial established to %s", target)
			log.Printf("[debug] redial: attempt %d connected in %v", attempt, time.Since(dialStarted).Round(time.Millisecond)) // DEBUG-TEMP
			established := time.Now()                                                                                          // DEBUG-TEMP
			delay, attempt = initialDelay, 0
			select {
			case <-ctx.Done():
				res.stop()
				return ctx.Err()
			case <-res.done:
				res.stop()
			}
			if res.hungUp() { // hung up, not lost: no redial
				log.Printf("[p2p] %s hung up: the call is over", target)
				return nil
			}
			log.Printf("[p2p] connection to %s lost", target)
			// DEBUG-TEMP: why is in the "control stream ... ended" line just before.
			log.Printf("[debug] redial: the call lasted %v; dialing again now", time.Since(established).Round(time.Millisecond))
			ev(DialEvent{Step: DialLost, Target: target})
			continue
		}
		var incompatible *tcp.IncompatibleError
		switch {
		case errors.As(res.err, &incompatible): // redialing cannot help until one side is updated
			log.Printf("[p2p] %s: %v", target, res.err)
			ev(DialEvent{Step: DialIncompatible, Target: target, Err: res.err})
			return res.err
		case errors.Is(res.err, tcp.ErrDeclined), errors.Is(res.err, tcp.ErrNoAnswer): // not taken: no redial
			log.Printf("[p2p] %s: %v", target, res.err)
			return res.err
		case errors.Is(res.err, tcp.ErrPeerBusy):
			log.Printf("[p2p] %s is busy with another call", target)
			ev(DialEvent{Step: DialBusy, Target: target, Attempt: attempt, Retry: delay})
		default:
			log.Printf("[p2p] dial failed: %v", res.err)
			log.Printf("[debug] redial: attempt %d failed after %v; next in %v", attempt, time.Since(dialStarted).Round(time.Millisecond), delay) // DEBUG-TEMP
			ev(DialEvent{Step: DialFailed, Target: target, Attempt: attempt, Retry: delay, Err: res.err})
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		delay = min(2*delay, maxDelay)
	}
}

// PeerAddr is a peer as shown and as typed: its address, bracketed with
// the port when the port is not Say's.
func PeerAddr(host string, port int) string {
	plain := strings.Trim(strings.TrimSpace(host), "[]")
	if plain == "" {
		return "<address>"
	}
	if port > 0 && port != network.DefaultListenPort {
		if strings.Contains(plain, ":") {
			return fmt.Sprintf("[%s]:%d", plain, port)
		}
		return fmt.Sprintf("%s:%d", plain, port)
	}
	return plain
}

// showPeerPath shows next to the ping which way the call goes, P2P or
// through Yggdrasil, until the media session ends. A direct link comes and
// goes during a call, so it is looked at every second.
func showPeerPath(t network.Transport, peer string, done <-chan struct{}) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	last := ""
	for {
		path := callstate.PathMesh
		if t.IsDirectPeer(peer) {
			path = callstate.PathDirect
		}
		if path != last {
			log.Printf("[p2p] the call goes %s to %s", path, peer)
			last = path
		}
		callstate.UpdatePeerPath(path)
		select {
		case <-done:
			callstate.UpdatePeerPath("")
			return
		case <-tick.C:
		}
	}
}

// logCallHealth logs the call's state every few seconds until the media
// session ends, and how long it lasted. DEBUG-TEMP: remove once calls are
// reliable.
func logCallHealth(peer string, done <-chan struct{}) {
	started := time.Now()
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-done:
			log.Printf("[debug] media with %s stopped after %v", peer, time.Since(started).Round(time.Second))
			return
		case <-tick.C:
			txA, txV, rxA, rxV := callstate.NetRateSnapshot()
			rxVL, rxVAt := callstate.RxVideoLossSnapshot()
			peerVL, peerVAt := callstate.PeerVideoLossSnapshot()
			rxAL, rxAAt := callstate.RxAudioLossSnapshot()
			age := func(t time.Time) string {
				if t.IsZero() {
					return "never"
				}
				return time.Since(t).Round(time.Second).String() + " ago"
			}
			log.Printf("[debug] health %s +%v: rtt %v; tx audio %.1f video %.1f kB/s; rx audio %.1f video %.1f kB/s; rx video loss %.0f%% (%s), peer's of ours %.0f%% (%s), rx audio loss %.0f%% (%s); ygg %v",
				peer, time.Since(started).Round(time.Second), callstate.PeerLatencySnapshot(), txA, txV, rxA, rxV,
				rxVL*100, age(rxVAt), peerVL*100, age(peerVAt), rxAL*100, age(rxAAt), network.Connected())
		}
	}
}
