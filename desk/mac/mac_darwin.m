//go:build darwin && !ios

// The desk's macOS: Say's icon in the menu bar, a panel under it showing a
// picture Go draws (the classic skin) or a column of rows AppKit draws
// from what Go gives (the system skin), the Dock icon only while the window is on the
// screen. All of it on the main queue; what the user does goes to Go
// (deskIconClick, deskMouse, deskRow, deskKey, deskField, deskPaste,
// deskOutside).

#import <Cocoa/Cocoa.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#import <QuartzCore/QuartzCore.h>
#include "_cgo_export.h"

static NSStatusItem *deskItem;
static NSImage *deskIcon;
static BOOL deskTrayOn;
static BOOL deskWatching;

// deskPolicy: in the Dock always, or, in the tray, only while the window is
// on the screen (the app not hidden).
static void deskPolicy(void) {
	NSApplicationActivationPolicy p = NSApplicationActivationPolicyRegular;
	if (deskTrayOn && [NSApp isHidden]) {
		p = NSApplicationActivationPolicyAccessory;
	}
	if (NSApp.activationPolicy != p) {
		[NSApp setActivationPolicy:p];
	}
}

static void deskWatch(void) {
	if (deskWatching) {
		return;
	}
	deskWatching = YES;
	NSNotificationCenter *nc = [NSNotificationCenter defaultCenter];
	[nc addObserverForName:NSApplicationDidHideNotification object:nil queue:nil
		usingBlock:^(NSNotification *n) { deskPolicy(); }];
	[nc addObserverForName:NSApplicationDidUnhideNotification object:nil queue:nil
		usingBlock:^(NSNotification *n) { deskPolicy(); }];
}

// ---- the panel (the classic skin) ----

@interface DeskPanel : NSPanel
@end

@implementation DeskPanel
- (BOOL)canBecomeKeyWindow { return YES; }
- (BOOL)canBecomeMainWindow { return NO; }
@end

@interface DeskView : NSView
@property double scale; // device pixels a point
@end

static DeskPanel *deskPanel;
static DeskView *deskView;
static id deskGlobal, deskLocal; // the clicks outside watched while it is shown

// deskPixel is a point in the view as the picture's pixel (top left first).
static void deskPixel(DeskView *v, NSEvent *e, int *x, int *y) {
	NSPoint p = [v convertPoint:e.locationInWindow fromView:nil];
	*x = (int)(p.x * v.scale);
	*y = (int)((v.bounds.size.height - p.y) * v.scale);
}

static void deskKeyEvent(NSEvent *e);

@implementation DeskView
- (BOOL)acceptsFirstResponder { return YES; }
- (BOOL)acceptsFirstMouse:(NSEvent *)e { return YES; }
- (BOOL)isFlipped { return NO; }
- (void)updateTrackingAreas {
	for (NSTrackingArea *a in self.trackingAreas) {
		[self removeTrackingArea:a];
	}
	[self addTrackingArea:[[NSTrackingArea alloc] initWithRect:self.bounds
		options:NSTrackingMouseMoved | NSTrackingMouseEnteredAndExited | NSTrackingActiveAlways | NSTrackingInVisibleRect
		owner:self userInfo:nil]];
	[super updateTrackingAreas];
}
- (void)mouseMoved:(NSEvent *)e {
	int x, y;
	deskPixel(self, e, &x, &y);
	deskMouse(0, x, y, 0);
}
- (void)mouseDown:(NSEvent *)e {
	int x, y;
	deskPixel(self, e, &x, &y);
	deskMouse(1, x, y, 0);
}
- (void)rightMouseDown:(NSEvent *)e {
	int x, y;
	deskPixel(self, e, &x, &y);
	deskMouse(2, x, y, 0);
}
- (void)scrollWheel:(NSEvent *)e {
	int x, y;
	deskPixel(self, e, &x, &y);
	double d = e.scrollingDeltaY;
	if (!e.hasPreciseScrollingDeltas) {
		d *= 10;
	}
	deskMouse(3, x, y, (int)d);
}
- (void)keyDown:(NSEvent *)e {
	deskKeyEvent(e);
}
@end

// deskKeyEvent hands a key to Go: Cmd+V pasted, Cmd+W as Esc.
static void deskKeyEvent(NSEvent *e) {
	NSEventModifierFlags m = e.modifierFlags & NSEventModifierFlagDeviceIndependentFlagsMask;
	if ((m & NSEventModifierFlagCommand) != 0) {
		NSString *c = e.charactersIgnoringModifiers.lowercaseString;
		if ([c isEqualToString:@"v"]) {
			NSString *s = [[NSPasteboard generalPasteboard] stringForType:NSPasteboardTypeString];
			if (s.length > 0) {
				deskPaste((char *)s.UTF8String);
			}
		} else if ([c isEqualToString:@"w"]) {
			deskKey(53, ""); // closes, as Esc
		}
		return;
	}
	NSString *s = e.characters ?: @"";
	deskKey((int)e.keyCode, (char *)s.UTF8String);
}

static void deskUnwatch(void) {
	if (deskGlobal != nil) {
		[NSEvent removeMonitor:deskGlobal];
		deskGlobal = nil;
	}
	if (deskLocal != nil) {
		[NSEvent removeMonitor:deskLocal];
		deskLocal = nil;
	}
}

