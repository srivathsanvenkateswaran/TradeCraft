// Package visible tells whether a window can be seen: not minimised, and on macOS not covered by other
// windows or on another space either. Gio v0.10.3 doesn't report it. The watchlist asks for no quotes
// while its window can't be seen.
//
// On macOS it follows NSWindow's occlusion state through NSWindowDidChangeOcclusionStateNotification, on
// the main thread. On Windows it asks IsIconic. Elsewhere a window is always seen.
package visible

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>

extern void tcOcclusion(uintptr_t view, int visible);

static void tcWatchOcclusion(uintptr_t viewRef) {
	dispatch_async(dispatch_get_main_queue(), ^{
		NSView *v = (__bridge NSView *)(void *)viewRef;
		NSWindow *w = v.window;
		if (w == nil) {
			return;
		}
		__weak NSWindow *weak = w;
		tcOcclusion(viewRef, (w.occlusionState & NSWindowOcclusionStateVisible) != 0);
		[[NSNotificationCenter defaultCenter] addObserverForName:NSWindowDidChangeOcclusionStateNotification
			object:w queue:nil usingBlock:^(NSNotification *n) {
				NSWindow *s = weak;
				if (s != nil) {
					tcOcclusion(viewRef, (s.occlusionState & NSWindowOcclusionStateVisible) != 0);
				}
			}];
	});
}
*/
import "C"

import "sync"

var (
	mu      sync.Mutex
	hidden  = map[uintptr]bool{}
	watched = map[uintptr]bool{}
)

//export tcOcclusion
func tcOcclusion(view C.uintptr_t, visible C.int) {
	mu.Lock()
	hidden[uintptr(view)] = visible == 0
	mu.Unlock()
}

// Watch starts following the window whose content view is view (Gio's app.AppKitViewEvent.View). A zero
// view, or one watched already, does nothing. The observer stays for the window's life.
func Watch(view uintptr) {
	if view == 0 {
		return
	}
	mu.Lock()
	first := !watched[view]
	watched[view] = true
	mu.Unlock()
	if first {
		C.tcWatchOcclusion(C.uintptr_t(view))
	}
}

// Visible is whether the window of view can be seen: true until Watch has learnt otherwise. It may be
// called on any goroutine.
func Visible(view uintptr) bool {
	mu.Lock()
	defer mu.Unlock()
	return !hidden[view]
}

// Forget drops what is known of view, whose window has gone. A later window may get a view at the same
// address, and must not start as hidden as this one ended. A zero view does nothing.
func Forget(view uintptr) {
	if view == 0 {
		return
	}
	mu.Lock()
	delete(hidden, view)
	delete(watched, view)
	mu.Unlock()
}
