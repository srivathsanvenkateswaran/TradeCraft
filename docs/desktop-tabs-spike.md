# Tabs in the title bar: what Gio v0.10.3 can do (stage 3, Task L43)

2026-12-15, on the reference Mac (macOS, Apple silicon), by reading Gio v0.10.3's source and with
`internal/desktop/nativewin`'s tests. The question is the overview's decision 15: can the tab strip be drawn
in the title bar on macOS and Windows, or does it have to be a row under the system's title bar.

## macOS: the title bar is the app's, with the native traffic lights

Taken. `app.Decorated(false)` already does most of it in Gio's own code (`app/os_macos.go`, `Configure`): it
sets `NSWindowStyleMaskFullSizeContentView`, `titlebarAppearsTransparent` and `titleVisibility = hidden`, so
Gio's view covers the whole window. It also hides the three standard buttons, which is the part that
differs from TradingView Desktop. `nativewin.Install` shows them again and moves the first to (11, 10) from
the window's top left, TradingView Desktop's `trafficLightPosition` (section 22.2 of the measurements file),
with a cgo hook on the main thread.

- Gio hides the buttons again every time it configures the window (any `Window.Option`, a mode change), and
  AppKit puts them back at its own place when it lays the title bar out. So the hook runs again after a
  resize, a move, a change of key window and full screen, from notification observers, and the desktop calls
  `Install` again on every `app.ConfigEvent`. It is cheap and changes nothing when nothing moved.
- The window's goroutine must not wait for the main thread: during a frame, view or config event the main
  thread waits for it. Every call is `dispatch_async`, and the frame is told back to Go from the main
  thread, so `Frame` reads a cached value and never blocks.
- A drag on the strip moves the window through `system.ActionInputOp(system.ActionMove)`: Gio asks
  `ActionAt` on every mouse-down and calls `performWindowDragWithEvent` (`os_macos.go`, the `MOUSE_DOWN`
  case), whatever `Decorated` says, except in full screen. A double click on the strip is ours to read: Gio
  doesn't zoom the window for it.
- In full screen the lights are hidden by the system and the strip gets no left inset.

## Windows: no system frame, our own buttons

Taken, from the code only: nothing here was run on Windows. With `app.Decorated(false)` Gio answers
`WM_NCHITTEST` with `HTCAPTION` wherever `ActionAt` says `ActionMove` and with the resize codes at the
borders (`app/os_windows.go`, `hitTest`), which is what gives Aero snap, the drag and the double click that
maximises. Gio draws no decorations of its own when the app asked for none (`fallbackDecorate` needs the
option to be on). The strip draws minimise, maximise or restore, and close in 3 × 50 dp at its right, and
sends `system.ActionMinimize`, `ActionMaximize`/`ActionUnmaximize` and `ActionClose` through
`Window.Perform`. The frame is `GetWindowRect` and `SetWindowPos`, the displays `EnumDisplayMonitors`.

## Linux: a row under the system's title bar

As decision 15 has it. Wayland lets no app place its window and X11 isn't tried, so `Frame`, `SetFrame`
and `Displays` answer nothing, and a window comes back at its size and mode only.

## Frames on two displays

`Frame` and `SetFrame` use one space for every display: points from the main display's top left, y down.
`nativewin.Place` decides where a saved window opens: where it was while a piece of its top strip is on a
display, else centred on the main one at its saved size, clamped to it. That rule is tested without a
window. The reference Mac has one display, so a window on a second one hasn't been seen.

## What a real screen showed (2026-12-15, the fix round)

The display was awake for the fix round, and the window tests ran (`TRADECRAFT_WINDOW_TESTS=1 caffeinate -di go test ./internal/desktop/nativewin/ ./cmd/tradecraft-desktop/ -run 'Lights|Frame|Insets|Displays|RealWindows'`):

- The traffic lights show after Install and after Gio configures the window, and a frame that is set is read back.
- Moving a button doesn't last: AppKit lays the buttons out inside the title bar's container again at once, and the close button stayed at (9, 9). `Install` now moves the container by what the close button is off (11, 10), as Electron does for `trafficLightPosition`, and puts it back after every resize. The test reads the button's place from AppKit after two resizes.
- A quit with two and with three windows ends every loop in a few milliseconds and saves `desktop.json`. Gio's windows share the main thread, which waits in each event's delivery until that window's goroutine asks for the next event, so a loop that has seen the quit goes on reading its window's events until the window is destroyed. Without that the test hangs, as the first version of this code did.
- Ten windows opened and closed beside one that stayed, each with a configure on its way out, without a crash. The hook's blocks hold the view themselves, and a window forgets its view when Gio lets it go.
- A click on the Dock's icon with no window open: Gio's application delegate takes an `applicationShouldHandleReopen:hasVisibleWindows:` added to its class before `app.Main` (`nativewin.OnReopen`), as `quit.Hook` adds its handler. That the class takes it is tested; the click itself wasn't made.

- A window's title is set natively (`NSWindow.title`, `SetWindowTextW`), not through Gio's `Window.Option`, which configures the whole window again. On a Mac a new title makes AppKit put the title bar's container back, so the lights are placed again right after it; the test reads them at (11, 10), all three shown, after three title changes without installing anything in between, and two windows given different titles keep their frames.

Not seen, because nothing here looks at the screen: how the strip looks under the lights, a drag on the empty strip, a tab dragged out, full screen, a second display, and everything on Windows and Linux.

The overview's decision 15 stands as written: no fallback was taken for either system.
