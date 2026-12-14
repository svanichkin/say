//go:build darwin && !ios

package gui

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>

// GLFW exposes the content rect. SwiftUI's fullSizeContentView includes
// the title bar, so the shared rectangle on macOS is the outer frame.
static int sayTitleHeight(void) {
    NSWindowStyleMask mask = NSWindowStyleMaskTitled | NSWindowStyleMaskClosable |
        NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable;
    NSRect content = NSMakeRect(0, 0, 800, 600);
    return (int)([NSWindow frameRectForContentRect:content styleMask:mask].size.height - content.size.height);
}

// sayHideApp takes the window off the screen, the app kept running (its
// Dock icon brings it back, as Cmd+H's).
static void sayHideApp(void) {
	dispatch_async(dispatch_get_main_queue(), ^{ [NSApp hide:nil]; });
}

// sayHidden is 1 while the app is hidden (by Say closing its window, by
// Cmd+H, or by anything else), as NSApp's own notifications say.
static volatile int sayHidden;

static void sayWatchHidden(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		NSNotificationCenter *nc = [NSNotificationCenter defaultCenter];
		[nc addObserverForName:NSApplicationDidHideNotification object:nil queue:nil
			usingBlock:^(NSNotification *n) { sayHidden = 1; }];
		[nc addObserverForName:NSApplicationDidUnhideNotification object:nil queue:nil
			usingBlock:^(NSNotification *n) { sayHidden = 0; }];
		sayHidden = [NSApp isHidden] ? 1 : 0;
	});
}

static int sayIsHidden(void) { return sayHidden; }

// sayShowApp brings the window back, in front.
static void sayShowApp(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		[NSApp unhide:nil];
		[NSApp activateIgnoringOtherApps:YES];
	});
}
*/
import "C"

import (
	"sync"
	"sync/atomic"

	"github.com/hajimehoshi/ebiten/v2"
)

var watchHidden sync.Once

// appHidden reports whether the window is off the screen: by itself (the
// system look shows its own), or with the app.
func appHidden() bool {
	watchHidden.Do(func() { C.sayWatchHidden() })
	return C.sayIsHidden() != 0 || !ebiten.IsWindowVisible()
}

// beside: another window of Say's is on the screen (the system look's).
var beside atomic.Bool

// Beside tells whether another window of Say's is on the screen (the system
// look's): closing this one leaves that one there.
func Beside(on bool) { beside.Store(on) }

func hideApp() {
	if beside.Load() {
		TakeAway()
		return
	}
	C.sayHideApp()
}

func showApp() {
	if quitAsked() { // Say is going: its window not brought up on its way out
		return
	}
	ebiten.SetWindowVisible(true)
	C.sayShowApp()
}

// TakeAway takes Say's window off the screen alone: the system look shows its
// own. ShowWindow brings it back.
func TakeAway() { ebiten.SetWindowVisible(false) }

func desktopTitleHeight() int { return int(C.sayTitleHeight()) }
