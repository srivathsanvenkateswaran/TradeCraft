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

## What wasn't seen

The Mac's display was asleep while this was written, and Gio can't make a window then (its display link
fails). The window tests (`TRADECRAFT_WINDOW_TESTS=1 caffeinate -di go test ./internal/desktop/nativewin/`:
the lights shown after Install and after Gio configures the window, a frame set and read back, the main
display first) skip themselves on a sleeping display and still have to be run once with the screen on. The
overview's decision 15 stands as written: no fallback was taken for either system.