// deskPlace puts the panel's top middle under the icon, inside the screen.
static void deskPlace(NSSize size) {
	NSRect r = NSZeroRect;
	NSScreen *screen = [NSScreen mainScreen];
	if (deskItem.button.window != nil) {
		r = [deskItem.button.window convertRectToScreen:[deskItem.button convertRect:deskItem.button.bounds toView:nil]];
		screen = deskItem.button.window.screen ?: screen;
	}
	NSRect vis = screen.visibleFrame;
	CGFloat x = NSMidX(r) - size.width / 2, top = NSMinY(r) > 0 ? NSMinY(r) : NSMaxY(vis);
	x = MAX(NSMinX(vis), MIN(x, NSMaxX(vis) - size.width));
	[deskPanel setFrame:NSMakeRect(x, top - size.height, size.width, size.height) display:NO];
}

static void deskEnsurePanel(void) {
	if (deskPanel != nil) {
		return;
	}
	deskPanel = [[DeskPanel alloc] initWithContentRect:NSMakeRect(0, 0, 10, 10)
		styleMask:NSWindowStyleMaskBorderless | NSWindowStyleMaskNonactivatingPanel
		backing:NSBackingStoreBuffered defer:NO];
	deskPanel.opaque = NO;
	deskPanel.backgroundColor = [NSColor clearColor];
	deskPanel.hasShadow = NO;
	deskPanel.level = NSPopUpMenuWindowLevel;
	deskPanel.hidesOnDeactivate = NO;
	deskPanel.canHide = NO; // shown while the app is hidden (its window closed), it does not bring the app back, its window and its Dock icon with it
	deskPanel.releasedWhenClosed = NO;
	deskPanel.acceptsMouseMovedEvents = YES;
	deskPanel.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces | NSWindowCollectionBehaviorFullScreenAuxiliary;
}

// deskPresent shows the panel with content at size (points): under the
// icon afresh when place or not shown, else its top middle kept; the
// clicks outside watched while it is shown.
static void deskPresent(NSView *content, NSSize size, int place, BOOL shadow) {
	if (deskPanel.contentView != content) {
		deskPanel.contentView = content;
	}
	deskPanel.hasShadow = shadow;
	BOOL shown = deskPanel.visible;
	if (!shown || place || !NSEqualSizes(deskPanel.frame.size, size)) {
		if (shown && !place) {
			NSRect f = deskPanel.frame;
			[deskPanel setFrame:NSMakeRect(NSMidX(f) - size.width / 2, NSMaxY(f) - size.height, size.width, size.height) display:YES];
		} else {
			deskPlace(size);
		}
		if (shadow) {
			[deskPanel invalidateShadow];
		}
	}
	if (!shown) {
		[deskPanel makeKeyAndOrderFront:nil];
		[deskPanel makeFirstResponder:content];
		deskUnwatch();
		deskGlobal = [NSEvent addGlobalMonitorForEventsMatchingMask:NSEventMaskLeftMouseDown | NSEventMaskRightMouseDown
			handler:^(NSEvent *e) { deskOutside(); }];
		deskLocal = [NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskLeftMouseDown | NSEventMaskRightMouseDown
			handler:^NSEvent *(NSEvent *e) {
				if (e.window != deskPanel && e.window != deskItem.button.window) {
					deskOutside();
				}
				return e;
			}];
	}
}

void deskPanelShow(const void *pix, int w, int h, double scale, int place) {
	NSData *data = [NSData dataWithBytes:pix length:(NSUInteger)w * h * 4];
	dispatch_async(dispatch_get_main_queue(), ^{
		deskEnsurePanel();
		if (deskView == nil) {
			deskView = [[DeskView alloc] initWithFrame:NSMakeRect(0, 0, 10, 10)];
			deskView.wantsLayer = YES;
			deskView.layer.contentsGravity = kCAGravityResize;
		}
		CGDataProviderRef dp = CGDataProviderCreateWithCFData((__bridge CFDataRef)data);
		CGColorSpaceRef cs = CGColorSpaceCreateDeviceRGB();
		CGImageRef img = CGImageCreate(w, h, 8, 32, w * 4, cs,
			kCGBitmapByteOrderDefault | kCGImageAlphaPremultipliedLast, dp, NULL, false, kCGRenderingIntentDefault);
		CGColorSpaceRelease(cs);
		CGDataProviderRelease(dp);
		deskView.scale = scale;
		[CATransaction begin];
		[CATransaction setDisableActions:YES];
		deskView.layer.contents = (__bridge id)img;
		deskView.layer.contentsScale = scale;
		[CATransaction commit];
		CGImageRelease(img);
		deskPresent(deskView, NSMakeSize(w / scale, h / scale), place, NO);
	});
}

void deskPanelHide(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		deskUnwatch();
		[deskPanel orderOut:nil];
	});
}

// ---- the icon ----

static CGFloat deskRoom(void);

@interface DeskTarget : NSObject
@end

static DeskTarget *deskTarget;

@implementation DeskTarget
- (void)clicked:(id)sender {
	double scale = deskItem.button.window.backingScaleFactor;
	if (scale <= 0) {
		scale = [NSScreen mainScreen].backingScaleFactor;
	}
	deskIconClick(scale, deskRoom());
}
@end

void deskSetIcon(const void *png, int n) {
	NSData *data = [NSData dataWithBytes:png length:n];
	dispatch_async(dispatch_get_main_queue(), ^{
		NSImage *image = [[NSImage alloc] initWithData:data];
		if (image != nil) {
			image.size = NSMakeSize(18, 18);
			image.template = YES;
			deskIcon = image;
			if (deskItem != nil) {
				deskItem.button.image = image;
				deskItem.button.title = @"";
			}
		}
	});
}

