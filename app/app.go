// Package app starts Say for its two programs, the terminal utility (say,
// cmd/say) and the window (Say, cmd/sayapp): the command line, the log, the
// core (saycore's api) and the calls, shown by ui. What only one of them
// does (the window and the tray, a terminal of its own) is its own.
//
//	opts, more, err := app.Options()   // -version and the like: more false
//	s, err := app.Open(opts, hidden)   // the core, the menu
//	defer s.Close()
//	ui.StartHome(quit)                 // the program's own views
//	return s.Serve()                   // the node and the calls, until Quit
package app

import (
	"context"
	"errors"
	"fmt"
	"github.com/svanichkin/say/clip"
	"github.com/svanichkin/say/internal/session"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/menus"
	"io"
	"log"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/tones"
	"github.com/svanichkin/say/ui"
	"github.com/svanichkin/saycore/api"
	"github.com/svanichkin/saycore/conf"
	"github.com/svanichkin/saycore/device"
	"github.com/svanichkin/saycore/logs"
	"path/filepath"
)

// pushPart, pushRelay and pushKey: Say's part of the push keys and the
// address of the relay that wakes phones, sealed into an official build by
// cmd/sealpart (part_gen.go, never in git; "": none), for the core.
var pushPart, pushRelay, pushKey string

// Options parses the command line. -version, -donate and -support are
// answered here: more is false, there is nothing else to do.
func Options() (opts *AppOptions, more bool, err error) {
	o, err := ParseCLI()
	if err != nil {
		return nil, false, err
	}
	if o.ShowVersion {
		fmt.Printf("say %s\n", Version())
		if !o.ShowDonate {
			return nil, false, nil
		}
	}
	if o.ShowDonate {
		fmt.Println("Donate:")
		fmt.Println(donateMonero)
		return nil, false, nil
	}
	if o.Support {
		fmt.Println(support)
		return nil, false, nil
	}
	return o, true, nil
}

const donateMonero = "Monero: 41uoDd1PNKm7j4LaBHHZ77ZPbEwEJzaRHhjEqFtKLZeWjd4sNfs3mtpbw1mcQrnNLBKWSJgui9ELEUz217Ui6kF13SmF4t5"
const support = "Say support: https://github.com/svanichkin/say"

// A Session is Say running: its configuration taken, the core configured,
// the menu up; Serve brings the node and the calls.
type Session struct {
	calls   session.Calls
	opts    *AppOptions
	ctx     context.Context
	cancel  context.CancelFunc
	closes  []func()
	serving atomic.Bool
}

// Open takes the configuration (one Yggdrasil address runs once: two copies
// with it reset each other's calls), opens the log, configures the core,
// shows its calls in ui and starts the menu. hidden reports whether the
// window is off the screen (nil: a terminal, always shown).
func Open(opts *AppOptions, hidden func() bool) (s *Session, err error) {
	return openSession(opts, hidden, true)
}

// OpenNative leaves screen and renderer creation to the desktop host.
func OpenNative(opts *AppOptions, hidden func() bool) (*Session, error) {
	return openSession(opts, hidden, false)
}

