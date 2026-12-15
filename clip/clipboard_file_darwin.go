//go:build darwin && !ios

package clip

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>

static int sayCopyFile(const char *path) {
	@autoreleasepool {
		NSURL *u = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
		NSPasteboard *pb = [NSPasteboard generalPasteboard];
		[pb clearContents];
		return [pb writeObjects:@[u]] ? 0 : -1;
	}
}

// The text goes on and off the pasteboard as UTF-8 itself: pbcopy and
// pbpaste read it in the locale's encoding, and a window opened from the
// Finder has none (Mac Cyrillic then: braille came out as "в†Ь…").
static int sayCopyText(const char *text) {
	@autoreleasepool {
		NSPasteboard *pb = [NSPasteboard generalPasteboard];
		[pb clearContents];
		return [pb setString:[NSString stringWithUTF8String:text] forType:NSPasteboardTypeString] ? 0 : -1;
	}
}

static char *sayReadText(void) {
	@autoreleasepool {
		NSString *s = [[NSPasteboard generalPasteboard] stringForType:NSPasteboardTypeString];
		return s ? strdup(s.UTF8String) : NULL;
	}
}
*/
import "C"

import (
	"errors"
	"strings"
	"unsafe"
)

// copyFile puts the file on the general pasteboard as its URL (Finder
// pastes the file, Mail and Messages attach it).
func copyFile(path string) error {
	cp := C.CString(path)
	defer C.free(unsafe.Pointer(cp))
	if C.sayCopyFile(cp) != 0 {
		return errors.New("the pasteboard did not take the file")
	}
	return nil
}

func setClipboard(text string) error {
	ct := C.CString(text)
	defer C.free(unsafe.Pointer(ct))
	if C.sayCopyText(ct) != 0 {
		return errors.New("the pasteboard did not take the text")
	}
	return nil
}

// Read returns the clipboard's text ("" when there is none).
func Read() string {
	ct := C.sayReadText()
	if ct == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(ct))
	return strings.TrimRight(C.GoString(ct), "\r\n")
}
