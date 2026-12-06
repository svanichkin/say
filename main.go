package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/svanichkin/say/core"
	"github.com/svanichkin/say/core/callstate"
	"github.com/svanichkin/say/core/home"
	"github.com/svanichkin/say/core/menu"
	"github.com/svanichkin/say/core/screen"
	"github.com/svanichkin/say/lang"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/svanichkin/say/conf"
	"github.com/svanichkin/say/contacts"
	"github.com/svanichkin/say/dbg"
	"github.com/svanichkin/say/device"
	"github.com/svanichkin/say/ghost"
	"github.com/svanichkin/say/gui"
	"github.com/svanichkin/say/logs"
	"github.com/svanichkin/say/network"
	"github.com/svanichkin/say/network/tcp"
	"github.com/svanichkin/say/network/udp"
	"github.com/svanichkin/say/tones"
	"github.com/svanichkin/say/ui"
	"golang.org/x/term"
)

var version = "dev"

const donateMonero = "Monero: 41uoDd1PNKm7j4LaBHHZ77ZPbEwEJzaRHhjEqFtKLZeWjd4sNfs3mtpbw1mcQrnNLBKWSJgui9ELEUz217Ui6kF13SmF4t5"
const support = "Say support: https://github.com/svanichkin/say"

func main() {
	os.Args = dropProcessSerial(os.Args)
	lang.Init(os.Args[1:])
	crashLog := keepCrashes()
	run := run
	if chooseGUI(os.Args[1:]) {
		// The window takes the main thread; Say runs beside it and draws
		// into it as into a terminal.
		ui.SetPixelMode()
		app := run
		run = func() error {
			return gui.Run(app, gui.Input{
				Key: ui.KeyInput, Paste: ui.PasteInput, Click: ui.ClickAt, Hover: ui.HoverAt, Interrupt: ui.Interrupt, Closed: ui.WindowClosed,
				Resized: ui.RequestRedraw, Detail: ui.StepVideoDetail,
				Frame: ui.PixelFrame, FrameRGB: ui.FrameRGB, FrameRGBRow: ui.FrameRGBRow, FrameY: ui.FrameY,
				Accents: ui.Accents, Chat: ui.ChatAccent, Brick: ui.BrickColour, Mono: ui.AccentMono, Seeds: ui.FrameSeeds, Latency: callstate.PeerLatencySnapshot,
				Place: windowPlacePath(os.Args[1:]),
			})
		}
	}
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "[say] %v\n", err)
		showError(lang.T(lang.Stopped, err, crashLog))
		os.Exit(1)
	}
}

// keepCrashes sends what the Go runtime prints when Say crashes to a file
// too (say-crash.log in the configuration directory): started from
// Explorer with the window there is no console to show it. It returns the
// file's path.
func keepCrashes() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	path := filepath.Join(dir, "say", "say-crash.log")
	if os.MkdirAll(filepath.Dir(path), 0o755) != nil {
		return ""
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return ""
	}
	if debug.SetCrashOutput(f, debug.CrashOptions{}) != nil {
		f.Close()
		return ""
	}
	f.Close() // SetCrashOutput keeps its own handle
	return path
}

// chooseGUI decides between the window and the terminal before anything
// starts (the window has to be set up first; the arguments are parsed
// properly later). -gui and -text decide. With neither: started in a
// terminal, Say works in it; started as a program (a double click in
// Explorer, which gives Say a console of its own; an app bundle or a
// launcher, with no terminal at all), it opens its window where this build
// has one. Over SSH always the terminal (a window would open on the remote
// machine's screen, if at all). The choice is added to the arguments, so that
// what parses them later knows it.
func chooseGUI(args []string) bool {
	switch {
	case flagGiven(args, "gui", "gui=true", "gui=1", "gui=on"):
		return true
	case flagGiven(args, "text", "gui=false", "gui=0", "gui=off"):
		return false
	case !gui.Available() || overSSH() || flagGiven(args, "version", "donate", "support", "help", "h"):
		return false
	case !startedAsProgram():
		return false
	}
	os.Args = append(os.Args, "-gui")
	hideConsole() // Windows: the console Explorer opened for Say is not needed
	return true
}

