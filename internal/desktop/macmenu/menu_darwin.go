package macmenu

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>
#include <stdlib.h>
#include <string.h>

// The AppKit side of the menu bar: the menus, built item by item from Go's table, and the target that the
// app's commands are sent to. Everything here runs on the main thread. The functions it calls are Go's, in
// export_darwin.go: a file with //export may only declare C, not define it.

extern void tcMenuChosen(int tag);
extern int tcMenuEnabled(int tag);
extern int tcMenuChecked(int tag);
extern void tcBuildBar(void);

// TCMenuTarget is the target of the app's commands: an item's tag is its command.
@interface TCMenuTarget : NSObject
@end

@implementation TCMenuTarget
- (void)choose:(NSMenuItem *)item {
	tcMenuChosen((int)item.tag);
}
// AppKit asks before a menu opens and before it takes a key equivalent.
- (BOOL)validateMenuItem:(NSMenuItem *)item {
	item.state = tcMenuChecked((int)item.tag) ? NSControlStateValueOn : NSControlStateValueOff;
	return tcMenuEnabled((int)item.tag) ? YES : NO;
}
@end

static TCMenuTarget *menuTarget;

void *tcNewMenu(const char *title) {
	NSMenu *m = [[NSMenu alloc] initWithTitle:@(title)];
	return (__bridge_retained void *)m;
}

static NSMenuItem *tcItem(const char *title, SEL action, const char *key, unsigned long mods) {
	NSMenuItem *it = [[NSMenuItem alloc] initWithTitle:@(title) action:action keyEquivalent:@(key)];
	it.keyEquivalentModifierMask = (NSEventModifierFlags)mods;
	return it;
}

void tcAddCommand(void *menu, const char *title, const char *key, unsigned long mods, int cmd) {
	if (menuTarget == nil) {
		menuTarget = [[TCMenuTarget alloc] init];
	}
	NSMenuItem *it = tcItem(title, @selector(choose:), key, mods);
	it.target = menuTarget;
	it.tag = cmd;
	[(__bridge NSMenu *)menu addItem:it];
}

// tcAddAction adds an item that sends an AppKit action to the first responder, which AppKit enables.
void tcAddAction(void *menu, const char *title, const char *key, unsigned long mods, const char *action) {
	[(__bridge NSMenu *)menu addItem:tcItem(title, NSSelectorFromString(@(action)), key, mods)];
}

void tcAddLine(void *menu) {
	[(__bridge NSMenu *)menu addItem:[NSMenuItem separatorItem]];
}

// tcAddSubmenu adds sub, which it takes over, under an item called title.
void tcAddSubmenu(void *menu, const char *title, void *sub) {
	NSMenu *s = (__bridge_transfer NSMenu *)sub;
	NSMenuItem *it = [[NSMenuItem alloc] initWithTitle:@(title) action:nil keyEquivalent:@""];
	it.submenu = s;
	[(__bridge NSMenu *)menu addItem:it];
}

void tcRelease(void *menu) {
	NSMenu *m = (__bridge_transfer NSMenu *)menu;
	(void)m;
}

// tcSetMainMenu makes bar, which it takes over, the application's menu bar, with the windows listed in
// windows, one of its menus.
void tcSetMainMenu(void *bar, void *windows) {
	NSMenu *b = (__bridge_transfer NSMenu *)bar;
	[NSApp setMainMenu:b];
	NSApp.windowsMenu = (__bridge NSMenu *)windows;
}

// tcInstall builds the menu bar on the main queue, which runs once Gio's [NSApp run] does: after Gio has
// set its own two-item menu bar, which this one replaces.
void tcInstall(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		tcBuildBar();
	});
}

// For the test, which has no application running.

void tcTestApp(void) {
	[NSApplication sharedApplication];
}

static NSString *tcGlyphs(NSEventModifierFlags m) {
	NSMutableString *s = [NSMutableString string];
	if (m & NSEventModifierFlagControl) [s appendString:@"⌃"];
	if (m & NSEventModifierFlagOption) [s appendString:@"⌥"];
	if (m & NSEventModifierFlagShift) [s appendString:@"⇧"];
	if (m & NSEventModifierFlagCommand) [s appendString:@"⌘"];
	return s;
}

static void tcDescribeItems(NSMenu *menu, NSString *indent, NSMutableArray<NSString *> *out) {
	[menu update]; // asks the targets, as before the menu opens
	for (NSMenuItem *it in menu.itemArray) {
		if (it.isSeparatorItem) {
			[out addObject:[indent stringByAppendingString:@"-"]];
			continue;
		}
		if (it.submenu != nil) {
			if (indent.length == 0) {
				[out addObject:[NSString stringWithFormat:@"%@ ▸", it.submenu.title]];
			} else {
				[out addObject:[NSString stringWithFormat:@"%@%@||||", indent, it.title]];
			}
			tcDescribeItems(it.submenu, [indent stringByAppendingString:@"  "], out);
			continue;
		}
		NSString *mods = it.keyEquivalent.length > 0 ? tcGlyphs(it.keyEquivalentModifierMask) : @"";
		NSString *target;
		if (it.target == nil) {
			target = @"first responder";
		} else if (it.target == menuTarget) {
			target = [NSString stringWithFormat:@"app %ld enabled=%@ checked=%@", (long)it.tag,
				it.enabled ? @"true" : @"false", it.state == NSControlStateValueOn ? @"true" : @"false"];
		} else {
			target = @"another target";
		}
		[out addObject:[NSString stringWithFormat:@"%@%@|%@|%@|%@|%@", indent, it.title, it.keyEquivalent, mods,
			NSStringFromSelector(it.action), target]];
	}
}