void deskTray(int on) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (deskTarget == nil) {
			deskTarget = [[DeskTarget alloc] init];
		}
		deskTrayOn = on != 0;
		if (!on) {
			deskUnwatch();
			[deskPanel orderOut:nil];
			if (deskItem != nil) {
				[[NSStatusBar systemStatusBar] removeStatusItem:deskItem];
				deskItem = nil;
			}
			deskPolicy();
			return;
		}
		deskWatch();
		deskPolicy();
		if (deskItem == nil) {
			deskItem = [[NSStatusBar systemStatusBar] statusItemWithLength:NSVariableStatusItemLength];
			if (deskIcon != nil) {
				deskItem.button.image = deskIcon;
			} else {
				deskItem.button.title = @"Say";
			}
			deskItem.button.target = deskTarget;
			deskItem.button.action = @selector(clicked:);
			[deskItem.button sendActionOn:NSEventMaskLeftMouseDown | NSEventMaskRightMouseDown];
		}
	});
}

// ---- the system skin's column: rows AppKit draws ----
//
// Go gives {"rows": [{"t": text, "m": mark, "mc": its colour ("green",
// "red"), "c": the text's colour ("red", "green", "orange": x), "on": can be chosen,
// "f": a field ("v" its value, "ph" its placeholder; not highlighted: its
// focus shows), "g": gone this moment (blinking), "l": a line above it,
// "ctr": centred, "av": a person's picture (PNG, base64; "ak" names it),
// "in": their initials without one, "pic": the row is that picture alone,
// a circle as wide as the column}, ...], "cur": the chosen row}.

static const CGFloat deskRowH = 22, deskLineH = 11, deskPadV = 5, deskPadH = 5, deskMarkW = 22, deskAvatarH = 18, deskAvatarW = 29; // the avatar: by the golden ratio
static const CGFloat deskPicPad = 12; // round a picture row's circle, each side

// deskRowHeight is row d's height in a column width wide: a picture's, its
// circle (the row's width less deskPicPad each side) and deskPicPad above
// and below.
static CGFloat deskRowHeight(NSDictionary *d, CGFloat width) {
	return [d[@"pic"] boolValue] ? MAX(deskRowH, width - 2 * deskPadH) : deskRowH;
}

// deskPhoto is a row's picture, made once for its key.
static NSImage *deskPhoto(NSDictionary *d) {
	static NSCache *kept;
	if (kept == nil) {
		kept = [NSCache new];
		kept.countLimit = 256;
	}
	NSString *key = d[@"ak"];
	NSImage *img = key ? [kept objectForKey:key] : nil;
	if (img == nil && key != nil) {
		NSData *png = [[NSData alloc] initWithBase64EncodedString:d[@"av"] options:0];
		img = png ? [[NSImage alloc] initWithData:png] : nil;
		if (img != nil) {
			[kept setObject:img forKey:key];
		}
	}
	return img;
}

// deskAvatarAt draws a row's person at x in r, its corners round: their
// picture, or their initials on grey.
static void deskPortrait(NSDictionary *d, NSRect a, CGFloat radius, CGFloat size);

static void deskAvatarAt(NSDictionary *d, NSRect r, CGFloat x) {
	deskPortrait(d, NSMakeRect(x, NSMidY(r) - deskAvatarH / 2, deskAvatarW, deskAvatarH), deskAvatarH / 4, 11);
}

// deskPortrait draws a person in a, its corners radius round: their
// picture, or their initials (size points) on grey.
static void deskPortrait(NSDictionary *d, NSRect a, CGFloat radius, CGFloat size) {
	NSBezierPath *circle = [NSBezierPath bezierPathWithRoundedRect:a xRadius:radius yRadius:radius];
	NSImage *img = deskPhoto(d);
	[NSGraphicsContext saveGraphicsState];
	[circle addClip];
	if (img != nil) {
		[img drawInRect:a fromRect:NSZeroRect operation:NSCompositingOperationSourceOver fraction:1 respectFlipped:YES hints:nil];
	} else {
		[[NSColor systemGrayColor] setFill];
		[circle fill];
		NSString *in = d[@"in"];
		NSDictionary *at = @{NSFontAttributeName: [NSFont systemFontOfSize:size weight:NSFontWeightSemibold],
			NSForegroundColorAttributeName: [NSColor whiteColor]};
		NSSize s = [in sizeWithAttributes:at];
		[in drawAtPoint:NSMakePoint(NSMidX(a) - s.width / 2, NSMidY(a) - s.height / 2) withAttributes:at];
	}
	[NSGraphicsContext restoreGraphicsState];
}

// DeskFieldEditor types in a field as the classic menu's do: a block for
// the cursor, blinking (the system's own blink), as wide as a digit.
@interface DeskFieldEditor : NSTextView
@end

@implementation DeskFieldEditor
- (void)drawInsertionPointInRect:(NSRect)r color:(NSColor *)c turnedOn:(BOOL)on {
	r.size.width = ceil([@"0" sizeWithAttributes:@{NSFontAttributeName: self.font ?: [NSFont menuFontOfSize:0]}].width);
	if (on) {
		[c set];
		NSRectFill(r);
	} else {
		[self setNeedsDisplayInRect:r avoidAdditionalLayout:YES];
	}
}

// What the block covered is drawn again when it goes (wider than a bar).
- (void)setNeedsDisplayInRect:(NSRect)r avoidAdditionalLayout:(BOOL)flag {
	r.size.width += 12;
	[super setNeedsDisplayInRect:r avoidAdditionalLayout:flag];
}
@end

// DeskFieldCell gives its field the block's editor.
@interface DeskFieldCell : NSTextFieldCell
@end

