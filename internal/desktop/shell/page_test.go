package shell

import (
	"context"
	"errors"
	"image"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/series"
)

// A toast from outside the frame, as the page's "Couldn't save", shows at the next frame, which it asks
// for, and for as long as it was given.
func TestAToastFromOutside(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	for len(ts.data.woke) > 0 {
		<-ts.data.woke
	}
	done := make(chan struct{})
	go func() { // any goroutine
		ts.Toast("Couldn't save, trying again: Failed to fetch", kit.Failure, time.Minute)
		close(done)
	}()
	<-done
	select {
	case <-ts.data.woke:
	case <-time.After(5 * time.Second):
		t.Fatal("the toast asked for no frame")
	}
	ts.w.Frame()
	if _, ok := ts.w.Find("Couldn't save, trying again: Failed to fetch"); !ok {
		t.Fatalf("no toast: %v", ts.w.Texts())
	}
	ts.w.Advance(59 * time.Second)
	if _, ok := ts.w.Find("Couldn't save, trying again: Failed to fetch"); !ok {
		t.Error("the toast went before its minute was over")
	}
	ts.w.Advance(2 * time.Second)
	if _, ok := ts.w.Find("Couldn't save, trying again: Failed to fetch"); ok {
		t.Error("the toast stays after its minute")
	}
}

// Loaded is false until a frame has shown the first load's result: bars, or why there are none. The page
// takes its loading screen away then.
func TestLoadedOnceTheFirstLoadIsShown(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		text string
	}{
		{"bars", nil, ""},
		{"an error", errors.New("Failed to fetch"), "Failed to fetch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			quiet(t)
			release := make(chan struct{})
			ts := openTestShellWith(t, "", &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) {
				f.answer = func(context.Context, string, string, int) ([]series.Candle, bool, error) {
					<-release
					return openBars, false, tc.err
				}
			})
			ts.w.Frame()
			if ts.Loaded() {
				t.Fatal("Loaded while the first load is under way")
			}
			close(release)
			waitForLoad(t, ts.Shell, ts.w, ts.data)
			if !ts.Loaded() {
				t.Fatal("not Loaded after the frame that took the load's result")
			}
			if tc.text != "" {
				if _, ok := ts.w.Find(tc.text); !ok {
					t.Errorf("the frame doesn't say %q: %v", tc.text, ts.w.Texts())
				}
			} else if d := ts.Chart().Data(); d == nil || len(d.Bars) == 0 {
				t.Error("Loaded without bars")
			}
		})
	}
}

// A page's paste goes to the field with the keyboard, and one that comes right after the letter that
// opens symbol search, before a frame, goes into its field: on the desktop that ⌘V is dropped. Its copy
// has what is selected, and its cut takes it out.
func TestAPagesCopyCutAndPaste(t *testing.T) {
	ts := searchShell(t, image.Pt(1280, 800), 1, nil)
	if got := ts.Selected(); got != "" {
		t.Errorf("with no field, %q is selected", got)
	}
	ts.Replace("BTC") // a paste with nothing to paste into
	ts.w.Frame()
	ts.w.Frame()
	ts.w.Send(key.Event{Name: "E", State: key.Press})
	if got := ts.search.field.Text(); got != "E" {
		t.Fatalf("a paste from before, then E: the field has %q, want %q", got, "E")
	}

	ts = searchShell(t, image.Pt(1280, 800), 1, nil)
	for len(ts.data.woke) > 0 {
		<-ts.data.woke
	}
	ts.Replace("thusdt\n")
	select {
	case <-ts.data.woke:
	default:
		t.Error("Replace asked for no frame")
	}
	ts.w.Send(key.Event{Name: "E", State: key.Press}) // the key came first, and no frame since
	if got := ts.search.field.Text(); got != "ETHUSDT" {
		t.Fatalf("E and a paste of thusdt: the field has %q, want %q", got, "ETHUSDT")
	}

	ts.w.Press("A", key.ModShortcut)
	if got := ts.Selected(); got != "ETHUSDT" {
		t.Errorf("after select all, %q is selected", got)
	}
	ts.Replace("") // a cut
	ts.w.Frame()
	if got := ts.search.field.Text(); got != "" || ts.Selected() != "" {
		t.Errorf("after a cut the field has %q", got)
	}
	ts.Replace("sol")
	ts.w.Frame()
	if got := ts.search.field.Text(); got != "SOL" {
		t.Errorf("after a paste the field has %q, want %q", got, "SOL")
	}
}

// Symbol search looks for what was pasted as soon as for what was typed, not at the caret's next blink.
func TestAPasteIsSearchedForAtOnce(t *testing.T) {
	ts := searchShell(t, image.Pt(1280, 800), 1, nil)
	ts.w.Send(key.Event{Name: "E", State: key.Press})
	ts.awaitSearch(t)
	ts.w.Advance(15 * time.Second) // the caret has stopped blinking
	ts.Replace("thusdt")
	ts.w.Frame()
	ts.awaitSearch(t)
	if got := ts.searches(); got[len(got)-1] != "ETHUSDT" {
		t.Errorf("%v after the paste, the searches are %q, want ETHUSDT last", searchPause, got)
	}
}
