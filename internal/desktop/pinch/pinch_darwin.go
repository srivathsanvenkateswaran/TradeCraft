// Package pinch delivers trackpad pinch (magnify) gestures, which Gio does not report.
//
// On macOS it installs an NSEvent local monitor for magnify events. The monitor sees every
// magnify event in the app before Gio's view does, so it needs no change to Gio.
package pinch

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>

extern void tcPinch(double magnification, double x, double y);

static void tcInstallPinch(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		[NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskMagnify handler:^NSEvent *(NSEvent *e) {
			NSView *v = e.window.contentView;
			NSPoint p = v ? [v convertPoint:e.locationInWindow fromView:nil] : e.locationInWindow;
			CGFloat h = v ? v.bounds.size.height : 0;
			CGFloat s = e.window ? e.window.backingScaleFactor : 1;
			tcPinch(e.magnification, p.x * s, (h - p.y) * s);
			return e;
		}];
	});
}
*/
import "C"

import "sync"

// Event is one step of a pinch: zoom by Factor around window pixel (X, Y).
type Event struct {
	Factor float64
	X, Y   float32
}

var (
	mu      sync.Mutex
	pending []Event
	notify  func()
	once    sync.Once
)

//export tcPinch
func tcPinch(mag, x, y C.double) {
	mu.Lock()
	pending = append(pending, Event{Factor: 1 + float64(mag), X: float32(x), Y: float32(y)})
	f := notify
	mu.Unlock()
	if f != nil {
		f()
	}
}

// Start installs the monitor; wake is called (from the main thread) after each event, typically
// the window's Invalidate.
func Start(wake func()) {
	mu.Lock()
	notify = wake
	mu.Unlock()
	once.Do(func() { C.tcInstallPinch() })
}

// Drain returns and clears the events received since the last call.
func Drain() []Event {
	mu.Lock()
	defer mu.Unlock()
	out := pending
	pending = nil
	return out
}
