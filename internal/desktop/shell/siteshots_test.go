//go:build golden

package shell

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// The landing page's pictures of the app (site/img) are drawn here, from the shell on the generated bars as
// the symbol DEMO, so that they hold nothing but TradeCraft and anyone can draw them again:
//
//	build/golden/run.sh -shots site/img          on the golden platform, as a release's are
//	build/golden/run.sh -shots site/img -here    on this machine's own renderer, without Docker
//
// Without -shots the test draws nothing: it checks that the committed files are the ones MANIFEST lists.
var shotsDir = flag.String("shots", "", "write the landing page's screenshots and their MANIFEST to this folder (from the repository's root unless absolute) instead of checking the committed ones")

// siteImgDir is the committed pictures, from this package's folder.
const siteImgDir = "../../../site/img"

// manifestFile lists each picture with its SHA-256 and what it shows.
const manifestFile = "MANIFEST"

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
	{"app-dark", "one chart with volume, EMA 21 and RSI, a trend line and a Fib retracement, six generated symbols in the watchlist; dark",
		image.Pt(1440, 900), theme.Dark, false},
	{"app-light", "the same in the light theme", image.Pt(1440, 900), theme.Light, false},
	{"layout-dark", "four charts of DEMO in one window, on 1h, 2h, 4h and 1D; dark", image.Pt(1440, 900), theme.Dark, true},
	{"web", "the scene of app-dark at 1,280 x 800, which the page shows inside a drawn browser frame",
		image.Pt(1280, 800), theme.Dark, false},
}

// shotPane is the chart of the single-chart pictures: an EMA 21 and an RSI beside the volume.
const shotPane = `{"symbol":"DEMO","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{"length":21}},{"uid":"r1","id":"rsi","params":{}}]}`

// shotList is the watchlist of every picture: the chart's symbol and five more that are as made up. Their
// prices come from series generated like the fixture's, each from its own seed and first price.
var shotList = []string{"DEMO", "DEMO2", "DEMO3", "DEMO4", "DEMO5", "DEMO6"}

// shotQuotes is the watchlist's prices: DEMO's from the chart's bars, the others' from a day of generated
// hourly bars each.
func shotQuotes(bars []series.Candle) map[string]Quote {
	end, before := bars[len(bars)-1], bars[len(bars)-25]
	quotes := map[string]Quote{"DEMO": {Price: end.Close, ChangePct: (end.Close/before.Close - 1) * 100}}
	for i, first := range []float64{412.6, 1.0842, 68.35, 5210, 23.9} {
		p := fixture.Hourly
		p.Seed2, p.Count, p.Price, p.Gaps = uint64(100+i), 48, first, 0
		day := fixture.Synth(p)
		last := day[len(day)-1].Close
		quotes[shotList[i+1]] = Quote{Price: last, ChangePct: (last/day[len(day)-25].Close - 1) * 100}
	}
	return quotes
}

// shotGrid is the four charts of the layout's picture: one symbol on four intervals, in four chart types.
const shotGrid = `{"symbol":"DEMO","tf":"1h"},{"symbol":"DEMO","tf":"2h","type":"heikin"},{"symbol":"DEMO","tf":"4h","type":"area"},{"symbol":"DEMO","tf":"1D","type":"hollow"}`

// joined is bars joined into bars of step seconds, as a longer interval of the same series.
func joined(bars []series.Candle, step int64) []series.Candle {
	var out []series.Candle
	for _, b := range bars {
		at := b.Time - b.Time%step
		if n := len(out); n > 0 && out[n-1].Time == at {
			c := &out[n-1]
			c.High, c.Low, c.Close, c.Volume = max(c.High, b.High), min(c.Low, b.Low), b.Close, c.Volume+b.Volume
			continue
		}
		b.Time = at
		out = append(out, b)
	}
	return out
}

// last is the last n of bars, or all of them.
func last(bars []series.Candle, n int) []series.Candle {
	return bars[max(0, len(bars)-n):]
}

