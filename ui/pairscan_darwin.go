//go:build darwin && !ios && cgo

package ui

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Vision -framework CoreImage -framework Foundation
#import <Vision/Vision.h>
#import <CoreImage/CoreImage.h>

static char *scanPair(unsigned char *pixels, int w, int h) {
 @autoreleasepool {
    NSData *data = [NSData dataWithBytes:pixels length:w*h*4];
    CIImage *image = [CIImage imageWithBitmapData:data bytesPerRow:w*4 size:CGSizeMake(w,h)
                      format:kCIFormatRGBA8 colorSpace:nil];
    VNDetectBarcodesRequest *request = [VNDetectBarcodesRequest new];
    request.symbologies = @[VNBarcodeSymbologyQR];
    VNImageRequestHandler *reader = [[VNImageRequestHandler alloc] initWithCIImage:image
        orientation:kCGImagePropertyOrientationUpMirrored options:@{}];
    if ([reader performRequests:@[request] error:nil]) {
        for (VNBarcodeObservation *code in request.results) {
            NSString *link = code.payloadStringValue;
            if ([link hasPrefix:@"say://pair/"]) return strdup(link.UTF8String);
        }
    }
    return NULL;
 }
}
*/
import "C"

import (
	"slices"
	"unsafe"

	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"
)

func scanPair(w, h int, rgba []byte) string {
	if w <= 0 || h <= 0 || len(rgba) != w*h*4 {
		return ""
	}
	p := C.scanPair((*C.uchar)(&rgba[0]), C.int(w), C.int(h))
	if p == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(p))
	return C.GoString(p)
}

func pairingScannerSelected() bool {
	nav := HomeNavigation()
	return nav.Selected == "scan" && slices.Equal(nav.Path, []string{"settings", "sync", "+"})
}

// Share the classic preview's camera. WatchSelf supplies mirrored RGBA
// before the text renderer reduces the resolution.
func watchPairing(cancel <-chan struct{}, shown func() bool) (poll func() bool, closeScan func()) {
	active := func() bool { return shown() && pairingScannerSelected() }
	if !active() {
		return nil, func() {}
	}
	api.SelfBare(true)
	type frame struct {
		w, h   int
		pixels []byte
	}
	frames := make(chan frame, 1)
	stop := api.WatchSelf(func(w, h int, pixels []byte) {
		select {
		case frames <- frame{w, h, pixels}:
		default:
		}
	})
	poll = func() bool {
		if !active() {
			return false
		}
		select {
		case f := <-frames:
			link := scanPair(f.w, f.h, f.pixels)
			select {
			case <-cancel:
				return false
			default:
			}
			if link != "" && active() && menus.ScannedPair(link) {
				return false
			}
		default:
		}
		return true
	}
	return poll, func() { stop(); api.SelfBare(false) }
}