@implementation DeskFieldCell
- (NSTextView *)fieldEditorForView:(NSView *)v {
	static DeskFieldEditor *ed;
	if (ed == nil) {
		ed = [[DeskFieldEditor alloc] initWithFrame:NSZeroRect];
		ed.fieldEditor = YES;
	}
	return ed;
}
@end

// DeskField is a field bare as a row's text: no border, no background, no
// focus ring (the row's plate shows it chosen).
@interface DeskField : NSTextField
@end

@implementation DeskField
+ (Class)cellClass { return [DeskFieldCell class]; }
@end

@interface DeskList : NSView <NSTextFieldDelegate>
@property(strong) NSArray *rows;
@property NSInteger cur;
@property(strong) NSMutableDictionary<NSNumber *, NSTextField *> *fields;
@property NSInteger told;  // the field whose value went to Go last (-1: none), not told twice
@property NSInteger first; // its first row's place in the column (the part under the line: after the rest)
@property CGFloat padTop, padBottom;
@end

static NSVisualEffectView *deskListBack; // the panel's content: the menu's material
static NSScrollView *deskScroll;         // the rows above the line, scrolled when they do not fit
static DeskList *deskList;               // they
static DeskList *deskListNav;            // the rows under the line (+, −, <, x): always seen
static NSInteger deskListCur = -1;       // the row chosen last shown
static NSView *deskVideo;                // our video over the rows (ghost mode's Appearance)

static NSColor *deskColour(NSString *name, NSColor *def) {
	if ([name isEqualToString:@"red"]) {
		return [NSColor systemRedColor];
	}
	if ([name isEqualToString:@"orange"]) {
		return [NSColor systemOrangeColor];
	}
	if ([name isEqualToString:@"green"]) {
		return [NSColor systemGreenColor];
	}
	if ([name isEqualToString:@"grey"]) {
		return [NSColor tertiaryLabelColor];
	}
	return def;
}

static NSFont *deskFont(void) { return [NSFont menuFontOfSize:0]; }

@implementation DeskList
- (BOOL)isFlipped { return YES; }
- (BOOL)acceptsFirstResponder { return YES; }
- (BOOL)acceptsFirstMouse:(NSEvent *)e { return YES; }

// rowRect is row i's place.
- (NSRect)rowRect:(NSInteger)i {
	CGFloat y = self.padTop;
	for (NSInteger k = 0; k < (NSInteger)self.rows.count; k++) {
		if ([self.rows[k][@"l"] boolValue]) {
			y += deskLineH;
		}
		CGFloat h = deskRowHeight(self.rows[k], self.bounds.size.width);
		if (k == i) {
			return NSMakeRect(deskPadH, y, self.bounds.size.width - 2 * deskPadH, h);
		}
		y += h;
	}
	return NSZeroRect;
}

- (NSInteger)rowAt:(NSPoint)p {
	for (NSInteger k = 0; k < (NSInteger)self.rows.count; k++) {
		if (NSPointInRect(p, [self rowRect:k])) {
			return k;
		}
	}
	return -1;
}