func openSession(opts *AppOptions, hidden func() bool, attachScreen bool) (s *Session, err error) {
	s = &Session{opts: opts}
	sess := s // s is nil on an error's return: what it opened is closed all the same
	defer func() {
		if err != nil {
			sess.Close()
		}
	}()
	release, err := conf.LockConfig(opts.ConfigPath)
	if err != nil {
		return nil, err
	}
	s.closes = append(s.closes, func() { release() })

	switch {
	case device.IsCameraFile(opts.Camera):
		device.SetCameraFile(opts.Camera) // a clip as the camera
	case opts.Camera != "":
		// gocam opens this device only (Linux; e.g. a v4l2loopback node).
		os.Setenv("GOCAM_DEVICE", opts.Camera)
	}
	ui.SetVideoFPSLimit(opts.MaxVideoFPS)
	ui.SetVersion(Version())

	role := "server"
	if opts.Mode == ModeClient {
		role = "client"
	}
	logWriter, closeLog, logPath, logErr := initLogSink(opts.ConfigPath, role, opts.LogEnabled)
	if closeLog != nil {
		s.closes = append(s.closes, func() { closeLog() })
	}
	logOutput := io.Writer(os.Stderr)
	if logWriter != nil {
		logOutput = io.MultiWriter(os.Stderr, logWriter)
	}
	log.SetOutput(logs.Writer(logOutput))
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	log.Printf("[debug] %s %s, %s/%s, args %q", role, Version(), runtime.GOOS, runtime.GOARCH, os.Args[1:])
	if logWriter != nil && logErr == nil {
		fmt.Fprintf(os.Stderr, "[say] logs: %s\n", logPath)
	} else if logErr != nil {
		fmt.Fprintf(os.Stderr, "[say] log file disabled (%v)\n", logErr)
	}

	s.ctx, s.cancel = signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	s.closes = append(s.closes, s.cancel)
	ui.SetInterrupt(s.cancel) // Ctrl+C and the window's close button: no signal needed (Windows has none)

	// The core (api): the node's key in the configuration, the switches
	// beside it (the command line's off over them), the calls' sound and
	// picture.
	err = api.Configure(&api.Settings{
		Key:         opts.ConfigPath,
		Verbose:     conf.Verbose,
		Version:     Version(),
		AudioCodec:  opts.AudioCodec,
		Microphone:  !opts.NoMic,
		SystemVoice: opts.SysAudio,
		VideoCodec:  opts.VideoCodec,
		VideoQ:      opts.VideoQ,
		VideoQMax:   opts.VideoQMax,
		MaxVideoFPS: opts.MaxVideoFPS,
		VideoHold:   opts.VideoHold,
		VideoBand:   opts.VideoBand,
		Ghost:       opts.Ghost,
		NoLAN:       opts.NoLAN,
		NoDirect:    opts.NoDirect,
		NetSim:      opts.NetSim,
		HoldDebug:   opts.HoldDebug,
		Menu:        opts.ConfigPath,
		Contacts:    opts.ContactsDir,
		Port:        opts.ListenPort,
		PushPart:    pushPart,
		PushRelay:   pushRelay,
		PushKey:     pushKey,
	})
	if err != nil {
		return nil, err
	}
	s.closes = append(s.closes, session.Bind(&s.calls))
	ui.SetColorFilter(opts.ColorFilter)
	ui.SetColorMode(opts.Colors)
	if attachScreen {
		UseGridScreen()
	} else {
		s.closes = append(s.closes, installDesktop())
	}
	if logWriter != nil {
		log.SetOutput(logs.Writer(logWriter))
	} else {
		log.SetOutput(io.Discard)
	}
	if hidden == nil { // a terminal: its screen is Say's alone from here
		s.closes = append(s.closes, keepStderr())
	}
	if attachScreen && hidden != nil {
		ui.EnsureRenderer(s.ctx)
	}
	tones.Warm()                     // a call's ring starts at once
	api.SetGhostColour(look.Self)    // ghost mode's cover in our colour: Say's accent
	menus.SetSounds(&tones.Caller{}) // what the caller hears: the ring, the fail sound
	ui.SetMenuSound(tones.Menu)      // the menus' sounds, over whatever plays
	look.KeepFace(strings.TrimSuffix(opts.ConfigPath, filepath.Ext(opts.ConfigPath)) + "-face.json")
	menus.SetAppearance(model.FaceItems) // the shape people are shown in, in Внешность
	menus.SetClipboard(clip.System{})    // what the menu copies: the system's clipboard
	ui.SetHomePreview(ui.LookPreview(hidden))
	s.closes = append(s.closes, func() { ui.SetHomePreview(nil) })

	// The address book: the home screen's, and callers' names. Waiting for
	// calls, the home screen shows at once, while the node comes up (our
	// address on it once it is known; a call made before it is up waits).
	if err := menus.StartMenu(); err != nil { // the menu through api, its calls made as a phone's
		return nil, s.failed(err)
	}
	// First its way into the network, then the home screen; the first
	// start's steps over both (Serve goes into the network after them).
	ui.Join()
	return s, nil
}

// Quit ends Serve: Say stops.
func (s *Session) Quit() { s.cancel() }

// Close lets the configuration and the log go.
func (s *Session) Close() {
	for i := len(s.closes) - 1; i >= 0; i-- {
		s.closes[i]()
	}
	s.closes = nil
}

// failed shows why Say stopped on its screen (the reason, not the menu).
func (s *Session) failed(err error) error {
	ui.JoinOver()
	ui.ShowHome(false)
	ui.SetStatusMessage(lang.T(lang.Failure) + "\n" + err.Error())
	return err
}