// startedAsProgram reports whether Say was started as a program rather than
// as the terminal utility. On macOS the program is Say.app: started from the
// bundle; the bare say is the utility, in a terminal however it is started
// (a double click on it opens Terminal anyway). On Windows a double click in
// Explorer (a console of its own); typed in cmd, PowerShell or Windows
// Terminal it is the utility, its output redirected or not. On Plan 9 a rio
// window of its own, not vt. Elsewhere there is no window yet: no terminal
// at all.
var startedAsProgram = func() bool {
	switch runtime.GOOS {
	case "windows":
		return doubleClicked()
	case "plan9":
		// In vt (it sets $TERM) Say is the terminal utility; in a rio
		// window of its own (or drawterm's) it draws the window.
		return os.Getenv("TERM") == ""
	case "darwin":
		exe, err := os.Executable()
		if err != nil {
			return false
		}
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		return inAppBundle(exe)
	}
	return !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd()))
}

// inAppBundle reports whether the executable at path is a macOS app
// bundle's (…/Say.app/Contents/MacOS/say).
func inAppBundle(path string) bool {
	dir := filepath.Dir(path)
	return filepath.Base(dir) == "MacOS" && filepath.Base(filepath.Dir(dir)) == "Contents" &&
		strings.HasSuffix(filepath.Dir(filepath.Dir(dir)), ".app")
}

// windowPlacePath is the file that keeps the window's place, beside the
// configuration: config.json keeps it in config-window.json.
func windowPlacePath(args []string) string {
	cfg := conf.ConfigPathFromArgs(args)
	if cfg == "" {
		return ""
	}
	return strings.TrimSuffix(cfg, filepath.Ext(cfg)) + "-window.json"
}

// dropProcessSerial drops the -psn_… argument that macOS adds when Finder
// starts an app bundle (older versions do): it is not Say's, and an unknown
// flag would stop it.
func dropProcessSerial(args []string) []string {
	out := args[:0:0]
	for _, a := range args {
		if !strings.HasPrefix(a, "-psn_") {
			out = append(out, a)
		}
	}
	return out
}

// overSSH reports whether Say was started in an SSH session.
func overSSH() bool {
	return os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_CLIENT") != "" || os.Getenv("SSH_TTY") != ""
}

// flagGiven reports whether one of the flags (without dashes) is among the
// arguments.
func flagGiven(args []string, names ...string) bool {
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			continue
		}
		a = strings.ToLower(strings.TrimLeft(a, "-"))
		for _, n := range names {
			if a == n {
				return true
			}
		}
	}
	return false
}

