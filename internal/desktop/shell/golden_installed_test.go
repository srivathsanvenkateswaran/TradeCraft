//go:build golden

package shell

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
)

// The poses of golden_cases_installed_test.go's scenes.
func init() {
	// About TradeCraft from the main menu, with a release's version and commit.
	goldenPoses["about"] = goldenScene{pose: func(t *testing.T, ts *testShell, s float32) {
		was := aboutVersion
		aboutVersion = func() string { return "0.1.0 (a1b2c3d4e5f6)" }
		t.Cleanup(func() { aboutVersion = was })
		press(t, ts.w, "Main menu")
		press(t, ts.w, "About TradeCraft")
		ts.w.Frame()
		ts.w.Move(1, 1) // the pointer away from the buttons
	}}
	// The notice that a newer release is out, at the window's bottom right.
	goldenPoses["update-notice"] = goldenScene{config: func(cfg *Config) { cfg.Desktop = (&fakeDesktop{}).hooks() },
		pose: func(t *testing.T, ts *testShell, s float32) {
			ts.ShowUpdate("0.2.0", nil)
			ts.w.Frame()
			ts.w.Move(1, 1)
		}}
	// The first run's window, as it opens.
	goldenPoses["firstrun"] = goldenScene{size: image.Pt(FirstRunWidth, FirstRunHeight), pose: func(t *testing.T, ts *testShell, s float32) {
		f := NewFirstRun(ts.th, FirstRunHooks{})
		ts.atop = func(gtx layout.Context) { f.Layout(gtx) }
		ts.w.Frame()
	}}
	// After an import whose earlier folder's keychain refused two keys.
	goldenPoses["firstrun-keys"] = goldenScene{size: image.Pt(FirstRunWidth, FirstRunHeight), pose: func(t *testing.T, ts *testShell, s float32) {
		woke := make(chan struct{}, 1)
		f := NewFirstRun(ts.th, FirstRunHooks{
			Pick: func() (string, error) { return "/Users/me/TradeCraft", nil },
			Import: func(string) (FirstRunImport, error) {
				return FirstRunImport{From: "/Users/me/TradeCraft", KeysToEnter: []string{"Tiingo", "Finnhub"}}, nil
			},
			Wake: func() { woke <- struct{}{} },
		})
		ts.atop = func(gtx layout.Context) { f.Layout(gtx) }
		ts.w.Frame()
		press(t, ts.w, firstRunImport)
		select {
		case <-woke:
		case <-time.After(5 * time.Second):
			t.Fatal("the import never answered")
		}
		ts.w.Frame()
		ts.w.Frame()
		ts.w.Move(1, 1)
	}}
}