// Serve brings the node up (its address on the home screen at once), takes
// calls and makes the command line's, until Quit; then hangs up.
func (s *Session) Serve() error {
	return s.serve(sessionNode{
		start: api.Start, stop: api.Stop, waitOnline: api.WaitOnline,
		address: api.Address, listenOn: api.ListenOn, hangUp: api.HangUp,
	})
}

// Only the session starts the node and listens for calls. Tests can exercise
// the same lifetime with an offline node, without replacing global callbacks.
type sessionNode struct {
	start      func() error
	stop       func()
	waitOnline func(context.Context, time.Duration) error
	address    func() string
	listenOn   func(api.Events, int) error
	hangUp     func()
}

var errAlreadyServed = errors.New("session already served")

func (s *Session) serve(node sessionNode) error {
	if !s.serving.CompareAndSwap(false, true) {
		return errAlreadyServed
	}

	opts := s.opts
	if opts.Mode != ModeClient {
		ui.ShowHome(true)
	}
	// The first start's steps before anything of the network: no node, no
	// peers, no relay until they are done (the home screen is they alone).
	if err := menus.WaitWelcomed(s.ctx); err != nil {
		return nil // Say quit on them
	}
	// The node, the menu on it: our card to whoever we talk to, the relay,
	// who is online (api).
	if err := node.start(); err != nil {
		return s.failed(err)
	}
	defer node.stop()
	ui.SetStatusMessage(lang.T(lang.JackIn) + "\n" + lang.T(lang.YggMesh))
	online := true
	if err := node.waitOnline(s.ctx, 30*time.Second); err != nil {
		if errors.Is(err, context.Canceled) {
			return nil
		}
		if opts.Mode == ModeClient {
			return s.failed(err)
		}
		// No internet now: Say stays, its menu there, and takes calls once
		// the node finds the network.
		log.Printf("[p2p] %v: waiting for the network", err)
		online = false
	}
	localAddr := strings.TrimSpace(node.address())
	if online {
		logs.LogV("[p2p] online %s", api.PeerAddr(localAddr, opts.ListenPort))
	}
	if online && opts.DialAddr == "" && localAddr != "" {
		hint := sayHint(localAddr, opts.ListenPort)
		ui.SetCopyableStatus(lang.T(lang.NodeOnline)+"\n"+hint+"\n"+lang.T(lang.HandOver), hint)
	}

	if opts.FriendName != "" {
		addr, err := api.LookupName(opts.FriendName)
		if err != nil {
			return s.failed(err)
		}
		if opts.DialAddr == "" {
			opts.DialAddr = addr
		}
	}

	// Calls (package core, through api as a phone's): the media port, the
	// calls taken and made; a call coming in rings on Say's screen (calls).
	// Calls are taken and made from the home screen. One by an address on
	// the command line redials while the line drops, until hung up; then
	// the home screen. Its port may be taken (a server of the same
	// machine): it calls out all the same.
	if err := node.listenOn(&calls{self: localAddr, state: &s.calls}, opts.ListenPort); err != nil {
		if !errors.Is(err, api.ErrCallsOutOnly) || opts.DialAddr == "" {
			return s.failed(err)
		}
		log.Printf("[p2p] %v", err)
	} else if localAddr != "" {
		log.Printf("[hint] %s", sayHint(localAddr, opts.ListenPort))
	}
	if opts.DialAddr != "" {
		host, port, err := dialTarget(opts.DialAddr, opts.ListenPort)
		if err != nil {
			return s.failed(fmt.Errorf("dial target: %w", err))
		}
		ui.JoinOver()
		if err := menus.Redial(host, port); err != nil {
			return s.failed(err)
		}
	}

	<-s.ctx.Done()
	log.Println("shutting down")
	node.hangUp()
	ui.SetStatusMessage("")
	return nil
}

// dialTarget is the address on the command line (menus.CommandAddress): an
// IPv6 address, bare or [host]:port, or the address in Braille; defPort
// where it names none. Nothing else.
func dialTarget(raw string, defPort int) (string, int, error) {
	d, err := menus.CommandAddress(raw)
	if err != nil {
		return "", 0, fmt.Errorf("not an IPv6 address nor the address in Braille: %w", err)
	}
	if d.Port == 0 {
		d.Port = defPort
	}
	return d.Host, d.Port, nil
}

// sayHint is the command that calls addr.
func sayHint(addr string, port int) string {
	return fmt.Sprintf("say \"%s\"", api.PeerAddr(addr, port))
}
