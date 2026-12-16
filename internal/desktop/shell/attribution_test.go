package shell

import (
	"image"
	"slices"
	"testing"

	"gioui.org/layout"

	"tradecraft/internal/providers"
)

// The words are the ones each provider declares, which its terms ask for as they are.
func TestAttributionIsTheDeclaredWords(t *testing.T) {
	for _, id := range []string{"coingecko", "fred"} {
		p := providers.Lookup(id)
		if p == nil {
			t.Fatalf("no provider %s", id)
		}
		d := providers.Declared(p)
		want := d.Terms.Attribution
		if want == "" {
			t.Fatalf("%s declares no attribution", id)
		}
		for _, source := range []string{id, d.Name} {
			if got := attributionFor(source); got != want {
				t.Errorf("attributionFor(%q) is %q, want %q", source, got, want)
			}
		}
	}
	// Binance Vision shows nothing, and neither does a source without terms of the kind.
	for _, source := range []string{"binance-vision", "Binance", "yahoo", ""} {
		if got := attributionFor(source); got != "" {
			t.Errorf("attributionFor(%q) is %q", source, got)
		}
	}
}

// Wherever CoinGecko's figures show, a line says so in its words and links to it. The watchlist's details,
// the heatmap and a coin's financials are later pull requests': each draws this line under what it shows.
func TestCoinGeckoAttributionWhereItsDataShows(t *testing.T) {
	var opened []string
	ts := openTestShellWith(t, "", &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) {
		c.OpenURL = func(u string) { opened = append(opened, u) }
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	var line attributionLine
	drawn := image.Point{}
	ts.below = func(gtx layout.Context) { drawn = line.Layout(ts.Shell, gtx, "CoinGecko").Size }
	ts.w.Frame()
	if drawn.Y == 0 {
		t.Fatal("the line draws nothing for CoinGecko")
	}
	if _, ok := ts.w.FindButton("Data provided by CoinGecko"); !ok {
		t.Fatal("the line doesn't say whose data it is")
	}
	press(t, ts.w, "Data provided by CoinGecko")
	ts.w.Frame()
	if want := []string{"https://www.coingecko.com/"}; !slices.Equal(opened, want) {
		t.Errorf("a click opened %q, want %q", opened, want)
	}
	// A source without such terms takes no room.
	ts.below = func(gtx layout.Context) { drawn = line.Layout(ts.Shell, gtx, "Binance").Size }
	ts.w.Frame()
	if drawn != (image.Point{}) {
		t.Errorf("the line takes %v for Binance", drawn)
	}
}