// openShot brings the window of a picture up and lays out its last frame.
func openShot(t *testing.T, shot siteShot) *testShell {
	t.Helper()
	all, err := fixture.Load()
	if err != nil {
		t.Fatal(err)
	}
	bars := last(all, defaultBars)
	panes, layout := shotPane, ""
	if shot.grid {
		panes, layout = shotGrid, `,"layout":"4"`
	}
	js := fmt.Sprintf(`{"panes":[%s]%s,"settings":{"theme":%q,"utc":true},"watchlists":{"Main":["%s"]},"activeWatchlist":"Main"}`,
		panes, layout, shot.tokens.Name, strings.Join(shotList, `","`))
	now := time.Unix(bars[len(bars)-1].Time, 0).Add(20 * time.Minute).UTC()
	ts := openTestShellWith(t, js, &memPrefs{}, shot.size.Mul(shotScale), shotScale, func(f *fakeData, cfg *Config) {
		f.bars, f.provider = bars, fixture.Provider
		f.tfBars = map[string][]series.Candle{
			"2h": last(joined(all, 2*3600), defaultBars),
			"4h": last(joined(all, 4*3600), defaultBars),
			"1D": last(joined(all, 86400), defaultBars),
		}
		f.sources = map[string]Source{fixture.Provider: {OK: true}}
		cfg.Now = func() time.Time { return now }
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	waitForSources(t, ts)
	ts.setQuotes(shotQuotes(bars))
	if shot.grid {
		waitForAll(t, ts)
	} else {
		waitForStudies(t, ts)
		str := func(s string) *string { return &s }
		at := func(c series.Candle, price float64) state.Point {
			tm := float64(c.Time)
			return state.Point{Time: &tm, Price: &price}
		}
		// The trend line runs over the fall before the retracement, which goes from the later bars' low to their high.
		view := bars[len(bars)-110:]
		lo, hi := view[0], view[0]
		for _, b := range view[:90] {
			if b.Low < lo.Low {
				lo = b
			}
			if b.High > hi.High {
				hi = b
			}
		}
		a, b := bars[len(bars)-138], bars[len(bars)-98]
		ts.editDrawings("create", func(list []state.Drawing) []state.Drawing {
			return append(list,
				state.Drawing{ID: str("s1"), Type: str("trend"), Color: str("#2962ff"), Points: []state.Point{at(a, a.High), at(b, b.High)}},
				state.Drawing{ID: str("s2"), Type: str("fib"), Color: str("#808080"), Points: []state.Point{at(lo, lo.Low), at(hi, hi.High)}})
		})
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
	fmt.Fprintf(&list, "# The landing page's pictures of TradeCraft. Each is the app's own window, drawn without a screen from\n"+
		"# the generated bars (internal/desktop/chart/fixture) as the symbol DEMO by TestSiteShots\n"+
		"# (internal/desktop/shell/siteshots_test.go), at %d device pixels per point. Draw them again with\n"+
		"#     build/golden/run.sh -shots site/img\n"+
		"# The .jpg files are the same pictures at JPEG quality 85.\n"+
		"# Drawn on %s/%s.\n"+
		"#\n# SHA-256, file, what it shows\n", shotScale, runtime.GOOS, runtime.GOARCH)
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

// otherNames is what no picture may say beside the providers' ids: the names NOTICE lists the data's sources
// by, and the product the interface looks like.
var otherNames = []string{"binance", "bybit", "blofin", "coinbase", "kraken", "deriv", "nasdaq", "yahoo", "coingecko",
	"forex factory", "forexfactory", "tradingview"}

// No text of a picture names an exchange, a data provider or TradingView: the page names providers only in
// its list of where the data comes from, and TradingView only in NOTICE's sentences. The texts are the
// window's labels and what each chart's legend is made of.
func TestNoProviderNameInTheShots(t *testing.T) {
	names := slices.Clone(otherNames)
	for _, p := range providers.All() {
		names = append(names, strings.ToLower(p.ID()))
	}
	if len(names) == len(otherNames) {
		t.Fatal("no provider is registered")
	}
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
			texts = append(texts, d.Symbol, d.Tf, d.Provider)
			texts = append(texts, sl.chart.Notes...)
		}
		said := false
		for _, x := range texts {
			said = said || strings.Contains(x, "DEMO")
			for i, re := range words {
				if re.MatchString(strings.ToLower(x)) {
					t.Errorf("%s says %q, which names %s", shot.name, x, names[i])
				}
			}
		}
		if !said {
			t.Errorf("%s doesn't say DEMO anywhere", shot.name)
		}
		// The watchlist isn't left with one row and an empty panel under it.
		for _, sym := range shotList {
			if !slices.Contains(texts, sym) {
				t.Errorf("%s's watchlist has no %s", shot.name, sym)
			}
		}
		if len(shotList) < 6 {
			t.Errorf("the watchlist has %d symbols", len(shotList))
		}
	}
}