- (void)drawRect:(NSRect)dirty {
	NSFont *font = deskFont();
	for (NSInteger k = 0; k < (NSInteger)self.rows.count; k++) {
		NSDictionary *d = self.rows[k];
		NSRect r = [self rowRect:k];
		if ([d[@"l"] boolValue]) {
			[[NSColor separatorColor] setFill];
			NSRectFill(NSMakeRect(r.origin.x + 4, r.origin.y - deskLineH / 2 - 0.5, r.size.width - 8, 1));
		}
		BOOL on = [d[@"on"] boolValue], chosen = k == self.cur; // a field too: its plate as the others'
		if (chosen) {
			[[NSColor selectedContentBackgroundColor] setFill];
			[[NSBezierPath bezierPathWithRoundedRect:r xRadius:4 yRadius:4] fill];
		}
		if ([d[@"g"] boolValue] || [d[@"f"] boolValue]) {
			continue; // blinking: gone; a field: its own view
		}
		if ([d[@"pic"] boolValue]) { // the picture alone, a circle in the middle
			CGFloat side = r.size.width - 2 * deskPicPad;
			deskPortrait(d, NSMakeRect(NSMidX(r) - side / 2, NSMidY(r) - side / 2, side, side), side / 2, round(side * 0.35));
			continue;
		}
		NSColor *text = on ? [NSColor labelColor] : [NSColor tertiaryLabelColor];
		text = deskColour(d[@"c"], text);
		if (chosen) {
			text = [NSColor alternateSelectedControlTextColor];
		}
		NSDictionary *at = @{NSFontAttributeName: font, NSForegroundColorAttributeName: text};
		CGFloat ty = r.origin.y + (deskRowH - font.ascender + font.descender) / 2;
		NSString *mark = d[@"m"];
		if (mark.length > 0) {
			NSColor *mc = chosen ? text : deskColour(d[@"mc"], text);
			[mark drawAtPoint:NSMakePoint(r.origin.x + 6, ty) withAttributes:@{NSFontAttributeName: font, NSForegroundColorAttributeName: mc}];
		}
		CGFloat tx = r.origin.x + deskMarkW;
		if (d[@"ak"] != nil || d[@"in"] != nil) { // at the row's right
			deskAvatarAt(d, r, NSMaxX(r) - 6 - deskAvatarW);
		}
		if ([d[@"ar"] boolValue]) { // it opens further: a chevron at the right
			NSImage *sym = [[NSImage imageWithSystemSymbolName:@"chevron.right" accessibilityDescription:nil]
				imageWithSymbolConfiguration:[NSImageSymbolConfiguration configurationWithPointSize:11 weight:NSFontWeightSemibold]];
			NSColor *cc = chosen ? text : [NSColor secondaryLabelColor];
			NSImage *tinted = [NSImage imageWithSize:sym.size flipped:NO drawingHandler:^BOOL(NSRect rect) {
				[sym drawInRect:rect];
				[cc set];
				NSRectFillUsingOperation(rect, NSCompositingOperationSourceAtop);
				return YES;
			}];
			NSRect ir = NSMakeRect(NSMaxX(r) - 8 - sym.size.width, NSMidY(r) - sym.size.height / 2, sym.size.width, sym.size.height);
			[tinted drawInRect:ir fromRect:NSZeroRect operation:NSCompositingOperationSourceOver fraction:1 respectFlipped:YES hints:nil];
		}
		NSString *ic = d[@"ic"];
		if (ic.length > 0) { // a call's icon at the row's right, the text's colour
			NSString *name = [ic isEqualToString:@"ghost"] ? @"eye.trianglebadge.exclamationmark.fill" : [ic isEqualToString:@"video"] ? @"video.fill" : [ic isEqualToString:@"copy"] ? @"doc.on.doc" : [ic isEqualToString:@"trash"] ? @"trash" : [ic isEqualToString:@"share"] ? @"square.and.arrow.up" : @"phone.fill";
			NSImage *sym = [[NSImage imageWithSystemSymbolName:name accessibilityDescription:nil]
				imageWithSymbolConfiguration:[NSImageSymbolConfiguration configurationWithPointSize:13 weight:NSFontWeightRegular]];
			NSImage *tinted = [NSImage imageWithSize:sym.size flipped:NO drawingHandler:^BOOL(NSRect rect) {
				[sym drawInRect:rect];
				[text set];
				NSRectFillUsingOperation(rect, NSCompositingOperationSourceAtop);
				return YES;
			}];
			CGFloat ix = [d[@"ctr"] boolValue] ? NSMidX(r) - sym.size.width / 2 : NSMaxX(r) - 8 - sym.size.width; // the delete's in the middle
			NSRect ir = NSMakeRect(ix, NSMidY(r) - sym.size.height / 2, sym.size.width, sym.size.height);
			[tinted drawInRect:ir fromRect:NSZeroRect operation:NSCompositingOperationSourceOver fraction:1 respectFlipped:YES hints:nil];
		}
		if ([d[@"ctr"] boolValue]) { // +, −, <, x: in the middle
			tx = NSMidX(r) - [(NSString *)d[@"t"] sizeWithAttributes:at].width / 2;
		}
		[(NSString *)d[@"t"] drawAtPoint:NSMakePoint(tx, ty) withAttributes:at];
	}
}

// layoutFields puts a text field on each field row (kept by its row) and
// gives the chosen one the keys.
- (void)layoutFields {
	if (self.fields == nil) {
		self.fields = [NSMutableDictionary dictionary];
	}
	NSMutableSet *keep = [NSMutableSet set];
	for (NSInteger k = 0; k < (NSInteger)self.rows.count; k++) {
		NSDictionary *d = self.rows[k];
		if (![d[@"f"] boolValue]) {
			continue;
		}
		[keep addObject:@(k)];
		NSTextField *f = self.fields[@(k)];
		if (f == nil) {
			f = [DeskField textFieldWithString:@""];
			f.delegate = self;
			f.tag = self.first + k;
			f.bordered = NO;
			f.bezeled = NO;
			f.drawsBackground = NO;
			f.focusRingType = NSFocusRingTypeNone;
			f.font = deskFont();
			self.fields[@(k)] = f;
			[self addSubview:f];
		}
		NSRect row = [self rowRect:k];
		CGFloat fh = ceil(deskFont().ascender - deskFont().descender) + 2;
		f.frame = NSMakeRect(row.origin.x + deskMarkW - 2, NSMidY(row) - fh / 2, row.size.width - deskMarkW - 4, fh); // where a row's text is
		NSColor *tc = k == self.cur ? [NSColor alternateSelectedControlTextColor] : [NSColor labelColor];
		f.textColor = tc;
		if (f.currentEditor != nil) {
			((NSTextView *)f.currentEditor).insertionPointColor = tc;
		}
		f.placeholderString = d[@"ph"];
		f.hidden = [d[@"g"] boolValue];
		if (f.currentEditor == nil) { // not while typed in
			f.stringValue = d[@"v"] ?: @"";
		}
	}
	for (NSNumber *k in self.fields.allKeys) {
		if (![keep containsObject:k]) {
			[self.fields[k] removeFromSuperview];
			[self.fields removeObjectForKey:k];
		}
	}
	NSTextField *want = self.fields[@(self.cur)];
	NSResponder *fr = self.window.firstResponder;
	BOOL inField = [fr isKindOfClass:[NSTextView class]] &&
		[self.fields.allValues containsObject:(id)[(NSTextView *)fr delegate]]; // one of its own typed in
	if (want != nil && want.currentEditor == nil) {
		self.told = -1;
		[self.window makeFirstResponder:want];
		NSTextView *ed = (NSTextView *)want.currentEditor; // the cursor at the end, nothing selected
		ed.selectedRange = NSMakeRange(ed.string.length, 0);
		ed.insertionPointColor = want.textColor;
	} else if (want == nil && inField) {
		[self.window makeFirstResponder:self]; // ends the typing: told
	}
}

