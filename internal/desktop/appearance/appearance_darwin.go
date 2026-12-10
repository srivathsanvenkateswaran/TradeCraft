package appearance

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>

extern void tcAppearanceChanged(int dark);

// tcDarkOnMain is whether NSApp's effective appearance is closest to Dark Aqua. It runs on the main thread.
static int tcDarkOnMain(void) {
	if (NSApp == nil) {
		return [[[NSUserDefaults standardUserDefaults] stringForKey:@"AppleInterfaceStyle"] isEqualToString:@"Dark"];
	}
	NSAppearanceName best = [NSApp.effectiveAppearance bestMatchFromAppearancesWithNames:@[NSAppearanceNameAqua, NSAppearanceNameDarkAqua]];
	return [best isEqualToString:NSAppearanceNameDarkAqua];
}

// tcAppearanceDark is the appearance now. Off the main thread it asks the main queue, unless the application
// isn't running (a test binary, where nothing serves that queue), and then it reads the global default that
// the system's switch writes.
int tcAppearanceDark(void) {
	if ([NSThread isMainThread]) {
		return tcDarkOnMain();
	}
	if (NSApp == nil || !NSApp.running) {
		return [[[NSUserDefaults standardUserDefaults] stringForKey:@"AppleInterfaceStyle"] isEqualToString:@"Dark"];
	}
	__block int dark = 0;
	dispatch_sync(dispatch_get_main_queue(), ^{ dark = tcDarkOnMain(); });
	return dark;
}

static id tcObserver;
static int tcWatchers; // main thread only

// tcAppearanceWatch and tcAppearanceUnwatch count the watchers on the main thread and keep one observer of the
// distributed notification that the system posts when its appearance changes. The new appearance is read
// one turn of the main queue after the notification: NSApp's effective appearance still has the old one
// inside it.
void tcAppearanceWatch(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (tcWatchers++ > 0) {
			return;
		}
		tcObserver = [[NSDistributedNotificationCenter defaultCenter]
			addObserverForName:@"AppleInterfaceThemeChangedNotification" object:nil
			queue:[NSOperationQueue mainQueue] usingBlock:^(NSNotification *n) {
				dispatch_async(dispatch_get_main_queue(), ^{ tcAppearanceChanged(tcDarkOnMain()); });
			}];
	});
}

void tcAppearanceUnwatch(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (--tcWatchers > 0) {
			return;
		}
		[[NSDistributedNotificationCenter defaultCenter] removeObserver:tcObserver];
		tcObserver = nil;
	});
}

// For the test, which has no application running: its process's own appearance, which touches nothing of
// the system's. 1 is Dark Aqua, 0 Aqua, -1 none (the system's).
void tcTestAppearance(int dark) {
	[NSApplication sharedApplication];
	if (dark < 0) {
		NSApp.appearance = nil;
	} else {
		NSApp.appearance = [NSAppearance appearanceNamed:dark ? NSAppearanceNameDarkAqua : NSAppearanceNameAqua];
	}
}
*/
import "C"

import "sync"

var (
	watchMu  sync.Mutex
	watchers = map[int]func(bool){}
	watchSeq int
)

func platform() backend {
	return backend{
		read: func() (bool, bool) { return C.tcAppearanceDark() != 0, true },
		watch: func(push func(bool)) func() {
			watchMu.Lock()
			watchSeq++
			id := watchSeq
			watchers[id] = push
			watchMu.Unlock()
			C.tcAppearanceWatch()
			var once sync.Once
			return func() {
				once.Do(func() {
					watchMu.Lock()
					delete(watchers, id)
					watchMu.Unlock()
					C.tcAppearanceUnwatch()
				})
			}
		},
	}
}

// changed is what the main thread calls with the appearance after a notification.
func changed(dark bool) {
	watchMu.Lock()
	var fns []func(bool)
	for _, f := range watchers {
		fns = append(fns, f)
	}
	watchMu.Unlock()
	for _, f := range fns {
		f(dark)
	}
}

// setTestAppearance sets the test process's own appearance.
func setTestAppearance(dark int) { C.tcTestAppearance(C.int(dark)) }
