package nativewin

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>
#import <objc/runtime.h>
#include <stdlib.h>

extern void tcFrameChanged(uintptr_t view, double x, double y, double w, double h, int lights, double lx, double ly, int mini);
extern void tcDisplaysChanged(double *rects, int n);
extern void tcReopenAsked(void);

// tcHandleReopen is applicationShouldHandleReopen:hasVisibleWindows: a click on the Dock's icon. With no
// window to show, Go is asked for one.
static BOOL tcHandleReopen(id self, SEL cmd, NSApplication *app, BOOL visible) {
	if (!visible) {
		tcReopenAsked();
	}
	return YES;
}

// tcAddReopen gives Gio's application delegate the reopen handler it doesn't have. It is 1 when it was
// added, 0 when the class isn't there or has one of its own.
static int tcAddReopen(void) {
	Class cls = NSClassFromString(@"GioAppDelegate");
	if (cls == nil) {
		return 0;
	}
	char types[16];
	snprintf(types, sizeof types, "%s@:@%s", @encode(BOOL), @encode(BOOL));
	return class_addMethod(cls, @selector(applicationShouldHandleReopen:hasVisibleWindows:), (IMP)tcHandleReopen, types) ? 1 : 0;
}

static char tcInstalledKey;

// tcMainHeight is the main display's height, which Cocoa's y is counted up from.
static CGFloat tcMainHeight(void) {
	NSArray<NSScreen *> *s = NSScreen.screens;
	return s.count > 0 ? s[0].frame.size.height : 0;
}

// tcLights shows the three standard buttons and puts the close button at (x, y) from the window's top left,
// the others after it as AppKit spaces them. It returns how many of the buttons are shown.
static int tcLights(NSWindow *w, CGFloat x, CGFloat y) {
	if ((w.styleMask & NSWindowStyleMaskFullScreen) != 0) {
		return 0;
	}
	NSButton *close = [w standardWindowButton:NSWindowCloseButton];
	NSButton *mini = [w standardWindowButton:NSWindowMiniaturizeButton];
	NSButton *zoom = [w standardWindowButton:NSWindowZoomButton];
	if (close == nil || mini == nil || zoom == nil) {
		return 0;
	}
	int shown = 0;
	for (NSButton *b in @[close, mini, zoom]) {
		if (b.hidden) {
			b.hidden = NO;
		}
		shown++;
	}
	// AppKit lays the buttons out inside the title bar's container whenever it likes, so moving a button
	// doesn't last. The container is moved instead, by what the close button is off its place, counted from
	// the window's top left: Electron does the same for trafficLightPosition. AppKit puts the container back
	// when the window is resized, and this runs again then.
	NSView *bar = close.superview;
	NSView *container = bar.superview != nil ? bar.superview : bar;
	if (bar == nil || container.superview == nil) {
		return shown;
	}
	NSRect r = [bar convertRect:close.frame toView:nil];
	CGFloat dx = x - r.origin.x;
	CGFloat dy = y - (w.frame.size.height - (r.origin.y + r.size.height));
	if (fabs(dx) > 0.01 || fabs(dy) > 0.01) {
		NSRect cf = container.frame;
		cf.origin.x += dx;
		cf.origin.y += container.superview.isFlipped ? dy : -dy;
		[container setFrame:cf];
	}
	return shown;
}

static void tcTell(uintptr_t viewRef, NSWindow *w, int lights) {
	NSRect f = w.frame;
	// Where the close button is, from the window's top left.
	double lx = -1, ly = -1;
	NSButton *close = [w standardWindowButton:NSWindowCloseButton];
	if (lights > 0 && close != nil) {
		NSRect r = close.superview != nil ? [close.superview convertRect:close.frame toView:nil] : close.frame;
		lx = r.origin.x;
		ly = f.size.height - (r.origin.y + r.size.height);
	}
	tcFrameChanged(viewRef, f.origin.x, tcMainHeight() - (f.origin.y + f.size.height), f.size.width, f.size.height, lights, lx, ly, w.isMiniaturized ? 1 : 0);
}

static void tcReadDisplays(void) {
	NSArray<NSScreen *> *s = NSScreen.screens;
	int n = (int)s.count;
	if (n > 16) {
		n = 16;
	}
	double rects[64];
	CGFloat mainH = tcMainHeight();
	for (int i = 0; i < n; i++) {
		NSRect f = s[i].frame;
		rects[4*i] = f.origin.x;
		rects[4*i+1] = mainH - (f.origin.y + f.size.height);
		rects[4*i+2] = f.size.width;
		rects[4*i+3] = f.size.height;
	}
	tcDisplaysChanged(rects, n);
}