- (void)tell:(NSTextField *)f done:(BOOL)done {
	if (self.told == f.tag && !done) {
		return;
	}
	self.told = f.tag;
	deskField((int)f.tag, (char *)f.stringValue.UTF8String, done ? 1 : 0);
}

- (BOOL)control:(NSControl *)c textView:(NSTextView *)tv doCommandBySelector:(SEL)sel {
	NSTextField *f = (NSTextField *)c;
	if (sel == @selector(insertNewline:)) {
		[self tell:f done:YES];
		return YES;
	}
	if (sel == @selector(moveUp:) || sel == @selector(moveDown:) || sel == @selector(insertTab:)) {
		[self tell:f done:NO];
		deskKey(sel == @selector(moveUp:) ? 126 : 125, "");
		return YES;
	}
	if (sel == @selector(cancelOperation:)) {
		self.told = f.tag; // left as it was
		deskKey(53, "");
		return YES;
	}
	return NO;
}

- (void)controlTextDidEndEditing:(NSNotification *)n {
	[self tell:n.object done:NO];
}

- (void)updateTrackingAreas {
	for (NSTrackingArea *a in self.trackingAreas) {
		[self removeTrackingArea:a];
	}
	[self addTrackingArea:[[NSTrackingArea alloc] initWithRect:self.bounds
		options:NSTrackingMouseMoved | NSTrackingActiveAlways | NSTrackingInVisibleRect
		owner:self userInfo:nil]];
	[super updateTrackingAreas];
}
- (void)mouseMoved:(NSEvent *)e {
	NSInteger i = [self rowAt:[self convertPoint:e.locationInWindow fromView:nil]];
	if (i >= 0 && i != self.cur) {
		deskRow(0, (int)(self.first + i));
	}
}
- (void)mouseDown:(NSEvent *)e {
	NSInteger i = [self rowAt:[self convertPoint:e.locationInWindow fromView:nil]];
	if (i >= 0) {
		deskRow(1, (int)(self.first + i));
	}
}
- (void)rightMouseDown:(NSEvent *)e {
	deskRow(2, -1);
}
- (void)scrollWheel:(NSEvent *)e {
	if (self.enclosingScrollView != nil) {
		[self.enclosingScrollView scrollWheel:e]; // the rows scrolled, as a list's
	}
}
- (void)keyDown:(NSEvent *)e {
	deskKeyEvent(e);
}
@end

// deskListHeight is the height rows take (padTop and padBottom round
// them), and its width the widest text, a field's room (wide at least:
// a picture's row as tall as the column is wide).
static NSSize deskListSize(NSArray *rows, CGFloat pad, CGFloat wide) {
	NSFont *font = deskFont();
	CGFloat w = MAX(180, wide), h = pad;
	for (NSDictionary *d in rows) {
		CGFloat tw = [(NSString *)d[@"t"] sizeWithAttributes:@{NSFontAttributeName: font}].width;
		if ([d[@"f"] boolValue]) {
			tw = MAX(tw, 200);
		}
		if (d[@"ak"] != nil || d[@"in"] != nil) {
			tw += deskAvatarW + 6;
		}
		if ([(NSString *)d[@"ic"] length] > 0 || [d[@"ar"] boolValue]) {
			tw += 24;
		}
		w = MAX(w, ceil(tw) + deskMarkW + 2 * deskPadH + 16);
	}
	for (NSDictionary *d in rows) {
		h += deskRowHeight(d, w) + ([d[@"l"] boolValue] ? deskLineH : 0);
	}
	return NSMakeSize(w, h);
}

// deskRounded is a mask of corners radius r round, stretched between them.
static NSImage *deskRounded(CGFloat r) {
	CGFloat e = 2 * r + 1;
	NSImage *m = [NSImage imageWithSize:NSMakeSize(e, e) flipped:NO drawingHandler:^BOOL(NSRect rect) {
		[[NSColor blackColor] setFill];
		[[NSBezierPath bezierPathWithRoundedRect:rect xRadius:r yRadius:r] fill];
		return YES;
	}];
	m.capInsets = NSEdgeInsetsMake(r, r, r, r);
	m.resizingMode = NSImageResizingModeStretch;
	return m;
}

// deskRoom is the height the panel may take: from under the icon to the
// screen's bottom, a little kept.
static CGFloat deskRoom(void) {
	NSRect r = NSZeroRect;
	NSScreen *screen = [NSScreen mainScreen];
	if (deskItem.button.window != nil) {
		r = [deskItem.button.window convertRectToScreen:[deskItem.button convertRect:deskItem.button.bounds toView:nil]];
		screen = deskItem.button.window.screen ?: screen;
	}
	NSRect vis = screen.visibleFrame;
	CGFloat top = NSMinY(r) > 0 ? NSMinY(r) : NSMaxY(vis);
	return top - NSMinY(vis) - 8;
}

static DeskList *deskNewList(CGFloat padTop, CGFloat padBottom) {
	DeskList *l = [[DeskList alloc] initWithFrame:NSMakeRect(0, 0, 10, 10)];
	l.told = -1;
	l.padTop = padTop;
	l.padBottom = padBottom;
	return l;
}