func run() (err error) {
	opts, err := conf.ParseCLI()
	if err != nil {
		return err
	}
	if opts.ShowVersion {
		printVersion()
		if !opts.ShowDonate {
			return nil
		}
	}
	if opts.ShowDonate {
		printDonateInfo()
		return nil
	}
	if opts.Support {
		printSupportInfo()
		return nil
	}
	if !opts.NoWT && !opts.GUI && relaunchInTerminal() {
		return nil // Say goes on in a terminal window of its own
	}
	// One configuration (one Yggdrasil address) runs once: two copies with
	// it reset each other's calls.
	releaseConfig, err := conf.LockConfig(opts.ConfigPath)
	if err != nil {
		return err
	}
	defer releaseConfig()

	udp.SetMaxVideoFPS(opts.MaxVideoFPS)
	if err := udp.SetAudioCodec(opts.AudioCodec); err != nil {
		return err
	}
	switch {
	case device.IsCameraFile(opts.Camera):
		device.SetCameraFile(opts.Camera) // a clip as the camera
	case opts.Camera != "":
		// gocam opens this device only (Linux; e.g. a v4l2loopback node).
		os.Setenv("GOCAM_DEVICE", opts.Camera)
	}
	// The handshake tells the peer our version and the codec we send.
	tcp.SetLocalInfo(appVersion(), opts.AudioCodec)
	ui.SetVideoFPSLimit(opts.MaxVideoFPS)
	ui.SetVersion(appVersion())

	role := "server"
	if opts.Mode == conf.ModeClient {
		role = "client"
	}
	logWriter, closeLog, logPath, logErr := initLogSink(opts.ConfigPath, role, opts.LogEnabled)
	if closeLog != nil {
		defer closeLog()
	}
	logOutput := io.Writer(os.Stderr)
	if logWriter != nil {
		logOutput = io.MultiWriter(os.Stderr, logWriter)
	}
	log.SetOutput(logs.Tap(logOutput)) // DEBUG-TEMP: Tap keeps lines for the peer
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	if dbg.On && logWriter != nil && logErr == nil { // DEBUG-TEMP: the peer's log, beside ours
		logs.SetPeerLogPath(strings.TrimSuffix(logPath, ".log") + "-peer.log")
		log.Printf("[debug] %s %s, boot %s, %s/%s, args %q", role, appVersion(), logs.BootID, runtime.GOOS, runtime.GOARCH, os.Args[1:])
	}
	if logWriter != nil && logErr == nil {
		fmt.Fprintf(os.Stderr, "[say] logs: %s\n", logPath)
	} else if logErr != nil {
		fmt.Fprintf(os.Stderr, "[say] log file disabled (%v)\n", logErr)
	}

	appCtx, appCancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer appCancel()
	ui.SetInterrupt(appCancel) // Ctrl+C and the window's close button: no signal needed (Windows has none)

	viewportFeed := ui.NewViewportFeed(appCtx)
	defer viewportFeed.Stop()
	termUpdates := make(chan tcp.TermSize, 4)
	go func() {
		defer close(termUpdates)
		for ts := range viewportFeed.Updates {
			termUpdates <- tcp.TermSize{Cols: ts.Cols, Rows: ts.Rows}
		}
	}()
	var initialTerm *tcp.TermSize
	if viewportFeed.Initial != nil {
		initial := tcp.TermSize{Cols: viewportFeed.Initial.Cols, Rows: viewportFeed.Initial.Rows}
		initialTerm = &initial
	}
	termSync := &tcp.TermSizeSync{
		Local:   termUpdates,
		Initial: initialTerm,
		Current: func() (tcp.TermSize, bool) {
			vs, ok := ui.CurrentViewport()
			return tcp.TermSize{Cols: vs.Cols, Rows: vs.Rows}, ok
		},
		OnPeer: func(cols, rows int) {
			callstate.SetPeerView(cols, rows)
		},
	}

	initialStatus := lang.T(lang.BootServer)
	if opts.Mode == conf.ModeClient {
		initialStatus = lang.T(lang.BootClient)
	}

	udp.Configure(true, true)
	udp.SetMicrophone(!opts.NoMic)
	tcp.SetGhostAlways(opts.Ghost) // every call in ghost mode
	tcp.SetGhostMemory(ghost.For, ghost.SetFor)
	if opts.Ghost {
		// Ghost mode hides who we are: no direct link, no peering in the
		// local network, so the peer never learns our IP address, only
		// our Yggdrasil one.
		opts.NoDirect, opts.NoLAN = true, true
	}
	udp.SetSystemVoice(opts.SysAudio)
	udp.SetVideoShapeHold(opts.VideoHold)
	udp.SetVideoBandRows(opts.VideoBand)
	if err := udp.SetVideoCodec(opts.VideoCodec, opts.VideoQ, opts.VideoQMax); err != nil {
		return err
	}
	// Smooth video in the window: the peer is asked for pixels, not cells;
	// and told when it asks the same of us.
	tcp.SetPixelVideo(opts.VideoCodec != "say" && ui.PixelMode())
	tcp.SetOnPeerPixels(udp.SetPeerPixels)
	if err := gui.SetVideoEffect(opts.VideoFX); err != nil {
		return err
	}
	gui.SetVideoLight(opts.VideoLight)
	gui.SetVideoSharp(opts.VideoSharp)
	gui.SetVideoDelay(callstate.VideoLagSnapshot)
	if err := udp.SetNetSim(opts.NetSim); err != nil {
		return err
	}
	udp.SetVideoHoldDebug(opts.HoldDebug)
	// The settings' switches (netprefs.go), the command line's off over them.
	// They take effect during calls (call_links.go); at rest both are off.
	core.LoadPrefs(core.PrefsPath(os.Args[1:]), opts.NoLAN, opts.NoDirect)
	ui.SetGhostToggle(tcp.CallGhost, core.ToggleCallGhost) // the call's menu turns ghost mode
	ui.SetColorFilter(opts.ColorFilter)
	tcp.SetLocalMonoView(ui.ColorFilterActive())
	ui.SetColorMode(opts.Colors)
	screen.Set(ui.Screen()) // calls are shown in Say's window or terminal (core/screen)
	menu.Set(ui.Menu())     // and the menu (core/menu)
	ui.EnsureRenderer(appCtx)
	if logWriter != nil {
		log.SetOutput(logs.Tap(logWriter)) // DEBUG-TEMP: Tap keeps lines for the peer
	} else {
		log.SetOutput(logs.Tap(io.Discard))
	}
	ui.SetStatusMessage(initialStatus)
	device.WarmTones(tones.Rate) // a call's ring starts at once
	menuSounds := map[string][]int16{}
	for _, s := range tones.MenuSounds {
		menuSounds[s.Name] = s.Make()
	}
	ui.SetMenuSound(func(name string) { // the menus' sounds, over whatever plays
		if pcm := menuSounds[name]; pcm != nil && core.MenuSounds() {
			device.PlayEffect(pcm, tones.Rate)
		}
	})
	defer func() {
		if err != nil {
			ui.ShowHome(false) // the reason, not the menu
			ui.SetStatusMessage(lang.T(lang.Failure) + "\n" + err.Error())
		} else {
			ui.SetStatusMessage("")
		}
	}()

	// The address book: the home screen's, and callers' names. Waiting for
	// calls, the home screen shows at once, while the node comes up (our
	// address on it once it is known; a call made before it is up waits).
	// A call by an address given on the command line goes there first; the
	// home screen comes after it.
	homeSide := &trayApp{App: home.New(opts.ConfigPath, opts.ContactsDir, "", opts.ListenPort)}
	ui.SetHangup(homeSide.Hangup)
	// The window's close button hides it (gui), and so does x on the first
	// column: Say goes on, waiting for calls; a call coming in shows it
	// again. Cmd+Q, Ctrl+C quit; in a terminal (and Plan 9's window) x does.
	quit := appCancel
	if ui.PixelMode() {
		ui.SetShowWindow(gui.ShowWindow)
		if runtime.GOOS != "plan9" {
			quit = gui.HideWindow
		}
	}
	ui.SetHome(homeSide.Root, homeSide.Paste, quit)
	homeSide.initTray(trayPath(os.Args[1:]), appCancel) // Say's icon in the Dock or the tray (tray.go)
	if opts.Mode != conf.ModeClient {
		ui.ShowHome(true)
	}

	transport, err := network.SetupTransport(opts.Transport, conf.Verbose, opts.ConfigPath)
	if err != nil {
		return err
	}
	if addr := strings.TrimSpace(transport.LocalAddr()); addr != "" {
		ui.SetAccentAddresses(addr, "")
		homeSide.SetSelf(addr)
		ui.HomeRefresh()
	}
	defer transport.Close()
	ui.SetStatusMessage(lang.T(lang.JackIn) + "\n" + lang.T(lang.YggMesh))
	if err := transport.WaitReady(appCtx, 30*time.Second); err != nil {
		if errors.Is(err, context.Canceled) {
			return nil
		}
		return err
	}
	localAddr := strings.TrimSpace(transport.LocalAddr())
	ui.SetAccentAddresses(localAddr, "") // the window's colour for us
	if localAddr != "" {
		logs.LogV("[p2p] online %s", network.PrettyAddr(localAddr, opts.ListenPort))
	} else {
		logs.LogV("[p2p] online (%s)", opts.Transport)
	}
	if opts.DialAddr == "" {
		if localAddr != "" {
			hint := formatSayHint(opts.Transport, localAddr, opts.ListenPort)
			ui.SetCopyableStatus(lang.T(lang.NodeOnline)+"\n"+hint+"\n"+lang.T(lang.HandOver), hint)
		}
	}

	// Calls (package core): the media port, the calls taken and made; what
	// this screen shows of them (the status, the ring) is main's.
	calls, err := core.NewCalls(transport, opts.ListenPort, termSync, core.MediaHooks{
		Before: func(peerHost string) {
			ui.SetAccentAddresses(localAddr, peerHost)
			homeSide.Noted(peerHost)
		},
	})
	if err != nil {
		return err
	}
	defer calls.Close()
	if localAddr != "" {
		logs.LogV("[p2p] UDP bound on %s", network.PrettyAddr(localAddr, opts.ListenPort))
	} else if udpAddr := calls.LocalAddr(); udpAddr != nil {
		logs.LogV("[p2p] UDP bound on %s", udpAddr.String())
	}

	homeSide.SetSelf(localAddr)
	// Our card goes to whoever we talk to, and theirs comes to us, into the
	// book (a known address's additions written, an unknown one's card
	// waiting to be confirmed). The chat is only what people write.
	tcp.SetCards(homeSide.Store().MyCard, func(host string, card []byte) {
		homeSide.Store().Received(host, card)
	})
	if opts.FriendName != "" {
		d, ok := homeSide.Lookup(opts.FriendName)
		if !ok {
			return fmt.Errorf("%q is not in the contacts", opts.FriendName)
		}
		if opts.DialAddr == "" {
			opts.DialAddr = d.Addr()
		}
	}

	// Calls are taken and made from the home screen. One by an address on
	// the command line redials while the line drops, until hung up; then
	// the home screen. Its port may be taken (a server of the same
	// machine): it calls out all the same.
	if err := calls.Serve(opts.ListenPort, homeSide.NameOf); err != nil {
		if opts.DialAddr == "" {
			return err
		}
		log.Printf("[p2p] not taking calls: %v", err)
	} else if localAddr != "" {
		log.Printf("[hint] %s", formatSayHint(opts.Transport, localAddr, opts.ListenPort))
	}
	homeSide.SetDial(func(ctx context.Context, d contacts.Device) error {
		// A phone asleep: the relay wakes it, and it is dialled until it
		// is up.
		ring := &ringer{}
		ring.start() // from the first moment of «Вызов» to the answer, or the end
		defer ring.end()
		showDial(core.DialEvent{Step: core.DialCalling, Target: core.PeerAddr(d.Host, d.Port), Attempt: 1})
		woken := homeSide.ToWake(ctx, d.Host)
		if woken {
			go calls.Wake(ctx, homeSide.Store().Snapshot().Self, d.Host)
		}
		return calls.Dial(ctx, d, woken, func(e core.DialEvent) {
			if e.Step == core.DialConnected {
				ring.end() // answered: the call's sound
				return
			}
			showDial(e)
		})
	})
	homeSide.SetRelayDial(transport.DialTCP)
	// Who of the contacts is online: asked now and then (presence.go).
	go homeSide.WatchPresence(appCtx, func(host string, port int) bool {
		return tcp.Probe(host, port, transport.DialTCP, home.PresenceTimeout)
	})
	if opts.DialAddr != "" {
		host, port, err := conf.ParseDialTarget(opts.DialAddr, opts.ListenPort)
		if err != nil {
			return fmt.Errorf("dial target: %w", err)
		}
		homeSide.Place(contacts.Device{Host: host, Port: port}, func(ctx context.Context, d contacts.Device) error {
			var ring tryRing
			defer ring.end()
			return calls.Redial(ctx, d.Host, d.Port, func(e core.DialEvent) {
				ring.on(e.Step)
				showDial(e)
			})
		})
	}

	<-appCtx.Done()
	log.Println("shutting down")
	homeSide.Hangup()
	return nil
}

