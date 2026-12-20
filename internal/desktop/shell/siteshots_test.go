//go:build golden

package shell

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// The landing page's pictures of the app (site/img) are drawn here, from the shell on a snapshot of real bars
// (testdata/siteshots/snapshot.json, which build/siteshots takes through the app's own keyless sources), so
// that they show the app on real markets and hold nothing but TradeCraft. The snapshot is never committed, only
// the pictures are: git ignores the file, and a test that draws skips without it. To draw them again:
//
//	go run ./build/siteshots -out internal/desktop/shell/testdata/siteshots/snapshot.json
//	build/golden/run.sh -shots site/img          on the golden platform, as a release's are
//	build/golden/run.sh -shots site/img -here    on this machine's own renderer, without Docker
//
// Without -shots the test draws nothing: it checks that the committed files are the ones MANIFEST lists.
var shotsDir = flag.String("shots", "", "write the landing page's screenshots and their MANIFEST to this folder (from the repository's root unless absolute) instead of checking the committed ones")

// siteImgDir is the committed pictures, from this package's folder.
const siteImgDir = "../../../site/img"

// manifestFile lists each picture with its SHA-256 and what it shows.
const manifestFile = "MANIFEST"

// shotSnapshotFile is the snapshot the pictures are drawn from, from this package's folder and from the
// repository's root.
const (
	shotSnapshotFile = "testdata/siteshots/snapshot.json"
	shotSnapshotPath = "internal/desktop/shell/" + shotSnapshotFile
)

// siteShot is one picture of the page.
type siteShot struct {
	name   string // the file without its extension
	what   string // MANIFEST's words for it
	size   image.Point
	tokens theme.Tokens
	grid   bool // four charts, else one with its indicators and drawings
}

// shotScale is the device pixels per dp of every picture.
const shotScale = 2

var siteShots = []siteShot{
	{"app-dark", "BTCUSDT on 1h with volume, EMA 21 and RSI, a trend line under the rising lows and a Fib retracement of the last fall, the snapshot's nine symbols with their prices in the watchlist; dark",
		image.Pt(1440, 900), theme.Dark, false},
	{"app-light", "the same in the light theme", image.Pt(1440, 900), theme.Light, false},
	{"layout-dark", "four markets in one window: BTCUSDT on 1h, and AAPL, XAUUSD and SPY on 1D; dark", image.Pt(1440, 900), theme.Dark, true},
	{"web", "the scene of app-dark at 1,280 x 800, which the page shows inside a drawn browser frame",
		image.Pt(1280, 800), theme.Dark, false},
}

// shotSymbol is the chart of the single-chart pictures, and shotPane that chart: an EMA 21 and an RSI beside
// the volume.
const (
	shotSymbol = "BINANCE:BTCUSDT"
	shotPane   = `{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{"length":21}},{"uid":"r1","id":"rsi","params":{}}]}`
)

// shotGrid is the four charts of the layout's picture: four markets, each on the interval of its bars.
const shotGrid = `{"symbol":"BINANCE:BTCUSDT","tf":"1h"},{"symbol":"US:AAPL","tf":"1D"},{"symbol":"FX:XAUUSD","tf":"1D"},{"symbol":"US:SPY","tf":"1D"}`

// shotChart is one symbol of the snapshot: its bars on one interval, and where the app had them from.
type shotChart struct {
	Symbol, Tf, Provider string
	Notes                []string
	Bars                 []series.Candle
}

// shotSnapshot is the snapshot: when it was taken and its charts, in the watchlist's order.
type shotSnapshot struct {
	Taken  time.Time
	Charts []shotChart
}

// chart is the snapshot's bars of a symbol.
func (s shotSnapshot) chart(symbol string) (shotChart, bool) {
	for _, c := range s.Charts {
		if c.Symbol == symbol {
			return c, true
		}
	}
	return shotChart{}, false
}

