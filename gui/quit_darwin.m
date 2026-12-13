//go:build darwin && !ios

#import <Cocoa/Cocoa.h>
#include <stdatomic.h>

// Let the game loop stop Say directly. Passing Quit through terminate:
// routes it through the classic window even when the system window is in use.
static atomic_int sayQuitAsked;

@interface SayQuitter : NSObject
@end

@implementation SayQuitter
- (void)quit:(id)sender {
	if (atomic_exchange(&sayQuitAsked, 1)) return;
	for (NSWindow *window in NSApp.windows) {
		if ((window.styleMask & NSWindowStyleMaskTitled) && ![window isKindOfClass:NSPanel.class]) {
			window.animationBehavior = NSWindowAnimationBehaviorNone;
			[window orderOut:nil];
		}
	}
}
- (void)quitEvent:(NSAppleEventDescriptor *)event withReplyEvent:(NSAppleEventDescriptor *)reply {
	[self quit:nil];
}
@end

static SayQuitter *sayQuitter;

int sayQuitting(void) { return atomic_load(&sayQuitAsked); }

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