// initLogSink opens the log file. role ("client" or "server") is part of the
// file name, so a client and a server started from the same binary and
// config do not write into one file.
func initLogSink(configPath, role string, logEnabled bool) (io.Writer, func() error, string, error) {
	if !logEnabled {
		return nil, nil, "", nil
	}
	logPath, err := resolveLogPath(configPath, role, logEnabled)
	if err != nil {
		return nil, nil, "", err
	}
	dir := filepath.Dir(logPath)
	if dir == "" {
		dir = "."
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, nil, "", err
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, nil, logPath, err
	}
	closeFn := func() error {
		return f.Close()
	}
	return f, closeFn, logPath, nil
}

func resolveLogPath(configPath, role string, logEnabled bool) (string, error) {
	if logEnabled {
		exePath, err := os.Executable()
		if err != nil {
			return "", err
		}
		if resolvedExePath, err := filepath.EvalSymlinks(exePath); err == nil && resolvedExePath != "" {
			exePath = resolvedExePath
		}
		name := strings.TrimSpace(filepath.Base(configPath))
		if name == "" || name == "." || name == string(filepath.Separator) {
			name = "say"
		}
		ext := filepath.Ext(name)
		if ext != "" {
			name = strings.TrimSuffix(name, ext)
		}
		if name == "" {
			name = "say"
		}
		return filepath.Join(filepath.Dir(exePath), name+"-"+role+".log"), nil
	}

	dir := filepath.Dir(configPath)
	if dir == "" {
		dir = "."
	}
	return filepath.Join(dir, "say-"+role+".log"), nil
}