// tcDisplays reads the displays now on the main thread, and asks the main thread for them otherwise.
static void tcDisplays(void) {
	static dispatch_once_t once;
	dispatch_once(&once, ^{
		dispatch_async(dispatch_get_main_queue(), ^{
			[[NSNotificationCenter defaultCenter] addObserverForName:NSApplicationDidChangeScreenParametersNotification
				object:nil queue:[NSOperationQueue mainQueue] usingBlock:^(NSNotification *n) { tcReadDisplays(); }];
		});
	});
	if ([NSThread isMainThread]) {
		tcReadDisplays();
	} else {
		dispatch_async(dispatch_get_main_queue(), ^{ tcReadDisplays(); });
	}
}

// tcInstall and tcSetFrame are called on the window's goroutine while Gio keeps the view (until its next
// ViewEvent). They take a strong reference there, which their block holds: by the time the main thread runs
// the block, Gio may have let the view go.
// tcObservers is the notification observers made for the window of a view, on the main thread only. With
// make it is made when there is none.
static NSMutableArray *tcObservers(uintptr_t viewRef, BOOL make) {
	static NSMutableDictionary<NSNumber *, NSMutableArray *> *all;
	if (all == nil) {
		all = [NSMutableDictionary dictionary];
	}
	NSNumber *key = @(viewRef);
	NSMutableArray *list = all[key];
	if (list == nil && make) {
		list = [NSMutableArray array];
		all[key] = list;
	} else if (list != nil && !make) {
		[all removeObjectForKey:key];
	}
	return list;
}

// tcForget removes the observers of a view's window. The view itself isn't touched: Gio has let it go.
static void tcForget(uintptr_t viewRef) {
	dispatch_async(dispatch_get_main_queue(), ^{
		for (id token in tcObservers(viewRef, NO)) {
			[[NSNotificationCenter defaultCenter] removeObserver:token];
		}
	});
}

