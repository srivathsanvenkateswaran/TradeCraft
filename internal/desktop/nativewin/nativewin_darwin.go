package nativewin

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>
#import <objc/runtime.h>

extern void tcFrameChanged(uintptr_t view, double x, double y, double w, double h, int lights);
extern void tcDisplaysChanged(double *rects, int n);

static char tcInstalledKey;

// tcMainHeight is the main display's height, which Cocoa's y is counted up from.
static CGFloat tcMainHeight(void) {
	NSArray<NSScreen *> *s = NSScreen.screens;
	return s.count > 0 ? s[0].frame.size.height : 0;
}

// tcLights shows the three standard buttons and puts the first at (x, y) from the window's top left, the
// others at their own distances after it. AppKit puts them back when it lays the title bar out, so this
// runs again after a resize. It returns how many of the buttons are shown.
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
	CGFloat step = mini.frame.origin.x - close.frame.origin.x;
	if (step <= 0) {
		step = 20;
	}
	int shown = 0;
	NSArray<NSButton *> *bs = @[close, mini, zoom];
	for (NSUInteger i = 0; i < bs.count; i++) {
		NSButton *b = bs[i];
		if (b.hidden) {
			b.hidden = NO;
		}
		NSView *bar = b.superview;
		if (bar != nil) {
			NSRect f = b.frame;
			NSPoint to = NSMakePoint(x + step * i, bar.isFlipped ? y : bar.frame.size.height - y - f.size.height);
			if (to.x != f.origin.x || to.y != f.origin.y) {
				[b setFrameOrigin:to];
			}
		}
		shown++;
	}
	return shown;
}

static void tcTell(uintptr_t viewRef, NSWindow *w, int lights) {
	NSRect f = w.frame;
	tcFrameChanged(viewRef, f.origin.x, tcMainHeight() - (f.origin.y + f.size.height), f.size.width, f.size.height, lights);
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

static void tcInstall(uintptr_t viewRef, double lx, double ly) {
	dispatch_async(dispatch_get_main_queue(), ^{
		NSView *v = (__bridge NSView *)(void *)viewRef;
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
				NSWindowDidBecomeKeyNotification, NSWindowDidExitFullScreenNotification,
				NSWindowDidEnterFullScreenNotification, NSWindowDidEndLiveResizeNotification]) {
			[nc addObserverForName:name object:w queue:nil usingBlock:^(NSNotification *n) {
				NSWindow *s = weak;
				if (s != nil) {
					tcTell(viewRef, s, tcLights(s, lx, ly));
				}
			}];
		}
	});
}

// tcAsleep is whether the main display sleeps: no window can be made then (Gio's display link fails).
static int tcAsleep(void) { return CGDisplayIsAsleep(CGMainDisplayID()) ? 1 : 0; }

static void tcSetFrame(uintptr_t viewRef, double x, double y, double w, double h) {
	dispatch_async(dispatch_get_main_queue(), ^{
		NSView *v = (__bridge NSView *)(void *)viewRef;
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
}

var (
	mu       sync.Mutex
	windows  = map[uintptr]winState{}
	displays []Rect
)

//export tcFrameChanged
func tcFrameChanged(view C.uintptr_t, x, y, w, h C.double, lights C.int) {
	mu.Lock()
	windows[uintptr(view)] = winState{frame: Rect{round(x), round(y), round(w), round(h)}, lights: int(lights)}
	mu.Unlock()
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
	mu.Lock()
	delete(windows, viewOf(v))
	mu.Unlock()
}

// lightsShown is how many traffic lights the window shows, as the main thread last told it.
func lightsShown(v app.ViewEvent) int {
	mu.Lock()
	defer mu.Unlock()
	return windows[viewOf(v)].lights
}

// displayAsleep is whether the main display sleeps, when Gio can make no window: the window tests skip.
func displayAsleep() bool { return C.tcAsleep() != 0 }
