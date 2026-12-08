//go:build golden

package shell

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"sync"
	"testing"
	"time"

	"gioui.org/io/key"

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

// goldenScene is how a scene of goldenScenes is brought up.
type goldenScene struct {
	// pane is the pane's keys besides the symbol and the interval, each with a comma before it.
	pane string
	// size is the window in dp, goldenSize when zero; crop is the part of it in the picture, all when zero.
	size, crop image.Point
	// data changes what the data answers before the first load starts.
	data func(f *fakeData)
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
		f.err = errors.New("Binance didn't answer: Get \"https://api.binance.com/api/v3/klines\": dial tcp: lookup api.binance.com: no such host")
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
	"indicators-ma": {pose: func(t *testing.T, ts *testShell, s float32) {
		ts.awaitDefs(t, 1)
		press(t, ts.w, "Indicators")
		ts.w.Frame()
		ts.w.Type("ma")
		ts.w.Press(key.NameDownArrow, 0)
		ts.w.Press(key.NameDownArrow, 0)
	}},
}

// renderShell draws a case: the window on the fixture's bars as BINANCE:BTCUSDT on 1h, 20 minutes into the
// last bar as the chart's golden images are, in UTC, so that the axis says the same everywhere.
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
	js := fmt.Sprintf(`{"panes":[{"symbol":%q,"tf":%q%s}],"settings":{"theme":%q,"utc":true}}`,
		fixture.Symbol, fixture.Tf, scene.pane, gc.Tokens.Name)
	now := time.Unix(bars[len(bars)-1].Time, 0).Add(20 * time.Minute)
	ts := openTestShellWith(t, js, &memPrefs{}, size.Mul(gc.Scale), float32(gc.Scale), func(f *fakeData, cfg *Config) {
		f.bars, f.provider = bars, fixture.Provider
		f.sources = map[string]Source{fixture.Provider: {OK: true}}
		cfg.Now = func() time.Time { return now }
		if scene.data != nil {
			scene.data(f)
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
