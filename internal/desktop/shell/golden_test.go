//go:build golden

package shell

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"maps"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/series"
)

// goldenSize is the window of the golden images, in dp: the size tradingview.com is measured at.
var goldenSize = image.Pt(1280, 800)

// goldenBars is the fixture's last 3,000 bars, which is what the shell asks for.
var goldenBars = sync.OnceValues(func() ([]series.Candle, error) {
	bars, err := fixture.Load()
	if err != nil {
		return nil, err
	}
	return bars[len(bars)-defaultBars:], nil
})

// goldenLists is the watchlists of the watchlist's scenes, as more keys of the state, and goldenQuotes
// their prices: some up, some down, one unchanged, one symbol without a quote, and prices of every size.
const goldenLists = `,"watchlists":{"Main":["BINANCE:BTCUSDT","BINANCE:ETHUSDT","US:AAPL","US:NVDA","FX:EURUSD","BINANCE:SHIBUSDT","US:SPY"],"Swing":["BINANCE:DOGEUSDT","US:TSLA"]},"activeWatchlist":"Main"`

var goldenQuotes = map[string]Quote{
	"BINANCE:BTCUSDT": {Price: 47884.32, ChangePct: 3.14}, "BINANCE:ETHUSDT": {Price: 1457.9, ChangePct: 1.89},
	"US:AAPL": {Price: 349.46, ChangePct: 1.04}, "US:NVDA": {Price: 131.2, ChangePct: 0},
	"FX:EURUSD": {Price: 1.08645, ChangePct: -0.06}, "BINANCE:SHIBUSDT": {Price: 0.00002314, ChangePct: -10.36},
	"BINANCE:DOGEUSDT": {Price: 0.3141, ChangePct: 7.34}, "US:TSLA": {Price: 368.12, ChangePct: -10.36},
}

// goldenScene is how a scene of goldenScenes is brought up.
type goldenScene struct {
	// pane is the pane's keys besides the symbol and the interval, each with a comma before it, and state
	// the state's besides the panes and the settings.
	pane, state string
	// panes is the panes after the first, each with a comma before it: the other charts of a grid.
	panes string
	// size is the window in dp, goldenSize when zero; crop is the part of it in the picture, all when zero.
	size, crop image.Point
	// data changes what the data answers before the first load starts.
	data func(f *fakeData)
	// config changes the shell's Config before it is made: the desktop's hooks, and the system it is on.
	config func(cfg *Config)
	// stillLoading is whether the scene starts at the window's first frame, with the first load running.
	// The others start after the load has ended and the data sources have answered.
	stillLoading bool
	// pose is what the pointer and the keys do before the picture is taken. s is the px per dp.
	pose func(t *testing.T, ts *testShell, s float32)
}

// settingsPane is the pane of the settings' scenes: an RSI whose line is one of the palette's colours.
const settingsPane = `,"indicators":[{"uid":"r1","id":"rsi","params":{},"colors":{"value":"#7e57c2"}}]`

// studiesPane is the pane of the scene with indicators on the chart: an EMA 21 and an RSI as it is added.
const studiesPane = `,"indicators":[{"uid":"e1","id":"ema","params":{"length":21}},{"uid":"r1","id":"rsi","params":{}}]`

