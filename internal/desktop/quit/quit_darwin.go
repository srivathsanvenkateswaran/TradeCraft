// Package quit lets the app stop in order when the user quits it as a whole, not by closing its window.
//
// On macOS Gio v0.10.3's app menu has Quit (⌘Q) call [NSApp terminate:], and its application delegate has
// no applicationShouldTerminate:. So quitting from the menu, from the Dock or by logging out ends the
// process at once: the window gets no DestroyEvent, and nothing after the window loop runs. Hook gives
// Gio's delegate that method. It calls the hook's function and answers NSTerminateLater, which holds the
// quit (and a logout) until the process has done its stop and exits by itself.
//
// Elsewhere quitting is closing the window, which Gio reports, and Hook does nothing.
package quit

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>
#import <objc/runtime.h>
#import <objc/message.h>

extern void tcQuitAsked(void);

static NSApplicationTerminateReply tcShouldTerminate(id self, SEL _cmd, NSApplication *app) {
	tcQuitAsked();
	return NSTerminateLater;
}

// tcAddQuitHook gives cls an applicationShouldTerminate: that asks Go. It is 0 when cls has one already.
static int tcAddQuitHook(Class cls) {
	return class_addMethod(cls, @selector(applicationShouldTerminate:), (IMP)tcShouldTerminate, "Q@:@") ? 1 : 0;
}

// tcHookApp hooks the application's delegate once the run loop runs, by which time Gio has set it. The
// delegate is set again, since NSApplication may have looked at what it answers to when it was set.
static void tcHookApp(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		id del = NSApp.delegate;
		if (del == nil || !tcAddQuitHook([del class])) {
			return;
		}
		[NSApp setDelegate:nil];
		[NSApp setDelegate:del];
	});
}

// tcTryHook hooks a new class and asks an object of it what applicationShouldTerminate: answers. It is -1
// when the class couldn't be hooked. For the test, which has no application.
static long tcTryHook(void) {
	Class cls = objc_getClass("TCQuitTestDelegate");
	if (cls == nil) {
		cls = objc_allocateClassPair([NSObject class], "TCQuitTestDelegate", 0);
		objc_registerClassPair(cls);
		if (!tcAddQuitHook(cls)) {
			return -1;
		}
	}
	id obj = [[cls alloc] init];
	return (long)((NSApplicationTerminateReply (*)(id, SEL, id))objc_msgSend)(obj, @selector(applicationShouldTerminate:), nil);
}
*/
import "C"

import "sync"

var (
	mu     sync.Mutex
	asked  func()
	hooked sync.Once
)

//export tcQuitAsked
func tcQuitAsked() {
	mu.Lock()
	f := asked
	mu.Unlock()
	if f != nil {
		f()
	}
}

// Hook has f called, on the main thread, when the user quits the app. f must not block: it asks the window
// loop to stop, and the process exits when it has. Call it before app.Main; a later call replaces f.
func Hook(f func()) {
	mu.Lock()
	asked = f
	mu.Unlock()
	hooked.Do(func() { C.tcHookApp() })
}

// later is NSTerminateLater, what the hook answers.
const later = C.NSTerminateLater

// tryHook is tcTryHook, for the test.
func tryHook() int { return int(C.tcTryHook()) }