void deskListShow(const char *json, const void *pix, int pw, int ph, int place) {
	NSData *data = [NSData dataWithBytes:json length:strlen(json)];
	NSData *picture = pix != NULL ? [NSData dataWithBytes:pix length:(NSUInteger)pw * ph * 4] : nil;
	dispatch_async(dispatch_get_main_queue(), ^{
		NSDictionary *col = [NSJSONSerialization JSONObjectWithData:data options:0 error:nil];
		if (![col isKindOfClass:[NSDictionary class]]) {
			return;
		}
		deskEnsurePanel();
		if (deskListBack == nil) {
			deskListBack = [[NSVisualEffectView alloc] initWithFrame:NSMakeRect(0, 0, 10, 10)];
			deskListBack.material = NSVisualEffectMaterialMenu;
			deskListBack.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua]; // dark, as Say is, whatever the system's
			deskListBack.blendingMode = NSVisualEffectBlendingModeBehindWindow;
			deskListBack.state = NSVisualEffectStateActive;
			deskListBack.maskImage = deskRounded(10); // the material cut round its corners (a layer's radius leaves them)
			deskScroll = [[NSScrollView alloc] initWithFrame:NSMakeRect(0, 0, 10, 10)];
			deskScroll.drawsBackground = NO;
			deskScroll.hasVerticalScroller = YES;
			deskScroll.autohidesScrollers = YES;
			deskScroll.scrollerStyle = NSScrollerStyleOverlay;
			deskScroll.verticalScrollElasticity = NSScrollElasticityNone;
			deskScroll.contentView.drawsBackground = NO;
			deskList = deskNewList(deskPadV, 0);
			deskScroll.documentView = deskList;
			deskListNav = deskNewList(0, deskPadV);
			[deskListBack addSubview:deskScroll];
			[deskListBack addSubview:deskListNav];
			deskVideo = [[NSView alloc] initWithFrame:NSMakeRect(0, 0, 10, 10)];
			deskVideo.wantsLayer = YES;
			deskVideo.layer.contentsGravity = kCAGravityResizeAspectFill; // the middle kept, the edges cut
			deskVideo.layer.masksToBounds = YES;
			deskVideo.layer.cornerRadius = 6;
			deskVideo.layer.backgroundColor = [NSColor blackColor].CGColor;
			[deskListBack addSubview:deskVideo];
		}
		BOOL fresh = deskPanel.contentView != deskListBack || !deskPanel.visible;
		NSArray *rows = col[@"rows"];
		NSInteger cur = [col[@"cur"] integerValue], split = rows.count;
		for (NSInteger k = 0; k < (NSInteger)rows.count; k++) { // the line: the rows under it apart
			if ([rows[k][@"l"] boolValue]) {
				split = k;
				break;
			}
		}
		NSArray *upper = [rows subarrayWithRange:NSMakeRange(0, split)];
		NSArray *lower = [rows subarrayWithRange:NSMakeRange(split, rows.count - split)];
		NSSize us = deskListSize(upper, deskPadV, 0), ls = deskListSize(lower, lower.count > 0 ? deskPadV : 0, 0);
		CGFloat w = MAX(us.width, ls.width);
		us = deskListSize(upper, deskPadV, w);
		BOOL video = [col[@"video"] boolValue];
		CGFloat vh = video ? round((w - 2 * deskPadH) * 288 / 352) + deskPadV : 0; // our video over the rows, in the camera's shape
		CGFloat uh = MAX(MIN(us.height, deskRoom() - ls.height - vh), deskRowH + deskPadV);
		deskList.rows = upper;
		deskList.first = 0;
		deskList.cur = cur;
		deskListNav.rows = lower;
		deskListNav.first = split;
		deskListNav.cur = cur - split;
		NSInteger was = deskListCur; // the row it was at: scrolled to only when it moves
		deskListCur = cur;
		deskPresent(deskListBack, NSMakeSize(w, vh + uh + ls.height), place, YES);
		deskScroll.frame = NSMakeRect(0, ls.height, w, uh);
		deskVideo.hidden = !video;
		if (video) {
			deskVideo.frame = NSMakeRect(deskPadH, ls.height + uh, w - 2 * deskPadH, vh - deskPadV);
			if (picture != nil) {
				CGDataProviderRef dp = CGDataProviderCreateWithCFData((__bridge CFDataRef)picture);
				CGColorSpaceRef cs = CGColorSpaceCreateDeviceRGB();
				CGImageRef img = CGImageCreate(pw, ph, 8, 32, pw * 4, cs,
					kCGBitmapByteOrderDefault | kCGImageAlphaPremultipliedLast, dp, NULL, false, kCGRenderingIntentDefault);
				CGColorSpaceRelease(cs);
				CGDataProviderRelease(dp);
				[CATransaction begin];
				[CATransaction setDisableActions:YES];
				deskVideo.layer.contents = (__bridge id)img;
				[CATransaction commit];
				CGImageRelease(img);
			}
		} else {
			deskVideo.layer.contents = nil;
		}
		deskList.frame = NSMakeRect(0, 0, w, us.height);
		deskListNav.frame = NSMakeRect(0, 0, w, ls.height);
		if (fresh) {
			[deskList scrollPoint:NSZeroPoint];
			[deskPanel makeFirstResponder:deskList];
		}
		if ((fresh || was != cur) && cur < split) {
			NSRect r = [deskList rowRect:cur];
			[deskList scrollRectToVisible:NSInsetRect(r, 0, -deskPadV)];
		}
		[deskList layoutFields];
		[deskListNav layoutFields];
		deskList.needsDisplay = YES;
		deskListNav.needsDisplay = YES;
	});
}

