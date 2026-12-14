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

// The host owns AppKit even when no pixel window has ever been opened.
extern void sayNativeQuit(void);
@interface SayHostDelegate : NSObject <NSApplicationDelegate>
@end
@implementation SayHostDelegate
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)sender {
    if (!atomic_exchange(&sayQuitAsked, 1)) sayNativeQuit();
    return NSTerminateCancel;
}
@end

void sayNativePrepare(void) {
    [NSApplication sharedApplication];
    NSApp.delegate = [SayHostDelegate new];
    NSMenu *bar = [NSMenu new];
    NSMenu *app = [[NSMenu alloc] initWithTitle:@"Say"];
    [[bar addItemWithTitle:@"Say" action:nil keyEquivalent:@""] setSubmenu:app];
    [app addItemWithTitle:@"About Say" action:@selector(orderFrontStandardAboutPanel:) keyEquivalent:@""];
    [app addItem:[NSMenuItem separatorItem]];
    [app addItemWithTitle:@"Hide Say" action:@selector(hide:) keyEquivalent:@"h"];
    [app addItemWithTitle:@"Quit Say" action:@selector(terminate:) keyEquivalent:@"q"];
    NSMenu *window = [[NSMenu alloc] initWithTitle:@"Window"];
    [[bar addItemWithTitle:@"Window" action:nil keyEquivalent:@""] setSubmenu:window];
    [window addItemWithTitle:@"Minimize" action:@selector(performMiniaturize:) keyEquivalent:@"m"];
    [window addItemWithTitle:@"Close" action:@selector(performClose:) keyEquivalent:@"w"];
    NSApp.mainMenu = bar;
    NSApp.windowsMenu = window;
}
void sayNativeRun(void) { @autoreleasepool { [NSApp run]; } }
void sayNativeStop(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        [NSApp stop:nil];
        [NSApp postEvent:[NSEvent otherEventWithType:NSEventTypeApplicationDefined
            location:NSZeroPoint modifierFlags:0 timestamp:0 windowNumber:0
            context:nil subtype:0 data1:0 data2:0] atStart:NO];
    });
}
