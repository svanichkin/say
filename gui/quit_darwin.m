//go:build darwin && !ios

#import <Cocoa/Cocoa.h>

// Quitting, told from closing the window: the window's close button hides
// it, while Quit (the Dock's, the app menu's, Cmd+Q) quits. All of them come
// to the window as a close (the window system's terminate: is turned into
// one), so a Quit marks itself first: the Dock's sends the quit Apple
// event, the app menu's item calls terminate: — both are taken here.

static volatile int sayQuitAsked;

@interface SayQuitter : NSObject
@end

@implementation SayQuitter
- (void)quit:(id)sender {
	sayQuitAsked = 1;
	[NSApp terminate:sender];
}
- (void)quitEvent:(NSAppleEventDescriptor *)event withReplyEvent:(NSAppleEventDescriptor *)reply {
	sayQuitAsked = 1;
	[NSApp terminate:nil];
}
@end

static SayQuitter *sayQuitter;

int sayQuitting(void) { return sayQuitAsked; }

void sayCatchQuit(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (sayQuitter == nil) {
			sayQuitter = [[SayQuitter alloc] init];
		}
		[[NSAppleEventManager sharedAppleEventManager] setEventHandler:sayQuitter
			andSelector:@selector(quitEvent:withReplyEvent:)
			forEventClass:kCoreEventClass andEventID:kAEQuitApplication];
		for (NSMenuItem *top in [[NSApp mainMenu] itemArray]) {
			for (NSMenuItem *item in [[top submenu] itemArray]) {
				if (item.action == @selector(terminate:)) {
					item.target = sayQuitter;
					item.action = @selector(quit:);
				}
			}
		}
	});
}
