// Command sayapp is Say's window, built as Say (Say.app on macOS, Say.exe
// on Windows, Say under Plan 9's rio): calls drawn in pixels, the tray or
// the Dock, the system's file choosers. The terminal utility is say
// (cmd/say).
package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/svanichkin/say/app"
	"github.com/svanichkin/say/desk"
	"github.com/svanichkin/say/desk/skin"
	"github.com/svanichkin/say/gui"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/tones"
	"github.com/svanichkin/say/ui"
	"github.com/svanichkin/saycore/api"
)

func main() {
	os.Args = dropProcessSerial(os.Args)
	if reopenProfile(app.ConfigPathFromArgs(os.Args[1:])) {
		return
	}
	lang.Init(os.Args[1:])
	crashLog := app.KeepCrashes()
	// The window takes the main thread; Say runs beside it and draws into
	// it (ui).
	ui.SetPixelMode()
	in := gui.SayInput()
	in.Place = app.Beside(os.Args[1:], "-window.json")
	in.Away = skinKept(trayFile()) == skin.System && desk.HasWindow() // its own window is shown instead
	if err := window.run(run, in); err != nil {
		fmt.Fprintf(os.Stderr, "[say] %v\n", err)
		app.Alert(lang.T(lang.Stopped, err, crashLog)) // no console to read it in
		os.Exit(1)
	}
}

func run() error {
	opts, more, err := app.Options()
	if err != nil || !more {
		return err
	}
	if err := gui.SetVideoEffect(opts.VideoFX); err != nil {
		return err
	}
	gui.SetVideoLight(opts.VideoLight)
	gui.SetVideoSharp(opts.VideoSharp)
	gui.SetVideoDelay(api.VideoLag)
	open := app.Open
	if window.embedded {
		open = app.OpenNative
	}
	s, err := open(opts, window.hidden)
	if err != nil {
		return err
	}
	defer s.Close()
	// The window's close button hides it (gui), and so does x on the first
	// column: Say goes on, waiting for calls; a call coming in shows it
	// again. Cmd+Q, Ctrl+C and the tray's Quit end it; on Plan 9 (no tray)
	// x does.
	ui.SetShowWindow(window.show)
	actions := windowActions{tray: runtime.GOOS != "plan9", detach: window.hide, endCall: ui.WindowClosed, quit: s.Quit}
	ui.SetChooseFile(desk.ChooseFile) // the system's file chooser (none here: typed)
	if !window.embedded {
		ui.StartHome(actions.close)
	}
	(&trayApp{}).initTray(trayFile(), s.Quit, tones.Menu) // Say's icon in the Dock or the tray (tray.go)
	publishProfile(opts.ConfigPath)
	return s.Serve()
}

// trayFile keeps the look chosen.
func trayFile() string { return app.Beside(os.Args[1:], "-tray.json") }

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
