//go:build darwin && !ios

package device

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
*/
import "C"

import (
	"errors"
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