// symbols is the watchlist of every picture: each symbol of the snapshot.
func (s shotSnapshot) symbols() []string {
	var out []string
	for _, c := range s.Charts {
		out = append(out, c.Symbol)
	}
	return out
}

// quotes is the watchlist's prices: each symbol's last close, and its change from the close a day before,
// which is 24 bars back on the hourly bars of a market that never closes and the bar before on daily ones.
func (s shotSnapshot) quotes() map[string]Quote {
	out := map[string]Quote{}
	for _, c := range s.Charts {
		back := 1
		if c.Tf == "1h" {
			back = 24
		}
		end, before := c.Bars[len(c.Bars)-1], c.Bars[len(c.Bars)-1-back]
		out[c.Symbol] = Quote{Price: end.Close, ChangePct: (end.Close/before.Close - 1) * 100}
	}
	return out
}

// loadShotSnapshot reads the snapshot, and skips the test where there is none: the file isn't in the
// repository. Each bar of the file is its time in seconds, open, high, low, close and volume.
func loadShotSnapshot(t *testing.T) shotSnapshot {
	t.Helper()
	raw, err := os.ReadFile(shotSnapshotFile)
	if errors.Is(err, fs.ErrNotExist) {
		t.Skipf("no snapshot to draw the page's pictures from, which is never committed: take one with go run ./build/siteshots -out %s", shotSnapshotPath)
	}
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Taken  time.Time `json:"taken"`
		Charts []struct {
			Symbol   string       `json:"symbol"`
			Tf       string       `json:"tf"`
			Provider string       `json:"provider"`
			Notes    []string     `json:"notes"`
			Bars     [][6]float64 `json:"bars"`
		} `json:"charts"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	snap := shotSnapshot{Taken: file.Taken.UTC()}
	for _, c := range file.Charts {
		out := shotChart{Symbol: c.Symbol, Tf: c.Tf, Provider: c.Provider, Notes: c.Notes}
		for _, b := range c.Bars {
			out.Bars = append(out.Bars, series.Candle{Time: int64(b[0]), Open: b[1], High: b[2], Low: b[3], Close: b[4], Volume: b[5]})
		}
		if len(out.Bars) < 2 {
			t.Fatalf("the snapshot has %d bars of %s", len(out.Bars), c.Symbol)
		}
		snap.Charts = append(snap.Charts, out)
	}
	return snap
}

// shotSwings is the swings of bars that the single chart's drawings stand on: the highest high of the last
// 200 bars, the lowest low after it, and the lowest low from 30 bars after that one on, which is the higher
// low the rise back made. The last 20 bars are left out of the last, so the line isn't drawn to the bar that
// is forming.
func shotSwings(t *testing.T, bars []series.Candle) (high, low, higherLow series.Candle) {
	t.Helper()
	from := max(0, len(bars)-200)
	hi, lo := from, 0
	for i := from; i < len(bars); i++ {
		if bars[i].High > bars[hi].High {
			hi = i
		}
	}
	lo = hi
	for i := hi; i < len(bars); i++ {
		if bars[i].Low < bars[lo].Low {
			lo = i
		}
	}
	if lo+30 >= len(bars)-20 || lo-hi < 20 {
		t.Fatalf("the snapshot's last 200 bars have their high at %d and the low after it at %d of %d: no fall and rise to draw on", hi, lo, len(bars))
	}
	next := lo + 30
	for i := next; i < len(bars)-20; i++ {
		if bars[i].Low < bars[next].Low {
			next = i
		}
	}
	if bars[next].Low <= bars[lo].Low {
		t.Fatalf("the low after the fall, %v, isn't under the next, %v", bars[lo].Low, bars[next].Low)
	}
	return bars[hi], bars[lo], bars[next]
}

// openShot brings the window of a picture up and lays out its last frame.
func openShot(t *testing.T, shot siteShot) *testShell {
	t.Helper()
	snap := loadShotSnapshot(t)
	panes, layout := shotPane, ""
	if shot.grid {
		panes, layout = shotGrid, `,"layout":"4"`
	}
	js := fmt.Sprintf(`{"panes":[%s]%s,"settings":{"theme":%q,"utc":true},"watchlists":{"Main":["%s"]},"activeWatchlist":"Main"}`,
		panes, layout, shot.tokens.Name, strings.Join(snap.symbols(), `","`))
	main, _ := snap.chart(shotSymbol)
	// The panel is wide enough for the longest ticker beside the three figures.
	ts := openTestShellWith(t, js, &memPrefs{b: []byte(`{"sideW":330}`)}, shot.size.Mul(shotScale), shotScale, func(f *fakeData, cfg *Config) {
		f.bars, f.provider = main.Bars, main.Provider
		f.providerBy, f.sources = map[string]string{}, map[string]Source{}
		for _, c := range snap.Charts {
			f.providerBy[c.Symbol] = c.Provider
			f.sources[c.Provider] = Source{OK: true}
		}
		f.answer = func(_ context.Context, symbol, tf string, _ int) ([]series.Candle, bool, error) {
			c, ok := snap.chart(symbol)
			if !ok || c.Tf != tf {
				return nil, false, fmt.Errorf("the snapshot has no %s on %s", symbol, tf)
			}
			return slices.Clone(c.Bars), false, nil
		}
		cfg.Now = func() time.Time { return snap.Taken }
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	waitForSources(t, ts)
	ts.setQuotes(snap.quotes())
	if shot.grid {
		waitForAll(t, ts)
		// The daily charts end at their last bar, with the last 90 in view: the room a chart leaves after it would
		// hold the next year's label, which the price scale cuts.
		for _, sl := range ts.slots {
			if d := sl.chart.Data(); d != nil && d.Tf == "1D" {
				sl.chart.FitTimeRange(d.Bars[max(0, len(d.Bars)-90)].Time, d.Bars[len(d.Bars)-1].Time)
			}
		}
		waitForAll(t, ts)
	} else {
		waitForStudies(t, ts)
		str := func(s string) *string { return &s }
		at := func(c series.Candle, price float64) state.Point {
			tm := float64(c.Time)
			return state.Point{Time: &tm, Price: &price}
		}
		// The retracement is of the fall from the last swing high to the low after it, and the trend line runs
		// under the two lows of the rise back.
		high, low, higherLow := shotSwings(t, main.Bars)
		// The retracement's own levels, 0 to 1: the extensions past the swing are off, so no band of theirs runs
		// up through the legend.
		var levels []state.FibLevel
		for _, l := range drawings.DefaultFibLevels() {
			value, on := l.Value, l.Visible && l.Value >= 0 && l.Value <= 1
			colour := fmt.Sprintf("#%02x%02x%02x", l.Color.R, l.Color.G, l.Color.B)
			levels = append(levels, state.FibLevel{Value: &value, Color: &colour, Visible: &on})
		}
		ts.editDrawings("create", func(list []state.Drawing) []state.Drawing {
			return append(list,
				state.Drawing{ID: str("s1"), Type: str("trend"), Color: str("#2962ff"), Points: []state.Point{at(low, low.Low), at(higherLow, higherLow.Low)}},
				state.Drawing{ID: str("s2"), Type: str("fib"), Color: str("#808080"), Points: []state.Point{at(high, high.High), at(low, low.Low)},
					Style: &state.Style{Levels: levels}})
		})
		// The view starts 100 bars before the fall: the levels' labels, which stand left of the retracement, are
		// then clear of the legend, and the rise that the fall followed is in the picture.
		ts.slots[0].chart.ShowTimeRange(high.Time-100*3600, main.Bars[len(main.Bars)-1].Time)
		waitForStudies(t, ts)
	}
	ts.w.Frame()
	return ts
}

// repoPath is path from the repository's root, unless it is absolute.
func repoPath(t *testing.T, path string) string {
	t.Helper()
	if filepath.IsAbs(path) {
		return path
	}
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(root, path)
}

func sumOf(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// TestSiteShots checks the committed pictures against MANIFEST: each file it lists is there with that
// SHA-256, every picture of siteShots is listed as a .png and a .jpg, and the folder has no other file. With
// -shots it draws them instead and writes them with a new MANIFEST.
func TestSiteShots(t *testing.T) {
	if *shotsDir != "" {
		writeSiteShots(t, repoPath(t, *shotsDir))
		return
	}
	raw, err := os.ReadFile(filepath.Join(siteImgDir, manifestFile))
	if err != nil {
		t.Fatalf("%v: draw the pictures with build/golden/run.sh -shots site/img", err)
	}
	listed := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 3 {
			t.Fatalf("MANIFEST has the line %q, which isn't a hash, a file and what it shows", line)
		}
		listed[f[1]] = f[0]
	}
	for _, shot := range siteShots {
		for _, ext := range []string{".png", ".jpg"} {
			if _, ok := listed[shot.name+ext]; !ok {
				t.Errorf("MANIFEST doesn't list %s", shot.name+ext)
			}
		}
	}
	for name, want := range listed {
		got, err := os.ReadFile(filepath.Join(siteImgDir, name))
		if err != nil {
			t.Error(err)
			continue
		}
		if sumOf(got) != want {
			t.Errorf("%s isn't the file MANIFEST lists: its SHA-256 is %s, not %s", name, sumOf(got), want)
		}
	}
	entries, err := os.ReadDir(siteImgDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if _, ok := listed[e.Name()]; !ok && e.Name() != manifestFile && !strings.HasPrefix(e.Name(), ".") {
			t.Errorf("site/img/%s isn't in MANIFEST", e.Name())
		}
	}
}

// writeSiteShots draws every picture into dir as a PNG and a JPEG of quality 85, and writes MANIFEST.
func writeSiteShots(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var list strings.Builder
	snap := loadShotSnapshot(t)
	fmt.Fprintf(&list, "# The landing page's pictures of TradeCraft. Each is the app's own window, drawn without a screen by\n"+
		"# TestSiteShots (internal/desktop/shell/siteshots_test.go) at %d device pixels per point, from a snapshot of\n"+
		"# real bars, taken once at %s (UTC) by build/siteshots through the app's own keyless\n"+
		"# sources. The clock, the prices and the watchlist of every picture are that moment's. The bars are not in\n"+
		"# the repository: %s is ignored by git. Draw the pictures again with\n"+
		"#     go run ./build/siteshots -out %[3]s\n"+
		"#     build/golden/run.sh -shots site/img\n"+
		"# The .jpg files are the same pictures at JPEG quality 85.\n"+
		"# Drawn on %s/%s.\n"+
		"#\n# The snapshot: symbol, interval, source, bars, and the UTC times of the first and the last bar\n",
		shotScale, snap.Taken.Format("2006-01-02 15:04:05"), shotSnapshotPath, runtime.GOOS, runtime.GOARCH)
	for _, c := range snap.Charts {
		at := func(b series.Candle) string { return time.Unix(b.Time, 0).UTC().Format("2006-01-02 15:04") }
		fmt.Fprintf(&list, "#     %s  %s  %s  %d  %s  %s\n", c.Symbol, c.Tf, c.Provider, len(c.Bars), at(c.Bars[0]), at(c.Bars[len(c.Bars)-1]))
	}
	list.WriteString("#\n# SHA-256, file, what it shows\n")
	for _, shot := range siteShots {
		ts := openShot(t, shot)
		img := goldentest.Render(t, ts.w.Ops(), shot.size.Mul(shotScale))
		var asPNG, asJPEG bytes.Buffer
		if err := png.Encode(&asPNG, img); err != nil {
			t.Fatal(err)
		}
		if err := jpeg.Encode(&asJPEG, img, &jpeg.Options{Quality: 85}); err != nil {
			t.Fatal(err)
		}
		for _, f := range []struct {
			ext string
			raw []byte
		}{{".png", asPNG.Bytes()}, {".jpg", asJPEG.Bytes()}} {
			path := filepath.Join(dir, shot.name+f.ext)
			if err := os.WriteFile(path, f.raw, 0o644); err != nil {
				t.Fatal(err)
			}
			t.Logf("wrote %s (%d bytes)", path, len(f.raw))
			fmt.Fprintf(&list, "%s  %s  %s\n", sumOf(f.raw), shot.name+f.ext, shot.what)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, manifestFile), []byte(list.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// otherNames is the names NOTICE lists the data's sources by, and the product the interface looks like.
var otherNames = []string{"binance", "bybit", "blofin", "coinbase", "kraken", "deriv", "nasdaq", "yahoo", "coingecko",
	"forex factory", "forexfactory", "tradingview"}

// A picture names a data source only as the app itself does for the bars it shows: the sources the snapshot's
// bars came from, in a chart's legend and the symbols' ids. No text names another exchange or provider, or
// TradingView, and none says the bars are generated or a made-up symbol's. The texts are the window's labels
// and what each chart's legend is made of.
func TestOnlyTheSnapshotsSourcesInTheShots(t *testing.T) {
	snap := loadShotSnapshot(t)
	from := map[string]bool{}
	for _, c := range snap.Charts {
		from[strings.ToLower(c.Provider)] = true
		from[strings.ToLower(strings.SplitN(c.Symbol, ":", 2)[0])] = true
	}
	names := slices.Clone(otherNames)
	for _, p := range providers.All() {
		names = append(names, strings.ToLower(p.ID()))
	}
	if len(names) == len(otherNames) {
		t.Fatal("no provider is registered")
	}
	names = append(names, "generated", "demo")
	var words []*regexp.Regexp
	for _, n := range names {
		words = append(words, regexp.MustCompile(`(^|[^a-z])`+regexp.QuoteMeta(n)+`($|[^a-z])`))
	}
	for _, shot := range siteShots {
		ts := openShot(t, shot)
		var texts []string
		for _, x := range ts.w.Texts() {
			texts = append(texts, x.Text)
		}
		if len(texts) < 20 {
			t.Fatalf("%s has only %d texts: the window didn't come up", shot.name, len(texts))
		}
		// The chart draws its legend itself, so its words aren't among the window's labels: the title is made
		// of the symbol, the interval and where the bars are from, and the notes are under it.
		for _, sl := range ts.slots {
			d := sl.chart.Data()
			if d == nil {
				t.Fatalf("a chart of %s has no bars", shot.name)
			}
			c, ok := snap.chart(d.Symbol)
			if !ok || d.Provider != c.Provider || d.Tf != c.Tf || len(d.Bars) != len(c.Bars) {
				t.Errorf("%s has a chart of %s on %s from %q with %d bars, which isn't the snapshot's", shot.name, d.Symbol, d.Tf, d.Provider, len(d.Bars))
			}
			texts = append(texts, d.Symbol, d.Tf, d.Provider)
			texts = append(texts, sl.chart.Notes...)
		}
		for _, x := range texts {
			for i, re := range words {
				if !from[names[i]] && re.MatchString(strings.ToLower(x)) {
					t.Errorf("%s says %q, which names %s", shot.name, x, names[i])
				}
			}
		}
		// The watchlist has every market of the snapshot, by its ticker.
		for _, sym := range snap.symbols() {
			ticker := sym[strings.Index(sym, ":")+1:]
			if !slices.ContainsFunc(texts, func(x string) bool { return x == sym || x == ticker }) {
				t.Errorf("%s's watchlist has no %s", shot.name, sym)
			}
		}
		if len(snap.Charts) < 6 {
			t.Errorf("the watchlist has %d symbols", len(snap.Charts))
		}
	}
}
