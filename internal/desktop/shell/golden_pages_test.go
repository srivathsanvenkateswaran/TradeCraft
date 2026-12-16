//go:build golden

package shell

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/text"

	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/market"
	"tradecraft/internal/state"
)

// pageXWindow is a page in a window of its own.
type pageXWindow struct {
	w    *kittest.Window
	pg   pages.Page
	host *kit.Host
}

// waitFor lays frames out until the page shows text: its answers come on goroutines of their own.
func (p *pageXWindow) waitFor(t *testing.T, text string) image.Rectangle {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		p.w.Frame()
		if r, ok := p.w.Find(text); ok {
			return r
		}
		if time.Now().After(deadline) {
			t.Fatalf("the page never showed %q", text)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// pageXScene is a scene of the page at addr, in all of the window: the picture is the page's window, which
// takes the shell's place, in the shell's theme and at its scale. pose is what the pointer does once the
// page shows ready.
func pageXScene(addr, ready string, pose func(t *testing.T, p *pageXWindow, s float32)) goldenScene {
	// A state of the scene's own, so that the screener shows what it shows where screens can be saved.
	return pageXSceneOn(addr, ready, func(*testShell) (market.Source, *state.State) { return &scrXMarket{}, &state.State{} }, pose)
}

// pageXSceneOn is pageXScene with the market and the state that of gives the scene's shell.
func pageXSceneOn(addr, ready string, of func(ts *testShell) (market.Source, *state.State), pose func(t *testing.T, p *pageXWindow, s float32)) goldenScene {
	return goldenScene{pose: func(t *testing.T, ts *testShell, s float32) {
		th := kit.NewTheme(ts.th.Tokens, text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection())))
		p := &pageXWindow{host: &kit.Host{}}
		th.Host = p.host
		src, st := of(ts)
		p.pg = pages.Open(pages.Env{Theme: th, Market: src, Now: ts.cfg.Now, Wake: func() {},
			View: func(fn func(*state.State)) { fn(st) }, Update: func(fn func(*state.State)) { fn(st) }}, addr)
		t.Cleanup(p.pg.Close)
		p.w = kittest.New(t, goldenSize.Mul(int(s)), s, func(gtx layout.Context) {
			p.pg.Layout(gtx)
			p.host.Layout(gtx, th)
		})
		p.waitFor(t, ready)
		if pose != nil {
			pose(t, p, s)
		}
		p.w.Frame()
		ts.w = p.w // what the picture is taken of
	}}
}

// pageXPress clicks the button with the name and lays out the frames that show what it did.
func (p *pageXWindow) press(t *testing.T, name string) {
	t.Helper()
	press(t, p.w, name)
	for range 3 {
		p.w.Frame()
	}
}

func init() {
	goldenPoses["screeners"] = goldenScene{config: func(cfg *Config) { cfg.Market = &scrXMarket{} },
		pose: func(t *testing.T, ts *testShell, s float32) {
			press(t, ts.w, screenersName)
			r := ts.scrXWait(t, "Microsoft Corporation")
			ts.w.Move(float32(r.Max.X)+120*s, float32(r.Min.Y)+4*s)
			ts.w.Frame()
		}}
	goldenPoses["page-screener"] = pageXScene("/screener/", "AAPL", func(t *testing.T, p *pageXWindow, s float32) {
		p.press(t, "Mkt cap")
		r, ok := p.w.Find("Mega")
		if !ok {
			t.Fatal("the Mkt cap pill's menu has no Mega")
		}
		p.w.Click(centre(r))
		p.waitFor(t, "AAPL")
		r, ok = p.w.FindButtonIn("Chg %", image.Rect(0, int(150*s), int(1280*s), int(800*s)))
		if !ok {
			t.Fatal("the table has no Chg % column")
		}
		p.w.Click(centre(r))
		r = p.waitFor(t, "MSFT")
		p.w.Move(float32(r.Max.X)+200*s, float32(r.Min.Y)+4*s)
	})
	goldenPoses["page-screener-crypto"] = pageXScene("/screener/crypto-pairs/", "BTCUSDT", func(t *testing.T, p *pageXWindow, s float32) {
		p.w.Move(900*s, 700*s)
	})
	goldenPoses["page-screener-filters"] = pageXScene("/screener/", "AAPL", func(t *testing.T, p *pageXWindow, s float32) {
		p.press(t, "Mkt cap")
		r, ok := p.w.Find("Mega")
		if !ok {
			t.Fatal("the Mkt cap pill's menu has no Mega")
		}
		p.w.Click(centre(r))
		p.waitFor(t, "AAPL")
		p.press(t, "Mkt cap ≥ 200B")
		r, _ = p.w.Find("Mid")
		p.w.Move(centre(r))
	})
	goldenPoses["page-heatmap"] = pageXScene("/heatmap/stock/", "Technology", func(t *testing.T, p *pageXWindow, s float32) {
		p.w.Move(300*s, 360*s)
		p.w.Frame()
	})
	goldenPoses["page-heatmap-crypto"] = pageXScene("/heatmap/crypto/", "BTC", func(t *testing.T, p *pageXWindow, s float32) {
		p.w.Move(1200*s, 60*s)
	})
}