// deskChooseFile shows the system's chooser of a file of kind ("image": a
// picture); the path chosen goes to deskChosen ("": none). A picture not
// JPEG, PNG or GIF (HEIC) is made a JPEG in the temporary folder.
void deskChooseFile(const char *kind) {
	NSString *k = [NSString stringWithUTF8String:kind];
	dispatch_async(dispatch_get_main_queue(), ^{
		NSOpenPanel *p = [NSOpenPanel openPanel];
		p.canChooseFiles = YES;
		p.canChooseDirectories = NO;
		p.allowsMultipleSelection = NO;
		BOOL image = [k isEqualToString:@"image"];
		if (image) p.allowedContentTypes = @[UTTypeImage];
		// Say in the tray is not the active app: made it (macOS 14's way;
		// the old call does nothing there), the chooser over the others.
		if (@available(macOS 14.0, *)) {
			[NSApp activate];
		} else {
			[NSApp activateIgnoringOtherApps:YES];
		}
		p.level = NSModalPanelWindowLevel;
		[p beginWithCompletionHandler:^(NSModalResponse r) {
			NSString *path = r == NSModalResponseOK ? p.URL.path : @"";
			if (image && path.length > 0) {
				UTType *t = nil;
				[p.URL getResourceValue:&t forKey:NSURLContentTypeKey error:nil];
				if (!([t conformsToType:UTTypeJPEG] || [t conformsToType:UTTypePNG] || [t conformsToType:UTTypeGIF])) {
					NSImage *img = [[NSImage alloc] initWithContentsOfURL:p.URL];
					CGImageRef cg = [img CGImageForProposedRect:NULL context:nil hints:nil];
					NSData *jpeg = cg ? [[[NSBitmapImageRep alloc] initWithCGImage:cg] representationUsingType:NSBitmapImageFileTypeJPEG properties:@{NSImageCompressionFactor: @0.9}] : nil;
					NSString *out = [NSTemporaryDirectory() stringByAppendingPathComponent:@"say-picture.jpg"];
					path = [jpeg writeToFile:out atomically:YES] ? out : @"";
				}
			}
			deskChosen((char *)path.UTF8String);
		}];
		[p makeKeyAndOrderFront:nil];
		[p orderFrontRegardless];
	});
}

// deskShare offers the file at path to the system's sharing (AirDrop,
// Messages, Mail) from the tray's panel, at the pointer; the panel stays
// while it is open (deskSharing).
static NSSharingServicePicker *deskPicker;
int deskSharing;

@interface DeskShareDelegate : NSObject <NSSharingServicePickerDelegate>
@end
@implementation DeskShareDelegate
- (void)sharingServicePicker:(NSSharingServicePicker *)picker didChooseSharingService:(NSSharingService *)service {
	deskSharing = 0;
	deskPicker = nil;
}
@end
static DeskShareDelegate *deskShareDelegate;

void deskShare(const char *path) {
	NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
	dispatch_async(dispatch_get_main_queue(), ^{
		NSView *v = deskPanel.contentView;
		if (v == nil) return;
		if (deskShareDelegate == nil) deskShareDelegate = [DeskShareDelegate new];
		deskPicker = [[NSSharingServicePicker alloc] initWithItems:@[url]];
		deskPicker.delegate = deskShareDelegate;
		deskSharing = 1;
		NSPoint at = [v convertPoint:[deskPanel mouseLocationOutsideOfEventStream] fromView:nil];
		[deskPicker showRelativeToRect:NSMakeRect(at.x, at.y, 1, 1) ofView:v preferredEdge:NSRectEdgeMinY];
	});
}

// The system's opening of a say: link or a card's file (.vcf) in Say:
// its Apple events, handled from before the app runs (a link or a file
// that starts Say comes as the app starts); each goes to deskOpened.
@interface DeskOpener : NSObject
@end
@implementation DeskOpener
- (void)url:(NSAppleEventDescriptor *)event reply:(NSAppleEventDescriptor *)reply {
	NSString *s = [[event paramDescriptorForKeyword:keyDirectObject] stringValue];
	if (s.length > 0) deskOpened((char *)s.UTF8String, 0);
}
- (void)files:(NSAppleEventDescriptor *)event reply:(NSAppleEventDescriptor *)reply {
	NSAppleEventDescriptor *list = [event paramDescriptorForKeyword:keyDirectObject];
	for (NSInteger i = 1; i <= list.numberOfItems; i++) {
		NSString *s = [[list descriptorAtIndex:i] stringValue];
		NSURL *u = s.length > 0 ? [NSURL URLWithString:s] : nil;
		if (u.isFileURL) deskOpened((char *)u.path.UTF8String, 1);
	}
}
@end
static DeskOpener *deskOpener;

static void deskOpenHandlers(void) {
	NSAppleEventManager *m = [NSAppleEventManager sharedAppleEventManager];
	[m setEventHandler:deskOpener andSelector:@selector(url:reply:) forEventClass:kInternetEventClass andEventID:kAEGetURL];
	[m setEventHandler:deskOpener andSelector:@selector(files:reply:) forEventClass:kCoreEventClass andEventID:kAEOpenDocuments];
}

// Set as the program starts, and again as the app finishes launching:
// NSApplication puts its own handlers in place then, and the events that
// launched it come after.
__attribute__((constructor)) static void deskListenOpen(void) {
	deskOpener = [DeskOpener new];
	deskOpenHandlers();
	[[NSNotificationCenter defaultCenter] addObserverForName:NSApplicationWillFinishLaunchingNotification object:nil queue:nil usingBlock:^(NSNotification *n) {
		deskOpenHandlers();
	}];
}

// deskOpenPanel opens the tray's panel as a click on the icon does (open
// already: nothing).
void deskOpenPanel(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (deskTarget != nil && !deskPanel.isVisible) [deskTarget clicked:nil];
	});
}
