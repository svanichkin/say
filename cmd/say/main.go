// Command say is Say's terminal utility: calls drawn in a terminal's
// cells (ANSI), its keys and mouse; anywhere a terminal is: macOS, Linux,
// the BSDs, Windows' console, Plan 9's vt, over SSH. The window is Say
// (cmd/sayapp).
package main

import (
	"fmt"
	"os"

	"github.com/svanichkin/say/app"
	"github.com/svanichkin/say/ui"
	"github.com/svanichkin/saycore/lang"
)

func main() {
	lang.Init(os.Args[1:])
	crashLog := app.KeepCrashes()
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "[say] %v\n", err)
		if fromExplorer {
			app.Alert(lang.T(lang.Stopped, err, crashLog))
		}
		os.Exit(1)
	}
}

func run() error {
	opts, more, err := app.Options()
	if err != nil || !more {
		return err
	}
	if !opts.NoWT && relaunchInTerminal() {
		return nil // Say goes on in a terminal window of its own
	}
	s, err := app.Open(opts, nil)
	if err != nil {
		return err
	}
	defer s.Close()
	ui.StartHome(s.Quit) // x on the first column: Say ends
	return s.Serve()
}
