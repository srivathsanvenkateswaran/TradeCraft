package shell

import (
	"context"
	"errors"
	"image"
	"testing"
	"time"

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