func formatSayHint(transport network.TransportKind, addr string, port int) string {
	target := core.PeerAddr(addr, port)
	return fmt.Sprintf("say \"%s\"", target)
}

// ringer plays the ring for the caller: start begins it (once), end stops
// it for good; either may come from another goroutine, end before start.
type ringer struct {
	mu   sync.Mutex
	stop func()
	done bool
}

func (r *ringer) start() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.done && r.stop == nil {
		r.stop = device.PlayTone(tones.Ring(), tones.Rate, true)
	}
}

func (r *ringer) end() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.done = true
	if r.stop != nil {
		r.stop()
		r.stop = nil
	}
}

func appVersion() string {
	v := strings.TrimSpace(version)
	if v == "" {
		v = "dev"
	}
	if bi, ok := debug.ReadBuildInfo(); ok {
		if v == "dev" {
			if ver := strings.TrimSpace(bi.Main.Version); ver != "" && ver != "(devel)" {
				return ver
			}
		}
		if v == "dev" {
			if derived := vcsVersion(bi); derived != "" {
				return derived
			}
		}
	}
	return v
}

func vcsVersion(bi *debug.BuildInfo) string {
	revision := buildInfoSetting(bi, "vcs.revision")
	if revision == "" {
		return ""
	}
	short := revision
	if len(short) > 12 {
		short = short[:12]
	}
	dirty := ""
	if buildInfoSetting(bi, "vcs.modified") == "true" {
		dirty = "+dirty"
	}
	if ts := buildInfoSetting(bi, "vcs.time"); ts != "" {
		if t, err := time.Parse(time.RFC3339, ts); err == nil {
			return fmt.Sprintf("v0.0.0-%s-%s%s", t.UTC().Format("20060102150405"), short, dirty)
		}
	}
	return short + dirty
}

