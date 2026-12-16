package heatmap

import (
	"image"
	"math"
	"os"
	"testing"
	"time"

	"tradecraft/internal/market"
)

// heatPowerLaw is n values that fall as a power law, the largest first, as market caps do.
func heatPowerLaw(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = 1e12 / math.Pow(float64(i+1), 0.9)
	}
	return out
}

func heatOverlap(a, b rect) bool {
	const eps = 1e-6
	return a.X < b.X+b.W-eps && b.X < a.X+a.W-eps && a.Y < b.Y+b.H-eps && b.Y < a.Y+a.H-eps
}

// The tiles fill the rectangle: each has the share of the area that its value has of the sum, to 0.1%, none
// lies on another, and none reaches outside.
func TestSquarifyFillsTheRect(t *testing.T) {
	for _, values := range [][]float64{heatPowerLaw(500), {5, 3, 1, 1}, {7}, {4, 4, 4, 4, 4, 4, 4}, heatPowerLaw(37)} {
		r := rect{X: 10, Y: 20, W: 1280, H: 589}
		got := squarify(values, r)
		if len(got) != len(values) {
			t.Fatalf("%d tiles for %d values", len(got), len(values))
		}
		sum := 0.0
		for _, v := range values {
			sum += v
		}
		for i, g := range got {
			want := values[i] / sum * r.W * r.H
			if math.Abs(g.W*g.H-want) > want*0.001 {
				t.Errorf("%d values: tile %d has area %.3f, want %.3f", len(values), i, g.W*g.H, want)
			}
			if g.X < r.X-1e-6 || g.Y < r.Y-1e-6 || g.X+g.W > r.X+r.W+1e-6 || g.Y+g.H > r.Y+r.H+1e-6 || g.W <= 0 || g.H <= 0 {
				t.Errorf("%d values: tile %d at %+v is outside %+v", len(values), i, g, r)
			}
		}
		for i := range got {
			for j := i + 1; j < len(got); j++ {
				if heatOverlap(got[i], got[j]) {
					t.Fatalf("%d values: tiles %d %+v and %d %+v overlap", len(values), i, got[i], j, got[j])
				}
			}
		}
	}
	// Nothing to lay out, a value that isn't positive, and no room: no tile is made up.
	if got := squarify(nil, rect{W: 10, H: 10}); len(got) != 0 {
		t.Errorf("no values gave %v", got)
	}
	got := squarify([]float64{3, 0, -1, math.NaN()}, rect{W: 10, H: 10})
	if len(got) != 4 || got[0].W*got[0].H < 99.9 || got[1].W != 0 || got[2].W != 0 || got[3].W != 0 {
		t.Errorf("values that aren't positive got room: %v", got)
	}
	if got := squarify([]float64{1, 2}, rect{}); len(got) != 2 || got[0].W != 0 {
		t.Errorf("no room gave %v", got)
	}
}

// The tiles are near square: of 500 values from a power law none is three times as long as it is wide.
func TestSquarifyKeepsTilesNearSquare(t *testing.T) {
	worst := 0.0
	for _, g := range squarify(heatPowerLaw(500), rect{W: 1280, H: 589}) {
		worst = max(worst, max(g.W/g.H, g.H/g.W))
	}
	if worst >= 3 {
		t.Errorf("the worst tile is %.2f times as long as it is wide", worst)
	}
}

// heatTiles is n tiles in three sectors, the largest first.
func heatTiles(n int) []market.HeatTile {
	groups := []string{"Technology", "Energy", "Finance"}
	values := heatPowerLaw(n)
	out := make([]market.HeatTile, n)
	for i := range out {
		out[i] = market.HeatTile{Symbol: "US:T" + string(rune('A'+i%26)) + string(rune('A'+i/26%26)), Name: "Company", Group: groups[i%3],
			Size: values[i], Change: float64(i%9) - 4, Price: 10 + float64(i)}
	}
	return out
}

// With groups the sectors are laid out first, the one with the largest sum first, and each sector's tiles
// inside it under a strip with its name. Tiles are two apart.
func TestGroupsThenTiles(t *testing.T) {
	tiles := heatTiles(60)
	m := heatLayout(tiles, image.Pt(1280, 589), true, 21, 2)
	if len(m.Groups) != 3 || len(m.Boxes) != 60 {
		t.Fatalf("%d groups, %d tiles", len(m.Groups), len(m.Boxes))
	}
	sums := map[string]float64{}
	for _, tl := range tiles {
		sums[tl.Group] += tl.Size
	}
	for i, g := range m.Groups {
		if i > 0 && sums[g.Name] > sums[m.Groups[i-1].Name] {
			t.Errorf("the group %s comes after a smaller one", g.Name)
		}
		if g.Strip.Dy() != 21 || g.Strip.Min != g.R.Min || g.Strip.Dx() != g.R.Dx() {
			t.Errorf("the strip of %s is %v in %v", g.Name, g.Strip, g.R)
		}
		if !g.R.In(image.Rect(0, 0, 1280, 589)) {
			t.Errorf("the group %s at %v is outside the map", g.Name, g.R)
		}
	}
	byName := map[string]heatGroupBox{}
	for _, g := range m.Groups {
		byName[g.Name] = g
	}
	for i, b := range m.Boxes {
		g := byName[tiles[b.Tile].Group]
		if !b.R.In(g.R) || b.R.Min.Y < g.Strip.Max.Y {
			t.Errorf("tile %d at %v isn't in its group %v under the strip", b.Tile, b.R, g.R)
		}
		for _, o := range m.Boxes[i+1:] {
			if b.R.Inset(-1).Overlaps(o.R.Inset(-1)) && !b.R.Empty() && !o.R.Empty() {
				t.Fatalf("tiles %v and %v are less than 2 apart", b.R, o.R)
			}
		}
	}
	// Without groups the tiles have the whole map, the largest at the top left.
	u := heatLayout(tiles, image.Pt(1280, 589), false, 21, 2)
	if len(u.Groups) != 0 || len(u.Boxes) != 60 || u.Boxes[0].Tile != 0 || u.Boxes[0].R.Min != image.Pt(1, 1) {
		t.Errorf("ungrouped: %d groups, first %+v", len(u.Groups), u.Boxes[0])
	}
	// A map whose tiles have no sector is ungrouped whatever is asked: the crypto map.
	coins := []market.HeatTile{{Symbol: "BINANCE:BTCUSDT", Size: 9}, {Symbol: "BINANCE:ETHUSDT", Size: 3}}
	if c := heatLayout(coins, image.Pt(600, 400), true, 21, 2); len(c.Groups) != 0 || len(c.Boxes) != 2 {
		t.Errorf("tiles without sectors: %+v", c)
	}
}