static void tcInstall(uintptr_t viewRef, double lx, double ly) {
	NSView *v = (__bridge NSView *)(void *)viewRef;
	dispatch_async(dispatch_get_main_queue(), ^{
		NSWindow *w = v.window;
		if (w == nil) {
			return;
		}
		// Only what differs is set: Install runs after every app.ConfigEvent, and a set that changes nothing
		// must not make AppKit lay the window out again and Gio configure it again.
		if ((w.styleMask & (NSWindowStyleMaskFullScreen | NSWindowStyleMaskFullSizeContentView)) == 0) {
			w.styleMask |= NSWindowStyleMaskFullSizeContentView;
		}
		if (!w.titlebarAppearsTransparent) {
			w.titlebarAppearsTransparent = YES;
		}
		if (w.titleVisibility != NSWindowTitleHidden) {
			w.titleVisibility = NSWindowTitleHidden;
		}
		tcTell(viewRef, w, tcLights(w, lx, ly));
		tcReadDisplays();
		if (objc_getAssociatedObject(w, &tcInstalledKey) != nil) {
			return;
		}
		objc_setAssociatedObject(w, &tcInstalledKey, @YES, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
		__weak NSWindow *weak = w;
		NSNotificationCenter *nc = [NSNotificationCenter defaultCenter];
		for (NSNotificationName name in @[NSWindowDidResizeNotification, NSWindowDidMoveNotification,
				NSWindowDidBecomeKeyNotification, NSWindowDidResignKeyNotification,
				NSWindowDidMiniaturizeNotification, NSWindowDidDeminiaturizeNotification, NSWindowDidExitFullScreenNotification,
				NSWindowDidEnterFullScreenNotification, NSWindowDidEndLiveResizeNotification]) {
			id token = [nc addObserverForName:name object:w queue:nil usingBlock:^(NSNotification *n) {
				NSWindow *s = weak;
				if (s != nil) {
					tcTell(viewRef, s, tcLights(s, lx, ly));
				}
			}];
			[tcObservers(viewRef, YES) addObject:token];
		}
	});
}

// tcFront brings the window in front of everything, where the user sees it: the app is unhidden and made
// the active one, and a window in the Dock comes out of it.
static void tcFront(uintptr_t viewRef) {
	NSView *v = (__bridge NSView *)(void *)viewRef;
	dispatch_async(dispatch_get_main_queue(), ^{
		NSWindow *win = v.window;
		if (win == nil) {
			return;
		}
		[NSApp unhide:nil];
		if (win.isMiniaturized) {
			[win deminiaturize:nil];
		}
		[NSApp activateIgnoringOtherApps:YES];
		[win makeKeyAndOrderFront:nil];
	});
}

// tcPeek tells the window's state as it is, changing nothing: how many lights show and where, for the tests.
static void tcPeek(uintptr_t viewRef) {
	NSView *v = (__bridge NSView *)(void *)viewRef;
	dispatch_async(dispatch_get_main_queue(), ^{
		NSWindow *w = v.window;
		if (w == nil) {
			return;
		}
		int shown = 0;
		for (NSNumber *kind in @[@(NSWindowCloseButton), @(NSWindowMiniaturizeButton), @(NSWindowZoomButton)]) {
			NSButton *b = [w standardWindowButton:kind.unsignedIntegerValue];
			if (b != nil && !b.hidden) {
				shown++;
			}
		}
		tcTell(viewRef, w, shown);
	});
}

// tcSetTitle gives the window its title.
// A new title makes AppKit lay the title bar out again, which puts its container back, so the lights are
// placed again once that layout is done: at once after a forced layout, and in the main thread's next turn
// for a layout AppKit put off. No style, size or button visibility changes.
static void tcSetTitle(uintptr_t viewRef, const char *title, double lx, double ly) {
	NSView *v = (__bridge NSView *)(void *)viewRef;
	NSString *t = [NSString stringWithUTF8String:title];
	dispatch_async(dispatch_get_main_queue(), ^{
		NSWindow *win = v.window;
		if (win == nil || t == nil || [win.title isEqualToString:t]) {
			return;
		}
		win.title = t;
		[win layoutIfNeeded];
		tcLights(win, lx, ly);
		dispatch_async(dispatch_get_main_queue(), ^{
			tcLights(win, lx, ly);
		});
	});
}

// tcAsleep is whether the main display sleeps: no window can be made then (Gio's display link fails).
static int tcAsleep(void) { return CGDisplayIsAsleep(CGMainDisplayID()) ? 1 : 0; }

static void tcSetFrame(uintptr_t viewRef, double x, double y, double w, double h) {
	NSView *v = (__bridge NSView *)(void *)viewRef;
	dispatch_async(dispatch_get_main_queue(), ^{
		NSWindow *win = v.window;
		if (win == nil) {
			return;
		}
		NSRect f = NSMakeRect(x, tcMainHeight() - (y + h), w, h);
		[win setFrame:f display:YES];
	});
}
*/
import "C"

import (
	"math"
	"sync"
	"unsafe"

	"gioui.org/app"
)

func options() []app.Option { return []app.Option{app.Decorated(false)} }

type winState struct {
	frame  Rect
	lights int // how many traffic lights are shown; 0 in full screen
	// lightsX and lightsY are where the close button is, from the window's top left; -1 without lights.
	lightsX, lightsY float64
	mini             bool // it is in the Dock
}

var (
	mu      sync.Mutex
	windows = map[uintptr]winState{}
	// known is the views Install was called for and Forget wasn't since: what the main thread tells of
	// another view, one that was forgotten meanwhile, is dropped.
	known    = map[uintptr]bool{}
	displays []Rect
)

//export tcFrameChanged
func tcFrameChanged(view C.uintptr_t, x, y, w, h C.double, lights C.int, lx, ly C.double, mini C.int) {
	mu.Lock()
	defer mu.Unlock()
	if !known[uintptr(view)] {
		return
	}
	windows[uintptr(view)] = winState{frame: Rect{round(x), round(y), round(w), round(h)}, lights: int(lights), lightsX: float64(lx), lightsY: float64(ly), mini: mini != 0}
}

//export tcDisplaysChanged
func tcDisplaysChanged(rects *C.double, n C.int) {
	vals := unsafe.Slice(rects, 4*int(n))
	out := make([]Rect, 0, int(n))
	for i := 0; i < int(n); i++ {
		out = append(out, Rect{round(vals[4*i]), round(vals[4*i+1]), round(vals[4*i+2]), round(vals[4*i+3])})
	}
	mu.Lock()
	displays = out
	mu.Unlock()
}

func round(v C.double) int { return int(math.Round(float64(v))) }

func viewOf(v app.ViewEvent) uintptr {
	if e, ok := v.(app.AppKitViewEvent); ok {
		return e.View
	}
	return 0
}

// Install makes the window's title bar the app's to draw in and keeps the traffic lights over it, at
// TradingView Desktop's place. It returns at once: the change is made on the main thread, which the window's
// goroutine must not wait for. Gio hides the lights again whenever it configures the window, so the caller
// installs again after each app.ConfigEvent; that costs nothing when nothing changed. The insets are the
// lights' room.
func Install(v app.ViewEvent) Insets {
	view := viewOf(v)
	if view == 0 {
		return Insets{}
	}
	mu.Lock()
	known[view] = true
	mu.Unlock()
	C.tcInstall(C.uintptr_t(view), LightsX, LightsY)
	return Insets{Left: LightsWidth}
}

// Frame is the window's frame as the main thread last told it: after Install, and after every move and
// resize. It is false until then.
func Frame(v app.ViewEvent) (Rect, bool) {
	mu.Lock()
	defer mu.Unlock()
	s, ok := windows[viewOf(v)]
	return s.frame, ok && !s.frame.Empty()
}

// SetFrame asks the main thread to put the window at r. Frame has it once that is done.
func SetFrame(v app.ViewEvent, r Rect) bool {
	view := viewOf(v)
	if view == 0 || r.Empty() {
		return false
	}
	C.tcSetFrame(C.uintptr_t(view), C.double(r.X), C.double(r.Y), C.double(r.W), C.double(r.H))
	return true
}

// Displays is the displays' frames, the main one first. On the main thread it reads them; on another it
// answers what the main thread last read and asks it to read again, so the first call belongs on the main
// thread, before app.Main.
func Displays() []Rect {
	C.tcDisplays()
	mu.Lock()
	defer mu.Unlock()
	return append([]Rect(nil), displays...)
}

// Forget drops what is kept of a window that has gone.
func Forget(v app.ViewEvent) {
	view := viewOf(v)
	mu.Lock()
	delete(windows, view)
	delete(known, view)
	mu.Unlock()
	if view != 0 {
		C.tcForget(C.uintptr_t(view)) // its window's observers go too
	}
}

// lightsShown is how many traffic lights the window shows, as the main thread last told it.
func lightsShown(v app.ViewEvent) int {
	mu.Lock()
	defer mu.Unlock()
	return windows[viewOf(v)].lights
}

// DisplayAsleep is whether the main display sleeps. Gio v0.10.3 can make no window then (its display link
// fails), so the tests that open windows skip.
func DisplayAsleep() bool { return C.tcAsleep() != 0 }

var reopen struct {
	mu sync.Mutex
	f  func()
}

//export tcReopenAsked
func tcReopenAsked() {
	reopen.mu.Lock()
	f := reopen.f
	reopen.mu.Unlock()
	if f != nil {
		go f() // not on the main thread, which the caller may need
	}
}

// OnReopen has f called when the Dock's icon is clicked while the app has no window, as TradingView Desktop
// opens one then. Gio v0.10.3's application delegate has no handler for it, so one is added to its class;
// that works only before app.Main, when AppKit learns what the delegate answers. It reports whether the
// handler is in place. f runs on a goroutine of its own.
func OnReopen(f func()) bool {
	reopen.mu.Lock()
	first := reopen.f == nil
	reopen.f = f
	reopen.mu.Unlock()
	if !first {
		return true
	}
	return C.tcAddReopen() != 0
}

// PxPerDp is how many of a frame's units a dp is: 1, as a Mac's frames are in points.
func PxPerDp() float32 { return 1 }

// lightsAt is where the window's close button is, from its top left, as the main thread last told it.
func lightsAt(v app.ViewEvent) (x, y float64) {
	mu.Lock()
	defer mu.Unlock()
	s := windows[viewOf(v)]
	return s.lightsX, s.lightsY
}

// SetTitle gives the window of v its title, on the main thread, without waiting for it. Gio's own
// Window.Option(app.Title) isn't used for it: it configures the whole window again, which resizes a window
// on a second display by the key window's scale and hides the traffic lights for a moment. Call it on the
// window's goroutine, while Gio keeps the view. It reports whether the title is set here.
func SetTitle(v app.ViewEvent, title string) bool {
	view := viewOf(v)
	if view == 0 {
		return false
	}
	c := C.CString(title)
	defer C.free(unsafe.Pointer(c))
	C.tcSetTitle(C.uintptr_t(view), c, LightsX, LightsY)
	return true
}

// peek has the main thread tell the window's state as it is, without installing anything.
func peek(v app.ViewEvent) {
	if view := viewOf(v); view != 0 {
		C.tcPeek(C.uintptr_t(view))
	}
}

// Front brings the window of v in front of everything, where the user sees it: the app is unhidden and made
// the active one, and a minimised window comes out of the Dock. A question that holds a quit or a logout is
// asked there. Call it on the window's goroutine; it doesn't wait for the main thread. It reports whether it
// is done here.
func Front(v app.ViewEvent) bool {
	view := viewOf(v)
	if view == 0 {
		return false
	}
	C.tcFront(C.uintptr_t(view))
	return true
}

// Minimized is whether the window is in the Dock, as the main thread last told it.
func Minimized(v app.ViewEvent) bool {
	mu.Lock()
	defer mu.Unlock()
	return windows[viewOf(v)].mini
}