func buildInfoSetting(bi *debug.BuildInfo, key string) string {
	for _, setting := range bi.Settings {
		if setting.Key == key {
			return setting.Value
		}
	}
	return ""
}

func printVersion() {
	fmt.Printf("say %s\n", appVersion())
}

func printDonateInfo() {
	fmt.Println("Donate:")
	fmt.Println(donateMonero)
}

func printSupportInfo() {
	fmt.Println(support)
}

// tryRing is the ring of a call redialled: each try's own, from the ring
// there to whatever comes next.
type tryRing struct {
	mu sync.Mutex
	r  *ringer
}

func (t *tryRing) on(step core.DialStep) {
	t.mu.Lock()
	defer t.mu.Unlock()
	switch {
	case step == core.DialCalling:
		if t.r != nil {
			t.r.end()
		}
		t.r = &ringer{}
	case t.r == nil:
	case step == core.DialRingingThere:
		t.r.start() // it rings there
	default:
		t.r.end()
	}
}

func (t *tryRing) end() { t.on(core.DialLost) }

// showDial shows where a call made is (the status of «Вызов»).
func showDial(e core.DialEvent) {
	t := e.Target
	secs := int(e.Retry.Seconds())
	switch e.Step {
	case core.DialCalling:
		if e.Attempt <= 1 {
			ui.SetStatusMessage(lang.T(lang.Dialing) + "\n" + t + "\n" + lang.T(lang.Punching))
		} else {
			ui.SetStatusMessage(lang.T(lang.Redial) + "\n" + t + "\n" + lang.T(lang.Attempt, e.Attempt))
		}
	case core.DialRingingThere:
		ui.SetStatusMessage(lang.T(lang.Dialing) + "\n" + t + "\n" + lang.T(lang.RingingThere))
	case core.DialConnected:
		ui.SetStatusMessage(lang.T(lang.Uplink) + "\n" + t + "\n" + lang.T(lang.Handshake))
	case core.DialLost:
		ui.SetStatusMessage(lang.T(lang.SignalLost) + "\n" + t + "\n" + lang.T(lang.Rerouting))
	case core.DialBusy:
		ui.SetStatusMessage(lang.T(lang.LineBusy) + "\n" + t + "\n" + lang.T(lang.BusyRetry, secs))
	case core.DialFailed:
		if e.Retry > 0 {
			ui.SetStatusMessage(lang.T(lang.NoCarrier) + "\n" + t + "\n" + e.Err.Error() + "\n" + lang.T(lang.Retry, secs))
		} else {
			ui.SetStatusMessage(lang.T(lang.NoCarrier) + "\n" + t + "\n" + e.Err.Error())
		}
	case core.DialIncompatible:
		ui.SetStatusMessage(e.Err.Error())
	}
}
