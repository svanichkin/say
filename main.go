package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/svanichkin/saycore/api"
	"github.com/svanichkin/saycore/lang"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/svanichkin/say/desk"
	"github.com/svanichkin/say/gui"
	"github.com/svanichkin/say/ui"
	"github.com/svanichkin/saycore/conf"
	"github.com/svanichkin/saycore/dbg"
	"github.com/svanichkin/saycore/device"
	"github.com/svanichkin/saycore/logs"
	"github.com/svanichkin/saycore/tones"
	"golang.org/x/term"
)

var version = "dev"

// pushPart and pushKey: Say's part of the push keys, sealed into an official
// build by cmd/sealpart (part_gen.go, never in git; "": none), for the core.
var pushPart, pushKey string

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
			in := gui.SayInput()
			in.Place = windowPlacePath(os.Args[1:])
			return gui.Run(app, in)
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

	switch {
	case device.IsCameraFile(opts.Camera):
		device.SetCameraFile(opts.Camera) // a clip as the camera
	case opts.Camera != "":
		// gocam opens this device only (Linux; e.g. a v4l2loopback node).
		os.Setenv("GOCAM_DEVICE", opts.Camera)
	}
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

	initialStatus := lang.T(lang.BootServer)
	if opts.Mode == conf.ModeClient {
		initialStatus = lang.T(lang.BootClient)
	}

	// The core (api): the node's key in the configuration, the switches
	// beside it (the command line's off over them), the calls' sound and
	// picture.
	err = api.Configure(&api.Settings{
		Key:         opts.ConfigPath,
		Verbose:     conf.Verbose,
		Version:     appVersion(),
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
		PushKey:     pushKey,
	})
	if err != nil {
		return err
	}
	if err := gui.SetVideoEffect(opts.VideoFX); err != nil {
		return err
	}
	gui.SetVideoLight(opts.VideoLight)
	gui.SetVideoSharp(opts.VideoSharp)
	gui.SetVideoDelay(api.VideoLag)
	ui.SetColorFilter(opts.ColorFilter)
	ui.SetColorMode(opts.Colors)
	api.SetScreen(ui.Screen()) // calls are shown in Say's window or terminal
	ui.EnsureRenderer(appCtx)
	if logWriter != nil {
		log.SetOutput(logs.Tap(logWriter)) // DEBUG-TEMP: Tap keeps lines for the peer
	} else {
		log.SetOutput(logs.Tap(io.Discard))
	}
	ui.SetStatusMessage(initialStatus)
	device.WarmTones(tones.Rate)   // a call's ring starts at once
	ui.SetMenuSound(api.MenuSound) // the menus' sounds, over whatever plays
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
	if err := api.StartMenu(); err != nil { // the menu through api, its calls made as a phone's: the tray's (desk), the window's
		return err
	}
	homeSide := &trayApp{}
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
	ui.SetChooseFile(desk.ChooseFile)                                  // the window's files chosen as the tray's (none here, or a terminal: typed)
	ui.StartHome(quit)                                                 // the menu in the window, the first of its views: the one in use
	homeSide.initTray(trayPath(os.Args[1:]), appCancel, api.MenuSound) // Say's icon in the Dock or the tray (tray.go)
	if opts.Mode != conf.ModeClient {
		ui.ShowHome(true)
	}

	// The node (its address on the home screen at once), the menu on it:
	// our card to whoever we talk to, the relay, who is online (api).
	if err := api.Start(); err != nil {
		return err
	}
	defer api.Stop()
	if addr := strings.TrimSpace(api.Address()); addr != "" {
		api.SetAddresses(addr, "")
	}
	ui.SetStatusMessage(lang.T(lang.JackIn) + "\n" + lang.T(lang.YggMesh))
	if err := api.WaitOnline(appCtx, 30*time.Second); err != nil {
		if errors.Is(err, context.Canceled) {
			return nil
		}
		return err
	}
	localAddr := strings.TrimSpace(api.Address())
	api.SetAddresses(localAddr, "")
	logs.LogV("[p2p] online %s", api.PeerAddr(localAddr, opts.ListenPort))
	if opts.DialAddr == "" {
		if localAddr != "" {
			hint := formatSayHint(localAddr, opts.ListenPort)
			ui.SetCopyableStatus(lang.T(lang.NodeOnline)+"\n"+hint+"\n"+lang.T(lang.HandOver), hint)
		}
	}

	if opts.FriendName != "" {
		addr, err := api.LookupName(opts.FriendName)
		if err != nil {
			return err
		}
		if opts.DialAddr == "" {
			opts.DialAddr = addr
		}
	}

	// Calls (package core, through api as a phone's): the media port, the
	// calls taken and made; a call coming in rings in this window or
	// terminal (windowCalls). Calls are taken and made from the home screen.
	// One by an address on the command line redials while the line drops,
	// until hung up; then the home screen. Its port may be taken (a server
	// of the same machine): it calls out all the same.
	if err := api.ListenOn(&windowCalls{self: localAddr}, opts.ListenPort); err != nil {
		if !errors.Is(err, api.ErrCallsOutOnly) || opts.DialAddr == "" {
			return err
		}
		log.Printf("[p2p] %v", err)
	} else if localAddr != "" {
		log.Printf("[hint] %s", formatSayHint(localAddr, opts.ListenPort))
	}
	if opts.DialAddr != "" {
		host, port, err := conf.ParseDialTarget(opts.DialAddr, opts.ListenPort)
		if err != nil {
			return fmt.Errorf("dial target: %w", err)
		}
		if err := api.Redial(host, port); err != nil {
			return err
		}
	}

	<-appCtx.Done()
	log.Println("shutting down")
	api.HangUp()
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

func formatSayHint(addr string, port int) string {
	target := api.PeerAddr(addr, port)
	return fmt.Sprintf("say \"%s\"", target)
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