var goldenPoses = map[string]goldenScene{
	"": {},
	// The pointer has rested on the 15 minutes' button for a second.
	"header": {crop: image.Pt(1280, 84), pose: func(t *testing.T, ts *testShell, s float32) {
		x, y := centre(button(t, ts.w, "15m"))
		ts.w.Move(x, y)
		ts.w.Advance(time.Second)
	}},
	// The wheel has moved the header 60 dp to the left, and the pointer is on an interval's button.
	"header-narrow": {size: image.Pt(300, 400), crop: image.Pt(300, 46), pose: func(t *testing.T, ts *testShell, s float32) {
		ts.w.Move(150*s, 19*s)
		ts.w.Scroll(150*s, 19*s, 60*s, 0)
		x, y := centre(button(t, ts.w, "5m"))
		ts.w.Move(x, y)
	}},
	"menu": {pose: func(t *testing.T, ts *testShell, s float32) {
		press(t, ts.w, "Main menu")
		x, y := centre(button(t, ts.w, "Help"))
		ts.w.Move(x, y)
	}},
	// The pointer is on a row that isn't starred, left of its star, which shows as an outline.
	"intervals": {pose: func(t *testing.T, ts *testShell, s float32) {
		press(t, ts.w, "Chart interval")
		x, y := centre(button(t, ts.w, "30 minutes"))
		ts.w.Move(x-20*s, y)
	}},
	"types": {pane: `,"type":"heikin"`, pose: func(t *testing.T, ts *testShell, s float32) {
		press(t, ts.w, "Heikin Ashi")
		x, y := centre(button(t, ts.w, "Line"))
		ts.w.Move(x, y)
	}},
	"search": {
		data: func(f *fakeData) {
			f.search = func(_ context.Context, q string) ([]Symbol, error) {
				if q == "ETH" {
					return ethResults, nil
				}
				return nil, nil
			}
		},
		pose: func(t *testing.T, ts *testShell, s float32) {
			ts.openTyped(t, "eth")
			ts.w.Press(key.NameDownArrow, 0)
			ts.w.Press(key.NameDownArrow, 0)
		},
	},
	"interval": {pose: func(t *testing.T, ts *testShell, s float32) {
		ts.w.Press("4", 0)
		ts.w.Type("h")
	}},
	"interval-invalid": {pose: func(t *testing.T, ts *testShell, s float32) {
		ts.w.Press("4", 0)
		ts.w.Type("x")
	}},
	"empty": {data: func(f *fakeData) { f.bars = nil }},
	// Its data source says so too, which the dot at the header's right end shows.
	"failed": {data: func(f *fakeData) {
		f.sources = map[string]Source{fixture.Provider: {Error: "no such host"}}
		f.err = errors.New("The data source didn't answer: Get \"https://data.example/klines\": dial tcp: lookup data.example: no such host")
	}},
	// A click hides the button's tooltip until the pointer has left it, so the pointer comes back.
	"side-closed": {pose: func(t *testing.T, ts *testShell, s float32) {
		press(t, ts.w, railName)
		x, y := centre(button(t, ts.w, railName))
		ts.w.Move(x-200*s, y+200*s)
		ts.w.Move(x, y)
		ts.w.Advance(time.Second)
	}},
	"side-hider": {pose: func(t *testing.T, ts *testShell, s float32) {
		ts.dragStrip(s, -120, 2, false)
		x, y := centre(button(t, ts.w, hiderName))
		ts.w.Move(x, y)
	}},
	"watchlist-menu": {state: goldenLists, pose: func(t *testing.T, ts *testShell, s float32) {
		ts.setQuotes(goldenQuotes)
		press(t, ts.w, "Chg%")
		ts.openListMenu(t)
		r, _ := findIn(ts.w, ts.watchlist.menu.Rect(), "Rename")
		ts.w.Move(centre(r))
	}},
	"watchlist-dialog": {state: goldenLists + `,"watchlistShowAll":true`, pose: func(t *testing.T, ts *testShell, s float32) {
		ts.setQuotes(goldenQuotes)
		ts.pickList(t, "Create new list…")
		ts.w.Frame()
		ts.w.Type("Earnings")
	}},
	// BTCUSDT's price rose from 47,884.32 half a second ago: its digits from the changed one are coloured.
	// The chart's symbol, BTCUSDT, has the line around its row; the pointer is on ETHUSDT's. Without
	// SHIBUSDT's eight decimals the numbers leave room for the Chg column.
	"watchlist": {state: strings.Replace(goldenLists, `"BINANCE:SHIBUSDT",`, "", 1), pose: func(t *testing.T, ts *testShell, s float32) {
		ts.setQuotes(goldenQuotes)
		risen := maps.Clone(goldenQuotes)
		risen["BINANCE:BTCUSDT"] = Quote{Price: 47912.65, ChangePct: 3.2}
		ts.setQuotes(risen)
		ts.w.Advance(wlFlashDelay)
		ts.w.Move(centre(ts.rowOf(t, "ETHUSDT")))
	}},
	// SPY is dragged over the upper half of ETHUSDT's row: the mark is between BTCUSDT and ETHUSDT.
	"watchlist-all": {state: goldenLists + `,"watchlistShowAll":true`, pose: func(t *testing.T, ts *testShell, s float32) {
		ts.setQuotes(goldenQuotes)
		ts.startDrag(t, "SPY", upper(ts.rowOf(t, "ETHUSDT")))
	}},
	// 3M is on the fixture's interval, 1h, so its range is shown without another load. The chart is 20
	// minutes into its last bar, so the clock has its seconds.
	"bottom": {pose: func(t *testing.T, ts *testShell, s float32) {
		press(t, ts.w, "3M")
		x, y := centre(button(t, ts.w, "6M"))
		ts.w.Move(x, y)
		ts.w.Advance(time.Second)
	}},
	// A click hides the tab's tooltip until the pointer has left it: the tab is marked and under the pointer.
	"bottom-marked": {pose: func(t *testing.T, ts *testShell, s float32) {
		press(t, ts.w, "3M")
	}},
	"bottom-zones": {pose: func(t *testing.T, ts *testShell, s float32) {
		press(t, ts.w, clockName)
		r, _ := findIn(ts.w, ts.bottom.zoneMenu.Rect(), "(UTC+5:30) "+localZoneName)
		ts.w.Move(centre(r))
	}},
	"bottom-narrow": {size: image.Pt(360, 500), pose: func(t *testing.T, ts *testShell, s float32) {
		press(t, ts.w, moreRangesName)
		r, _ := findIn(ts.w, ts.bottom.rangeMenu.Rect(), "1 year in 1 day intervals")
		ts.w.Move(centre(r))
	}},
	"goto": {pose: func(t *testing.T, ts *testShell, s float32) {
		ts.openGoToByKey(t)
		ts.w.Frame()
		// The fixture's today is 6 December 2026.
		first := ts.today().AddDate(0, 0, 1-ts.today().Day())
		press(t, ts.w, first.AddDate(0, 0, 1).Format("Monday 2 January 2006"))
		ts.w.Frame()
		ts.w.Move(centre(button(t, ts.w, first.AddDate(0, 0, 3).Format("Monday 2 January 2006"))))
	}},
	"goto-range": {pose: func(t *testing.T, ts *testShell, s float32) {
		ts.openGoToByKey(t)
		ts.w.Frame()
		r, _ := ts.w.Find("Custom range")
		ts.w.Click(centre(r))
		ts.w.Frame()
		ts.w.Frame()
		ts.w.Move(centre(button(t, ts.w, "Previous month")))
	}},
	"chart-settings": {pose: func(t *testing.T, ts *testShell, s float32) {
		ts.cfg.DataDir = "/Users/me/TradeCraft/data"
		press(t, ts.w, settingsName)
		ts.w.Frame()
		ts.w.Move(centre(button(t, ts.w, "Canvas")))
	}},
	"chart-settings-status": {pose: func(t *testing.T, ts *testShell, s float32) {
		press(t, ts.w, settingsName)
		ts.w.Frame()
		ts.section(t, "Status line")
		press(t, ts.w, "Volume")
	}},
	"chart-settings-canvas": {pose: func(t *testing.T, ts *testShell, s float32) {
		press(t, ts.w, settingsName)
		ts.w.Frame()
		ts.section(t, "Canvas")
		press(t, ts.w, "Horizontal grid lines")
		ts.retype(t, "Top", "Bottom", "30")
	}},
	// Half a second into the load, so that the dots are at three different points of their pulse.
	"loading": {
		stillLoading: true,
		data:         func(f *fakeData) { f.blocked = make(chan error, 1) },
		pose:         func(t *testing.T, ts *testShell, s float32) { ts.w.Advance(500 * time.Millisecond) },
	},
	"indicators": {pose: func(t *testing.T, ts *testShell, s float32) {
		ts.awaitDefs(t, 1)
		press(t, ts.w, "Indicators")
		ts.w.Frame()
		r, _ := ts.w.Find("Aroon")
		ts.w.Move(centre(r))
	}},
	"settings": {pane: settingsPane, pose: func(t *testing.T, ts *testShell, s float32) {
		waitForStudies(t, ts)
		settingsOf(t, ts, "r1")
		x, y := fieldOf(t, ts, "Length")
		ts.w.Move(x, y)
		ts.w.Frame()
		ts.w.Move(centre(button(t, ts.w, "Increase")))
	}},
	"settings-style": {pane: settingsPane, pose: func(t *testing.T, ts *testShell, s float32) {
		waitForStudies(t, ts)
		settingsOf(t, ts, "r1")
		press(t, ts.w, "Style")
	}},
	"settings-palette": {pane: settingsPane, pose: func(t *testing.T, ts *testShell, s float32) {
		waitForStudies(t, ts)
		settingsOf(t, ts, "r1")
		press(t, ts.w, "Style")
		ts.w.Frame()
		press(t, ts.w, "RSI colour")
		ts.w.Frame()
		ts.w.Move(centre(button(t, ts.w, "#ff9800")))
	}},
	// The pointer is on the EMA's name, which shows the row's buttons.
	"studies": {pane: studiesPane, pose: func(t *testing.T, ts *testShell, s float32) {
		waitForStudies(t, ts)
		r := ts.regions.chart
		ts.w.Move(float32(r.Min.X)+30*s, float32(r.Min.Y)+60*s) // the third row: the title, the volume, the EMA
	}},
	// L is on and under the pointer, which has rested there: its tooltip shows. A is on.
	"scale": {pane: studiesPane + `,"log":true`, pose: func(t *testing.T, ts *testShell, s float32) {
		waitForStudies(t, ts)
		ts.w.Move(ts.scaleButton(t, 0, chart.ScaleLog))
		ts.w.Advance(time.Second)
	}},
	// A click hides the tooltip: the pane's A is off and under the pointer, its L off.
	"scale-pane": {pane: studiesPane, pose: func(t *testing.T, ts *testShell, s float32) {
		waitForStudies(t, ts)
		ts.w.Click(ts.scaleButton(t, 1, chart.ScaleAuto))
	}},
	"indicators-ma": {pose: func(t *testing.T, ts *testShell, s float32) {
		ts.awaitDefs(t, 1)
		press(t, ts.w, "Indicators")
		ts.w.Frame()
		ts.w.Type("ma")
		ts.w.Press(key.NameDownArrow, 0)
		ts.w.Press(key.NameDownArrow, 0)
	}},
}