// The tile's colour is one of seven steps, not a blend: TradingView's in the light theme (32.10).
func TestTheColourScale(t *testing.T) {
	hex := func(c interface{ RGBA() (r, g, b, a uint32) }) string {
		r, g, b, _ := c.RGBA()
		const digits = "0123456789abcdef"
		out := []byte("#")
		for _, v := range []uint32{r >> 8, g >> 8, b >> 8} {
			out = append(out, digits[v>>4], digits[v&15])
		}
		return string(out)
	}
	for change, want := range map[float64]string{
		-9: "#991f29", -3: "#991f29", -2.6: "#991f29", -2: "#f23645", -1.6: "#f23645", -1: "#f77c80", -0.6: "#f77c80",
		-0.4: "#c9c9c9", 0: "#c9c9c9", 0.4: "#c9c9c9", 0.6: "#42bd7f", 1: "#42bd7f", 1.4: "#42bd7f", 2: "#089950", 2.4: "#089950", 2.6: "#056636", 3: "#056636", 40: "#056636",
	} {
		if got := hex(colorFor(change, false)); got != want {
			t.Errorf("%+.1f%% is %s in the light theme, want %s", change, got, want)
		}
	}
	// The dark theme's are tradingview.com's too, read from its legend on 16 Dec 2026.
	for change, want := range map[float64]string{-3: "#f23645", -2: "#b22833", -1: "#801922", 0: "#303030", 1: "#1a3326", 2: "#056636", 3: "#089950"} {
		if got := hex(colorFor(change, true)); got != want {
			t.Errorf("%+.1f%% is %s in the dark theme, want %s", change, got, want)
		}
	}
	// The dark theme has seven steps of its own, and the same ones for the same changes.
	seen := map[string]bool{}
	for _, change := range []float64{-3, -2, -1, 0, 1, 2, 3} {
		seen[hex(colorFor(change, true))] = true
	}
	if len(seen) != 7 || colorFor(1.2, true) != colorFor(1, true) || colorFor(0, true) == colorFor(0, false) {
		t.Errorf("the dark theme's steps are %v", seen)
	}
	// The crypto map's steps are at 3, 8 and 13 percent.
	for change, want := range map[float64]float64{1: 0, 2: 3, 5: 3, 6: 8, 10: 8, 11: 13, 50: 13, -4: -3, -9: -8, -20: -13} {
		if heatColor(change, heatStops("crypto"), false) != heatColor(want, heatStops("crypto"), false) {
			t.Errorf("a coin's %+.0f%% isn't in the step of %+.0f%%", change, want)
		}
	}
	if heatColor(5, heatStops("crypto"), false) != colorFor(1, false) {
		t.Error("the crypto map's first step up isn't the stock map's")
	}
	if got := heatLegend(heatStops("us")); got != [7]string{"−3%", "−2%", "−1%", "0%", "1%", "2%", "3%"} {
		t.Errorf("the legend is %v", got)
	}
	if got := heatLegend(heatStops("crypto")); got != [7]string{"−13%", "−8%", "−3%", "0%", "3%", "8%", "13%"} {
		t.Errorf("the crypto legend is %v", got)
	}
}

// The layout of 500 tiles in sectors (overview, "Performance budgets": under 4 ms on the reference Mac).
func TestTheTreemapLaysOutFiveHundredTiles(t *testing.T) {
	env := os.Getenv("TRADECRAFT_PERF_BUDGET")
	if env == "" {
		t.Skip(`TRADECRAFT_PERF_BUDGET isn't set to "ci" or "mac"`)
	}
	bound, ok := map[string]time.Duration{"mac": 4 * time.Millisecond, "ci": 8 * time.Millisecond}[env]
	if !ok {
		t.Fatalf(`TRADECRAFT_PERF_BUDGET is %q, not "ci" or "mac"`, env)
	}
	tiles := heatTiles(500)
	var worst time.Duration
	for range 20 {
		start := time.Now()
		m := heatLayout(tiles, image.Pt(2560, 1178), true, 42, 4)
		worst = max(worst, time.Since(start))
		if len(m.Boxes) != 500 {
			t.Fatalf("%d tiles", len(m.Boxes))
		}
	}
	t.Logf("laying out 500 tiles takes %v at most, of %v", worst, bound)
	if worst > bound {
		t.Errorf("laying out 500 tiles takes %v, over %v", worst, bound)
	}
}
