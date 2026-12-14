//go:build darwin && !ios

package gui

/*
#cgo LDFLAGS: -framework Cocoa
int sayQuitting(void);
void sayCatchQuit(void);
void sayNativePrepare(void);
void sayNativeRun(void);
void sayNativeStop(void);
*/
import "C"
import "github.com/svanichkin/say/ui"

//export sayNativeQuit
func sayNativeQuit() { ui.Interrupt() }

// NativeLoop services AppKit on the main thread independently of RunGame.
func NativeLoop(run func() error) error {
	keepAwake()
	C.sayNativePrepare()
	done := make(chan error, 1)
	go func() { done <- run(); C.sayNativeStop() }()
	C.sayNativeRun()
	return <-done
}

// catchQuit tells Quit (the Dock's, the app menu's) from closing the
// window: called once the window runs.
func catchQuit() { C.sayCatchQuit() }

// quitAsked reports whether Quit was chosen (not the close button).
func quitAsked() bool { return C.sayQuitting() != 0 }