// goldenSymbol is the symbol of the images' chart. The fixture's bars are generated and the window on them shows
// fixture.Symbol, DEMO, but the images keep a symbol that is in the watchlists and has a base asset, so that the
// selected row's outline and the legend's volume row are as before.
const goldenSymbol = "BINANCE:BTCUSDT"

// renderShell draws a case: the window on the fixture's bars as BINANCE:BTCUSDT on 1h, 20 minutes into the
// last bar as the chart's golden images are, in UTC, so that the axis says the same everywhere. The
// shell's clock is in a zone of its own, five and a half hours ahead, which only the clock's menu shows.
func renderShell(t *testing.T, gc goldenCase) *image.RGBA {
	t.Helper()
	scene, ok := goldenPoses[gc.Scene]
	if !ok {
		t.Fatalf("the scene %q has no pose", gc.Scene)
	}
	bars, err := goldenBars()
	if err != nil {
		t.Fatal(err)
	}
	size := goldenSize
	if scene.size != (image.Point{}) {
		size = scene.size
	}
	js := fmt.Sprintf(`{"panes":[{"symbol":%q,"tf":%q%s}%s],"settings":{"theme":%q,"utc":true}%s}`,
		goldenSymbol, fixture.Tf, scene.pane, scene.panes, gc.Tokens.Name, scene.state)
	now := time.Unix(bars[len(bars)-1].Time, 0).Add(20 * time.Minute).In(time.FixedZone("", 5*3600+1800))
	ts := openTestShellWith(t, js, &memPrefs{}, size.Mul(gc.Scale), float32(gc.Scale), func(f *fakeData, cfg *Config) {
		f.bars, f.provider = bars, fixture.Provider
		f.sources = map[string]Source{fixture.Provider: {OK: true}}
		cfg.Now = func() time.Time { return now }
		if scene.data != nil {
			scene.data(f)
		}
		if scene.config != nil {
			scene.config(cfg)
		}
	})
	if !scene.stillLoading {
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		waitForSources(t, ts)
	}
	if scene.pose != nil {
		scene.pose(t, ts, float32(gc.Scale))
	}
	ts.w.Frame()
	img := goldentest.Render(t, ts.w.Ops(), size.Mul(gc.Scale))
	if scene.crop == (image.Point{}) {
		return img
	}
	part := image.NewRGBA(image.Rectangle{Max: scene.crop.Mul(gc.Scale)})
	draw.Draw(part, part.Rect, img, image.Point{}, draw.Src)
	return part
}

// TestGolden compares the window in every scene with its golden images. With -golden-local it writes them
// to look at instead.
//
//	GOLDEN_OUT=/tmp/out go test -tags golden ./internal/desktop/shell -run TestGolden -golden-local
func TestGolden(t *testing.T) {
	goldentest.Require(t)
	for _, gc := range committedCases() {
		t.Run(gc.Name, func(t *testing.T) {
			goldentest.Check(t, goldenDir, gc.Name, renderShell(t, gc))
		})
	}
}

// Every scene has its pose and every pose its scene, so that neither list has one the other doesn't draw.
func TestGoldenScenesHavePoses(t *testing.T) {
	for _, scene := range goldenScenes {
		if _, ok := goldenPoses[scene]; !ok {
			t.Errorf("the scene %q has no pose", scene)
		}
	}
	if len(goldenPoses) != len(goldenScenes) {
		t.Errorf("%d poses for %d scenes", len(goldenPoses), len(goldenScenes))
	}
}
