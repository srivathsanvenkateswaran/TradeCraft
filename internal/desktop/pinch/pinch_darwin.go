// Package pinch delivers trackpad pinch (magnify) gestures, which Gio does not report.
//
// On macOS it installs an NSEvent local monitor for magnify events. The monitor sees every
// magnify event in the app before Gio's view does, so it needs no change to Gio. Each event
// goes to the handler registered for the window it happened in.
package pinch

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>

extern void tcPinch(uintptr_t view, double magnification, double x, double y);

static void tcInstallPinch(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		[NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskMagnify handler:^NSEvent *(NSEvent *e) {
			NSView *v = e.window.contentView;
			if (v == nil) {
				return e;
			}
			NSPoint p = [v convertPoint:e.locationInWindow fromView:nil];
			CGFloat s = e.window.backingScaleFactor;
			tcPinch((uintptr_t)(__bridge void *)v, e.magnification, p.x * s, (v.bounds.size.height - p.y) * s);
			return e;
		}];
	});
}
*/
import "C"

import "sync"

// Event is one step of a pinch: zoom by Factor. It was made at (X, Y), in device pixels from the
// top left of the window's content view.
type Event struct {
	Factor float64
	X, Y   float32
}

var (
	mu       sync.Mutex
	handlers = map[uintptr]func(Event){}
	once     sync.Once
)

//export tcPinch
func tcPinch(view C.uintptr_t, mag, x, y C.double) {
	mu.Lock()
	h := handlers[uintptr(view)]
	mu.Unlock()
	if h != nil {
		h(Event{Factor: 1 + float64(mag), X: float32(x), Y: float32(y)})
	}
}

// Watch sends the pinches made in the window whose content view is view (Gio's
// app.AppKitViewEvent.View) to h, on the main thread. A zero view or nil h stops watching it.
// The first call installs the monitor.
func Watch(view uintptr, h func(Event)) {
	if view == 0 {
		return
	}
	mu.Lock()
	if h == nil {
		delete(handlers, view)
	} else {
		handlers[view] = h
	}
	mu.Unlock()
	once.Do(func() { C.tcInstallPinch() })
}
