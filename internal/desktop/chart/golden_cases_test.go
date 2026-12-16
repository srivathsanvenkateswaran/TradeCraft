package chart

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/desktop/chart/scale"
)

// The list of golden images is here and not with the rest of the golden test, so that every run of the
// tests checks that they are the ones in testdata (golden_test.go has the golden build tag).

const goldenDir = "testdata/golden"

// goldenCase is one golden image.
type goldenCase struct {
	Name     string // the file name without its extension
	Type     Type
	Theme    Theme
	Scale    float32
	Conv     scale.Conv // only its Mode: the chart works out the rest from the bars in view
	Inverted bool
	// Legend is for the legend with indicators: the chart has the studies of legendStudies and a note, and
	// the pointer is on the first row's Settings button instead of on the plot.
	Legend bool
	// Markers is for indicators' markers and bar colours: the chart has the studies of markerGoldenStudies.
	Markers bool
	// Profile is for a volume profile: "visible", "sessions" or "fixed", the study of profileGoldenStudy.
	Profile string
	// Engine is for candles with indicators as the engine computes them on the fixture: "ema-rsi" or
	// "macd-bb", the studies of engineGoldenStudies. The crosshair is in the first indicator pane.
	Engine string
	// Drawings is for Trendlines on candles: the drawings of drawingsGolden.
	Drawings bool
	// Selected has the first of them selected, with its second handle under the pointer: its handles, the
	// ring and the marks on the axes.
	Selected bool
	// Lines is for the line tools: the drawings of linesGolden's scene of that name.
	Lines string
	// Controls is for the chart's own controls (PR 10): "plus-button", "nav-buttons", "hold-tip" or
	// "panes-resized", posed as golden_controls_test.go says.
	Controls string
	// Boxes is for Rectangle, the ranges, Measure and Zoom in: boxesGolden's scene of that name.
	Boxes string
	// Levels is for the Parallel channel and the Fib retracement: levelsGolden's scene of that name.
	Levels string
	// Positions is for Long and Short position: positionsGolden's scene of that name.
	Positions string
	// Texts is for Text, Note and the text on lines: textsGolden's scene of that name.
	Texts string
	// Stage3 is for stage 3's scenes of one chart (golden_cases_stage3_test.go), posed as golden_stage3_test.go
	// says.
	Stage3 string
	// Layers is the name of a scene of stage 4's chart layers ("price-lines", "trade-marks"), and Pose what
	// brings it up: it is called on the chart after a first layout, which gives it a frame to place things
	// by, and the picture is the layout after it. A later pull request adds its scenes from a file of its
	// own, as golden_cases_layers_test.go does, with addGoldenCases.
	Layers string
	Pose   func(c *Chart)
}

// committedCases is the golden images in testdata/golden: every chart type in both themes at 1× and
// 2×, candles in each of the price axis' other modes and upside down, candles with indicators for
// the legend's rows in both themes at 1× and 2×, and candles and hollow candles with indicators' markers and
// bar colours in both themes at 1× and 2×, candles with each of the three volume profiles in both
// themes at 1× and 2×, and candles with an EMA and an RSI, and with Bollinger Bands and a MACD, as the
// engine computes them, in both themes at 1× and 2×, and what other files add (addGoldenCases): the drawing
// layer's in golden_cases_draw_test.go.
//
// The plan's candles-markers-vpvr has no images of its own: markers-candles has the arrows with "Cross up"
// and "Cross down" that MA Cross gives, and profile-visible the visible range's profile.
func committedCases() []goldenCase {
	cases := goldenCases(Types[:]...)
	for _, v := range []struct {
		name     string
		mode     scale.Mode
		inverted bool
	}{{"log", scale.Log, false}, {"percent", scale.Percent, false}, {"indexed", scale.Indexed, false}, {"inverted", scale.Normal, true}} {
		cases = append(cases, goldenCase{
			Name: "candles-dark-2x-" + v.name, Type: Candles, Theme: Dark, Scale: 2,
			Conv: scale.Conv{Mode: v.mode}, Inverted: v.inverted,
		})
	}
	for _, gc := range goldenCases(Candles) {
		gc.Name, gc.Legend = strings.Replace(gc.Name, Candles.ID(), "legend", 1), true
		cases = append(cases, gc)
	}
	for _, gc := range goldenCases(Candles, HollowCandles) {
		gc.Name, gc.Markers = "markers-"+gc.Name, true
		cases = append(cases, gc)
	}
	for _, kind := range []string{"visible", "sessions", "fixed"} {
		for _, gc := range goldenCases(Candles) {
			gc.Name, gc.Profile = "profile-"+kind+"-"+strings.TrimPrefix(gc.Name, Candles.ID()+"-"), kind
			cases = append(cases, gc)
		}
	}
	for _, kind := range []string{"ema-rsi", "macd-bb"} {
		for _, gc := range goldenCases(Candles) {
			gc.Name, gc.Engine = strings.Replace(gc.Name, Candles.ID(), Candles.ID()+"-"+kind, 1), kind
			cases = append(cases, gc)
		}
	}
	return append(cases, addedCases...)
}

// addedCases is the cases that other files add from their init (addGoldenCases): a stage's own images in a
// file of its own.
var addedCases []goldenCase

// addGoldenCases adds golden images to committedCases.
func addGoldenCases(cases ...goldenCase) { addedCases = append(addedCases, cases...) }

// goldenCases is each of types in both themes at 1× and 2×.
func goldenCases(types ...Type) []goldenCase {
	var cases []goldenCase
	for _, typ := range types {
		for _, th := range []struct {
			name  string
			theme Theme
		}{{"dark", Dark}, {"light", Light}} {
			for _, s := range []float32{1, 2} {
				cases = append(cases, goldenCase{
					Name: fmt.Sprintf("%s-%s-%gx", typ.ID(), th.name, s), Type: typ, Theme: th.theme, Scale: s,
				})
			}
		}
	}
	return cases
}

// Each case has its golden image, and there are no others: one that is left over would look as if it was
// still compared with something.
func TestGoldenFilesAreTheCommittedCases(t *testing.T) {
	var want []string
	for _, gc := range committedCases() {
		if want = append(want, gc.Name+".png"); slices.Index(want, gc.Name+".png") != len(want)-1 {
			t.Errorf("two cases are called %s", gc.Name)
		}
	}
	entries, err := os.ReadDir(goldenDir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") { // Finder leaves a .DS_Store
			continue
		}
		if got = append(got, e.Name()); !slices.Contains(want, e.Name()) {
			t.Errorf("%s/%s is of no case", goldenDir, e.Name())
		}
	}
	for _, name := range want {
		if !slices.Contains(got, name) {
			t.Errorf("there is no %s/%s", goldenDir, name)
		}
	}
}