// tcDescribe is the menu bar as lines, which the caller frees.
char *tcDescribe(void *bar) {
	@autoreleasepool {
		NSMutableArray<NSString *> *out = [NSMutableArray array];
		tcDescribeItems((__bridge NSMenu *)bar, @"", out);
		return strdup([out componentsJoinedByString:@"\n"].UTF8String);
	}
}

// tcMenuTitle is the title of menu, which the caller frees.
char *tcMenuTitle(void *menu) {
	@autoreleasepool {
		return strdup(((__bridge NSMenu *)menu).title.UTF8String);
	}
}

// tcPerformKey hands bar a key press made here, not sent to the system, as NSApplication hands it the
// presses with ⌘ that the window doesn't take. It is 1 when the menu took the key.
int tcPerformKey(void *bar, const char *chars, unsigned long mods) {
	@autoreleasepool {
		NSString *c = @(chars);
		NSEvent *e = [NSEvent keyEventWithType:NSEventTypeKeyDown
									  location:NSZeroPoint
								 modifierFlags:(NSEventModifierFlags)mods
									 timestamp:0
								  windowNumber:0
									   context:nil
									characters:c
				   charactersIgnoringModifiers:c
									 isARepeat:NO
									   keyCode:0];
		return [(__bridge NSMenu *)bar performKeyEquivalent:e] ? 1 : 0;
	}
}
*/
import "C"

import (
	"strings"
	"sync"
	"unsafe"
)

var (
	mu       sync.Mutex
	handle   func(Command)
	enabled  func(Command) bool
	checked  func(Command) bool
	installs sync.Once
)

// Install replaces the app's menu bar with TradingView Desktop's menus. handle runs on the main thread when
// one of the app's items is chosen, by the mouse or by its key equivalent; enabled and checked (the theme's
// check mark) are asked on the main thread before a menu opens and before a key equivalent is taken, and
// must not wait. The menu takes the key equivalent of a disabled item too, and drops it: it doesn't go on
// to the window (TestADisabledItemTakesItsKey).
//
// Call it before app.Main: the menu bar is built on the main queue, once AppKit runs, after Gio has set its
// own. A later call replaces the functions.
func Install(h func(Command), e, c func(Command) bool) {
	setHandlers(h, e, c)
	installs.Do(func() { C.tcInstall() })
}

func setHandlers(h func(Command), e, c func(Command) bool) {
	mu.Lock()
	handle, enabled, checked = h, e, c
	mu.Unlock()
}

func handlers() (func(Command), func(Command) bool, func(Command) bool) {
	mu.Lock()
	defer mu.Unlock()
	return handle, enabled, checked
}

// setMainMenu makes the application's menu bar the table's. On the main thread.
func setMainMenu() {
	b := buildBar()
	C.tcSetMainMenu(b.bar, b.windows)
}

// builtBar is the menu bar made from the table, an NSMenu that hasn't been given to the application.
type builtBar struct {
	bar     unsafe.Pointer // owned
	windows unsafe.Pointer // one of bar's menus
}

// buildBar makes the menu bar from the table. On the main thread.
func buildBar() *builtBar {
	b := &builtBar{bar: newMenu("")}
	for _, m := range bar {
		sub := newMenu(m.Title)
		fill(sub, m.Items)
		if m.Windows {
			b.windows = sub
		}
		addSubmenu(b.bar, m.Title, sub)
	}
	return b
}

func newMenu(title string) unsafe.Pointer {
	t := C.CString(title)
	defer C.free(unsafe.Pointer(t))
	return C.tcNewMenu(t)
}

func addSubmenu(menu unsafe.Pointer, title string, sub unsafe.Pointer) {
	t := C.CString(title)
	defer C.free(unsafe.Pointer(t))
	C.tcAddSubmenu(menu, t, sub)
}

// fill adds items to menu.
func fill(menu unsafe.Pointer, items []item) {
	for _, it := range items {
		if it.line() {
			C.tcAddLine(menu)
			continue
		}
		if it.Sub != nil {
			sub := newMenu(it.Title)
			fill(sub, it.Sub)
			addSubmenu(menu, it.Title, sub)
			continue
		}
		k, m := it.keyEquivalent()
		title, key := C.CString(it.Title), C.CString(k)
		mods := C.ulong(m)
		if it.Action != "" {
			action := C.CString(it.Action)
			C.tcAddAction(menu, title, key, mods, action)
			C.free(unsafe.Pointer(action))
		} else {
			C.tcAddCommand(menu, title, key, mods, C.int(it.Cmd))
		}
		C.free(unsafe.Pointer(title))
		C.free(unsafe.Pointer(key))
	}
}

// For the test.

// testApp makes the shared NSApplication, which sends the menu's actions. It opens no window.
func testApp() { C.tcTestApp() }

func (b *builtBar) release() { C.tcRelease(b.bar) }

func (b *builtBar) describe() []string {
	s := C.tcDescribe(b.bar)
	defer C.free(unsafe.Pointer(s))
	return strings.Split(C.GoString(s), "\n")
}

func (b *builtBar) windowsTitle() string {
	if b.windows == nil {
		return ""
	}
	s := C.tcMenuTitle(b.windows)
	defer C.free(unsafe.Pointer(s))
	return C.GoString(s)
}

func (b *builtBar) performKey(chars, mods string) bool {
	c := C.CString(chars)
	defer C.free(unsafe.Pointer(c))
	return C.tcPerformKey(b.bar, c, C.ulong(maskOf(mods))) == 1
}
