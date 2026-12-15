//go:build ios

// The layer the classic look is shown on (layer_ios.go).
#include <stdint.h>
#import <QuartzCore/QuartzCore.h>
#import <CoreGraphics/CoreGraphics.h>
#import <dispatch/dispatch.h>

extern void goLayerShown(uintptr_t done);

// layerShow lays contents (an IOSurface or a CGImage; NULL: as it is) on
// layer at x, y, w, h points, with no animation, on the main thread; then
// done.
void layerShow(void *layer, void *contents, double x, double y, double w, double h, uintptr_t done) {
	CALayer *l = (CALayer *)layer;
	if (contents) CFRetain(contents);
	dispatch_async(dispatch_get_main_queue(), ^{
		[CATransaction begin];
		[CATransaction setDisableActions:YES];
		if (contents) {
			l.contents = (id)contents;
			CFRelease(contents);
		}
		l.frame = CGRectMake(x, y, w, h);
		[CATransaction commit];
		if (done) goLayerShown(done);
	});
}

// layerImage is w x h opaque BGRA pixels as an image (released by the
// layer holding it).
void *layerImage(void *pix, int w, int h) {
	CGColorSpaceRef cs = CGColorSpaceCreateWithName(kCGColorSpaceDisplayP3); // as the Mac's pictures
	CFDataRef data = CFDataCreate(NULL, pix, (CFIndex)w * h * 4);
	CGDataProviderRef p = CGDataProviderCreateWithCFData(data);
	CGImageRef img = CGImageCreate(w, h, 8, 32, w * 4, cs, kCGBitmapByteOrder32Little | kCGImageAlphaNoneSkipFirst, p, NULL, false, kCGRenderingIntentDefault);
	CGDataProviderRelease(p);
	CFRelease(data);
	CGColorSpaceRelease(cs);
	return (void *)img;
}
void layerRelease(void *c) { if (c) CFRelease(c); }

// layerAt is the layer at address, as the app gave it, kept (layerRelease
// lets it go).
void *layerAt(uintptr_t address) { return [(id)address retain]; }
