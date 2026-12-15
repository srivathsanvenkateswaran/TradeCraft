package nativewin

import (
	"os"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/op"
	"gioui.org/unit"
)

// The tests below open a real window, so they run only when asked to: TRADECRAFT_WINDOW_TESTS=1, under
// caffeinate -di. TestMain then gives the main thread to AppKit and runs the tests beside it.
func TestMain(m *testing.M) {
	if os.Getenv("TRADECRAFT_WINDOW_TESTS") == "" {
		os.Exit(m.Run())
	}
	if DisplayAsleep() {
		// Gio v0.10.3 can't make a window then: its display link fails, and the release of its view panics.
		println("the display sleeps: the window tests are skipped")
		os.Unsetenv("TRADECRAFT_WINDOW_TESTS")
		os.Exit(m.Run())
	}
	Displays() // the first read, on the main thread
	go func() { os.Exit(m.Run()) }()
	app.Main()
}

// openWindow opens a Gio window as the desktop makes it and returns its view once it has one.
func openWindow(t *testing.T) (*app.Window, app.ViewEvent) {
	t.Helper()
	if os.Getenv("TRADECRAFT_WINDOW_TESTS") == "" {
		t.Skip("opens a window: set TRADECRAFT_WINDOW_TESTS=1")
	}
	w := new(app.Window)
	w.Option(append(Options(), app.Title("nativewin test"), app.Size(unit.Dp(800), unit.Dp(600)))...)
	views := make(chan app.ViewEvent, 4)
	go func() {
		var ops op.Ops
		for {
			switch e := w.Event().(type) {
			case app.DestroyEvent:
				return
			case app.ViewEvent:
				if v, ok := e.(app.AppKitViewEvent); ok && v.View != 0 {
					views <- e
				}
			case app.ConfigEvent:
			case app.FrameEvent:
				ops.Reset()
				e.Frame(&ops)
			}
		}
	}()
	t.Cleanup(func() { go w.Perform(system.ActionClose) }) // from another goroutine: Perform waits for the main thread
	select {
	case v := <-views:
		return w, v
	case <-time.After(10 * time.Second):
		t.Fatal("the window got no view")
		return nil, nil
	}
}

// until waits for ok, at most 5 s.
func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestInsetsOnEachOS(t *testing.T) {
	_, v := openWindow(t)
	in := Install(v)
	if in.Left != LightsWidth || in.Right != 0 || in.SystemBar || in.Captions {
		t.Errorf("the Mac's insets are %+v, want the traffic lights' %d dp on the left", in, LightsWidth)
	}
	until(t, "the traffic lights", func() bool { return lightsShown(v) == 3 })
}

// Gio hides the lights whenever it configures the window; installing again shows them.
func TestTheLightsComeBackAfterGioConfigures(t *testing.T) {
	w, v := openWindow(t)
	Install(v)
	until(t, "the traffic lights", func() bool { return lightsShown(v) == 3 })
	w.Option(app.Title("another title"))
	time.Sleep(200 * time.Millisecond)
	Install(v)
	time.Sleep(200 * time.Millisecond)
	until(t, "the traffic lights after an option", func() bool { return lightsShown(v) == 3 })
}

func TestFrameRoundTrip(t *testing.T) {
	_, v := openWindow(t)
	Install(v)
	until(t, "the first frame", func() bool { _, ok := Frame(v); return ok })
	main := Displays()[0]
	want := Rect{main.X + 140, main.Y + 120, 900, 640}
	if !SetFrame(v, want) {
		t.Fatal("SetFrame answers false")
	}
	until(t, "the frame that was set", func() bool { got, _ := Frame(v); return got == want })
	Forget(v)
	if _, ok := Frame(v); ok {
		t.Error("a forgotten window still has a frame")
	}
}

func TestDisplaysHasTheMain(t *testing.T) {
	if os.Getenv("TRADECRAFT_WINDOW_TESTS") == "" {
		t.Skip("reads the displays on the main thread: set TRADECRAFT_WINDOW_TESTS=1")
	}
	d := Displays()
	if len(d) == 0 || d[0].X != 0 || d[0].Y != 0 || d[0].Empty() {
		t.Fatalf("Displays is %v, want the main display first at 0, 0", d)
	}
}

// Gio's delegate takes the reopen handler, which only works while it has none of its own.
func TestTheReopenHookIsAdded(t *testing.T) {
	if !OnReopen(func() {}) {
		t.Fatal("Gio's GioAppDelegate didn't take applicationShouldHandleReopen:hasVisibleWindows:")
	}
	if !OnReopen(func() {}) {
		t.Error("a second call says the handler isn't there")
	}
}

// The traffic lights are at TradingView Desktop's place, (11, 10) from the window's top left, after Install
// and again after the window was resized, when AppKit has laid its title bar out anew.
func TestTheLightsArePlaced(t *testing.T) {
	_, v := openWindow(t)
	Install(v)
	at := func() bool { x, y := lightsAt(v); return x == LightsX && y == LightsY }
	until(t, "the lights at (11, 10)", at)
	main := Displays()[0]
	for _, r := range []Rect{{main.X + 100, main.Y + 100, 1000, 700}, {main.X + 120, main.Y + 90, 640, 420}} {
		SetFrame(v, r)
		until(t, "the resized frame", func() bool { got, _ := Frame(v); return got == r })
		time.Sleep(100 * time.Millisecond)
		if x, y := lightsAt(v); x != LightsX || y != LightsY {
			t.Errorf("at %v the close button is at (%v, %v), want (11, 10)", r, x, y)
		}
	}
}

// A title set natively leaves the traffic lights shown and where they are, and the frame as it is.
func TestATitleChangeLeavesTheLights(t *testing.T) {
	_, v := openWindow(t)
	Install(v)
	until(t, "the lights at (11, 10)", func() bool { x, y := lightsAt(v); return x == LightsX && y == LightsY })
	frame, _ := Frame(v)
	for _, title := range []string{"Alpha", "Beta", "Alpha · BTCUSDT"} {
		if !SetTitle(v, title) {
			t.Fatal("SetTitle answers false")
		}
		time.Sleep(150 * time.Millisecond)
		peek(v) // the state as it is: nothing is installed again
		time.Sleep(150 * time.Millisecond)
		x, y := lightsAt(v)
		if got, _ := Frame(v); lightsShown(v) != 3 || x != LightsX || y != LightsY || got != frame {
			t.Errorf("after the title %q: %d lights at (%v, %v), frame %v; want 3 at (11, 10), frame %v", title, lightsShown(v), x, y, got, frame)
		}
	}
}
