//go:build darwin && !ios

package gui

/*
#cgo LDFLAGS: -framework Cocoa
int sayQuitting(void);
void sayCatchQuit(void);
*/
import "C"

// catchQuit tells Quit (the Dock's, the app menu's) from closing the
// window: called once the window runs.
func catchQuit() { C.sayCatchQuit() }

// quitAsked reports whether Quit was chosen (not the close button).
func quitAsked() bool { return C.sayQuitting() != 0 }
