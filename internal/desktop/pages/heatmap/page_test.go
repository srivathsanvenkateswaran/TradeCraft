package heatmap

import (
	"context"
	"image"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/text"

	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/market"
	"tradecraft/internal/series"
)

// heatFake is a market whose heatmaps are tiles in memory. It never reaches a network.
type heatFake struct {
	market.Source

	mu      sync.Mutex
	pages   map[string]market.HeatmapPage // by market
	queries []market.HeatmapQuery
}

func (f *heatFake) Heatmap(_ context.Context, q market.HeatmapQuery) (market.HeatmapPage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queries = append(f.queries, q)
	return f.pages[q.Market], nil
}

func (f *heatFake) asked() []market.HeatmapQuery {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.queries)
}

// heatUS is the US map as the host answers it: tiles in sectors, the sentence about the 500 largest, and
// Nasdaq's delay.
func heatUS(n int) market.HeatmapPage {
	return market.HeatmapPage{Tiles: heatTiles(n), Fresh: series.Freshness{Kind: series.Delayed, DelayMin: 15, Source: "Nasdaq"},
		Missing: &market.Missing{What: "The S&P 500's own list",
			Why: "No free source gives the index's constituents, so the 500 largest US companies by market cap stand in for it."}}
}

func heatCoins() market.HeatmapPage {
	return market.HeatmapPage{Attribution: "Data from CoinGecko", Fresh: series.Freshness{Kind: series.Delayed, DelayMin: 1, Source: "CoinGecko"},
		Tiles: []market.HeatTile{
			{Symbol: "BINANCE:BTCUSDT", Name: "Bitcoin", Size: 2e12, Change: -2.5, Price: 97000},
			{Symbol: "BINANCE:ETHUSDT", Name: "Ethereum", Size: 3.6e11, Change: 4.1, Price: 3400},
			{Name: "Made Up", Size: 1e11, Change: 14, Price: 0.5},
		}}
}

type heatHarness struct {
	t      *testing.T
	w      *kittest.Window
	p      *page
	fake   *heatFake
	host   *kit.Host
	opened []string
	went   []string
	now    time.Time
	env    pages.Env
}

// heatOpen opens the page at addr on fake in a window of size dp; answers come in the frame that asks.
func heatOpen(t *testing.T, addr string, fake *heatFake, size image.Point) *heatHarness {
	t.Helper()
	th := kit.NewTheme(theme.Light, text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection())))
	h := &heatHarness{t: t, fake: fake, host: &kit.Host{}, now: time.Date(2026, 12, 16, 14, 32, 0, 0, time.Local)}
	th.Host = h.host
	h.env = pages.Env{
		Theme: th, Now: func() time.Time { return h.now }, Wake: func() {},
		Open: func(symbol string) { h.opened = append(h.opened, symbol) },
		Go:   func(addr string) { h.went = append(h.went, addr) },
	}
	if fake != nil {
		h.env.Market = fake
	}
	h.p = heatNew(h.env, addr)
	if h.p == nil {
		t.Fatalf("%s is no heatmap", addr)
	}
	h.p.spawn = func(fn func()) { fn() }
	t.Cleanup(h.p.Close)
	h.w = kittest.New(t, size, 1, func(gtx layout.Context) {
		content := gtx
		if h.host.Modal() {
			content = content.Disabled()
		}
		h.p.Layout(content)
		h.host.Layout(gtx, th)
	})
	return h
}

func (h *heatHarness) frames(n int) {
	for range n {
		h.w.Frame()
	}
}

func (h *heatHarness) has(s string) bool {
	_, ok := h.w.Find(s)
	return ok
}

func (h *heatHarness) hasPart(part string) bool {
	for _, tx := range h.w.Texts() {
		if strings.Contains(tx.Text, part) {
			return true
		}
	}
	return false
}

func (h *heatHarness) press(name string) {
	h.t.Helper()
	r, ok := h.w.FindButton(name)
	if !ok {
		h.t.Fatalf("no button %q", name)
	}
	h.w.Click(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
	h.frames(3)
}

func (h *heatHarness) pressText(s string) {
	h.t.Helper()
	r, ok := h.w.Find(s)
	if !ok {
		h.t.Fatalf("no text %q", s)
	}
	h.w.Click(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
	h.frames(3)
}

// boxOf is where the tile of the symbol is in the window.
func (h *heatHarness) boxOf(symbol string) image.Rectangle {
	h.t.Helper()
	for _, b := range h.p.laid.Boxes {
		if h.p.tiles[b.Tile].Symbol == symbol {
			return b.R.Add(h.p.mapRect.Min)
		}
	}
	h.t.Fatalf("no tile %s", symbol)
	return image.Rectangle{}
}

func heatUSFake(n int) *heatFake {
	return &heatFake{pages: map[string]market.HeatmapPage{"us": heatUS(n), "india": {Tiles: heatTiles(20)}, "crypto": heatCoins()}}
}

// The stock map: its name with the menu of the other pages, the row of Source, Size by, Color by and Group
// by, and the map with the sectors' names on their strips and the tiles' tickers and changes in them. The
// US map says that it is the 500 largest companies, not the S&P 500 (decision 18).
func TestTheUSMapSaysItIsTheLargestFiveHundred(t *testing.T) {
	heatForget()
	fake := heatUSFake(60)
	if p := heatNew(pages.Env{Market: fake}, "/heatmap/stock"); p == nil || len(fake.asked()) != 0 {
		t.Fatal("a page that wasn't shown asked for its map")
	}
	h := heatOpen(t, "/heatmap/stock/", fake, image.Pt(1280, 800))
	h.frames(2)
	if h.p.Title() != "Stock Heatmap" || h.p.Addr() != "/heatmap/stock/" || !h.has("Stock Heatmap") {
		t.Errorf("the page is %q at %q", h.p.Title(), h.p.Addr())
	}
	if q := fake.asked(); len(q) != 1 || q[0] != (market.HeatmapQuery{Market: "us"}) {
		t.Fatalf("the page asked %+v", q)
	}
	if !h.hasPart("the 500 largest US companies by market cap stand in for it") {
		t.Error("nothing says that the map is the 500 largest companies")
	}
	if !h.has("Nasdaq · 15 min delayed · as of 14:32") {
		t.Error("nothing says whose data it is and when it came")
	}
	for _, name := range []string{"US largest 500", "Market cap", "Change 1D, %", "Sector", "Open in Screener"} {
		if _, ok := h.w.FindButton(name); !ok {
			t.Errorf("the head has no button %q", name)
		}
	}
	for _, s := range []string{"Technology", "Energy", "Finance", "TAA", "−4.00%", "−3%", "0%", "3%"} {
		if !h.has(s) {
			t.Errorf("the map has no %q", s)
		}
	}
	if h.p.mapRect.Empty() || h.p.mapRect.Dx() != 1280 || len(h.p.laid.Groups) != 3 {
		t.Errorf("the map is at %v with %d groups", h.p.mapRect, len(h.p.laid.Groups))
	}
	// Size by volume asks the source; Group by "No group" doesn't, and lays the tiles out without sectors.
	h.press("Market cap")
	h.pressText("Volume")
	if q := fake.asked(); len(q) != 2 || q[1].SizeBy != "volume" {
		t.Fatalf("Size by Volume asked %+v", q)
	}
	h.press("Sector")
	h.pressText("No group")
	if len(fake.asked()) != 2 || len(h.p.laid.Groups) != 0 || h.has("Technology") {
		t.Errorf("No group: %d requests, %d groups", len(fake.asked()), len(h.p.laid.Groups))
	}
	// India is the other source.
	h.press("US largest 500")
	h.pressText("India")
	if q := fake.asked(); len(q) != 3 || q[2].Market != "india" {
		t.Fatalf("India asked %+v", q)
	}
	h.press("Open in Screener")
	if !slices.Equal(h.went, []string{"/screener/"}) {
		t.Errorf("Open in Screener went to %v", h.went)
	}
	// The name's menu has the other map and the screeners.
	h.press("Stock Heatmap")
	h.pressText("Crypto Coins Heatmap")
	if !slices.Equal(h.went, []string{"/screener/", "/heatmap/crypto/"}) {
		t.Errorf("the menu went to %v", h.went)
	}
	if heatNew(pages.Env{}, "/heatmap/etf/") != nil {
		t.Error("/heatmap/etf/ opened a page")
	}
}

// The map is drawn once for an answer: frames in which only the pointer moves draw the kept one.
func TestTheMapIsBuiltOncePerRefresh(t *testing.T) {
	heatForget()
	h := heatOpen(t, "/heatmap/stock/", heatUSFake(200), image.Pt(1280, 800))
	h.frames(3)
	n := h.p.builds
	if n == 0 {
		t.Fatal("the map wasn't built")
	}
	for i := range 20 {
		h.w.Move(float32(100+i*40), 400)
		h.w.Frame()
	}
	if h.p.builds != n {
		t.Errorf("the map was built %d more times while only the pointer moved", h.p.builds-n)
	}
	h.w.Resize(image.Pt(1000, 700))
	h.frames(2)
	if h.p.builds != n+1 {
		t.Errorf("a new size built the map %d times", h.p.builds-n)
	}
}

// A tiny window, as a phone's: tiles too small for their text drop the ticker, then the change, and no
// text reaches outside its tile; a sector keeps its name while its strip has the room.
func TestSmallTilesDropTheirLabels(t *testing.T) {
	heatForget()
	h := heatOpen(t, "/heatmap/stock/", heatUSFake(200), image.Pt(360, 640))
	h.frames(3)
	m := h.p.mapRect
	if m.Empty() || m.Max.X > 360 {
		t.Fatalf("the map is at %v", m)
	}
	texts := 0
	for _, tx := range h.w.Texts() {
		if !tx.Bounds.In(m) {
			continue
		}
		texts++
		inside := false
		for _, b := range h.p.laid.Boxes {
			if tx.Bounds.In(b.R.Add(m.Min)) {
				inside = true
			}
		}
		for _, g := range h.p.laid.Groups {
			if tx.Bounds.In(g.Strip.Add(m.Min)) {
				inside = true
			}
		}
		if !inside {
			t.Errorf("%q at %v is in no tile and no strip", tx.Text, tx.Bounds)
		}
	}
	if texts == 0 || texts >= 2*len(h.p.laid.Boxes) {
		t.Errorf("%d texts on a map of %d tiles: the small ones kept theirs, or the large ones lost theirs", texts, len(h.p.laid.Boxes))
	}
	if !h.has("Technology") {
		t.Error("the largest sector lost its name")
	}
	// What a tile shows goes by its size: both lines from 20 px down to 11, then the change alone, then nothing.
	for _, c := range []struct {
		w, h   int
		size   int
		ticker bool
	}{{300, 200, 20, true}, {120, 70, 18, true}, {80, 50, 14, true}, {56, 36, 12, true}, {40, 28, 11, true}, {34, 16, 11, false}, {20, 10, 0, false}, {200, 12, 0, false}} {
		size, ticker := heatLabel(c.w, c.h)
		if int(size) != c.size || ticker != c.ticker {
			t.Errorf("a tile of %d × %d has %v px and the ticker %v, want %d and %v", c.w, c.h, size, ticker, c.size, c.ticker)
		}
	}
}

// The card of the tile under the pointer is at the map's bottom centre, not at the pointer (32.10): the
// symbol, the price, what sizes the tile and what colours it.
func TestTheHoverCard(t *testing.T) {
	heatForget()
	h := heatOpen(t, "/heatmap/stock/", heatUSFake(60), image.Pt(1280, 800))
	h.frames(2)
	if !h.p.cardRect.Empty() {
		t.Fatal("a card without the pointer on a tile")
	}
	box := h.boxOf(h.p.tiles[0].Symbol)
	h.w.Move(float32(box.Min.X+20), float32(box.Min.Y+20))
	h.frames(2)
	card, m := h.p.cardRect, h.p.mapRect
	if card.Dx() != 436 || card.Dy() != 66 || card.Min.X+card.Max.X != m.Min.X+m.Max.X || m.Max.Y-card.Max.Y != 8 {
		t.Fatalf("the card is at %v on a map at %v", card, m)
	}
	want := map[string]bool{"Price": false, "Market cap": false, "Change 1D, %": false, "10.00": false, "1 T": false, "−4.00%": false, "TAA": false}
	for _, tx := range h.w.Texts() {
		if _, ok := want[tx.Text]; ok && tx.Bounds.In(card) {
			want[tx.Text] = true
		}
	}
	for s, ok := range want {
		if !ok {
			t.Errorf("the card has no %q", s)
		}
	}
	// The card is of the tile under the pointer, small ones too, wherever on the map they are.
	for _, b := range h.p.laid.Boxes[len(h.p.laid.Boxes)-5:] {
		if b.R.Empty() {
			continue
		}
		at := b.R.Add(h.p.mapRect.Min)
		h.w.Move(float32(at.Min.X+at.Dx()/2), float32(at.Min.Y+at.Dy()/2))
		h.frames(2)
		if h.p.hover != b.Tile {
			t.Fatalf("the pointer on tile %d at %v has the card of tile %d", b.Tile, at, h.p.hover)
		}
	}
	// Off the map it goes.
	h.w.Move(600, 20)
	h.frames(2)
	if !h.p.cardRect.Empty() {
		t.Error("the card stays with the pointer off the map")
	}
}

// A click on a tile shows its symbol on the chart; a coin Binance doesn't list has no chart to show.
func TestATileClickOpensTheChart(t *testing.T) {
	heatForget()
	h := heatOpen(t, "/heatmap/crypto/", heatUSFake(10), image.Pt(1280, 800))
	h.frames(2)
	if h.p.Title() != "Crypto Coins Heatmap" || len(h.p.laid.Groups) != 0 {
		t.Fatalf("the crypto map is %q with %d groups", h.p.Title(), len(h.p.laid.Groups))
	}
	if !h.has("ETH") || !h.has("+4.10%") || !h.has("Made Up") {
		t.Error("the coins' tiles lack their names")
	}
	if _, ok := h.w.FindButton("Sector"); ok {
		t.Error("the crypto map has Group by")
	}
	box := h.boxOf("BINANCE:ETHUSDT")
	h.w.Click(float32(box.Min.X+box.Dx()/2), float32(box.Min.Y+box.Dy()/2))
	h.frames(2)
	if !slices.Equal(h.opened, []string{"BINANCE:ETHUSDT"}) {
		t.Errorf("the click opened %v", h.opened)
	}
	box = h.boxOf("")
	h.w.Click(float32(box.Min.X+box.Dx()/2), float32(box.Min.Y+box.Dy()/2))
	h.frames(2)
	if len(h.opened) != 1 {
		t.Errorf("a coin without a symbol opened %v", h.opened)
	}
}

// The crypto map is asked for at most once in ten minutes, however often it is opened, and says when its
// data is from; the stock map once a minute.
func TestTheCryptoMapRefreshesAtMostEveryTenMinutes(t *testing.T) {
	heatForget()
	fake := heatUSFake(10)
	h := heatOpen(t, "/heatmap/crypto/", fake, image.Pt(1280, 800))
	h.frames(3)
	if n := len(fake.asked()); n != 1 {
		t.Fatalf("shown, the map was asked for %d times", n)
	}
	if !h.has("CoinGecko · 1 min delayed · as of 14:32") {
		t.Error("the map doesn't say when its data is from")
	}
	h.now = h.now.Add(9 * time.Minute)
	h.frames(3)
	// Opened again, in another tab, and again: the answer that is here is shown, with its time.
	for range 3 {
		o := heatOpen(t, "/heatmap/crypto/", fake, image.Pt(800, 600))
		o.now = h.now
		o.frames(3)
		if !o.has("CoinGecko · 1 min delayed · as of 14:32") || !o.has("BTC") {
			t.Fatal("a map opened again doesn't show the answer that is here, or its time")
		}
	}
	if n := len(fake.asked()); n != 1 {
		t.Fatalf("within ten minutes the map was asked for %d times", n)
	}
	h.now = h.now.Add(61 * time.Second)
	h.frames(3)
	if n := len(fake.asked()); n != 2 || !h.has("CoinGecko · 1 min delayed · as of 14:42") {
		t.Fatalf("after ten minutes the map was asked for %d times", n)
	}
	// The stock map: once a minute.
	s := heatOpen(t, "/heatmap/stock/", fake, image.Pt(1280, 800))
	s.frames(3)
	s.now = s.now.Add(59 * time.Second)
	s.frames(3)
	if n := len(fake.asked()); n != 3 {
		t.Fatalf("within a minute the stock map was asked for %d times", n-2)
	}
	s.now = s.now.Add(2 * time.Second)
	s.frames(3)
	if n := len(fake.asked()); n != 4 {
		t.Fatalf("after a minute the stock map was asked for %d times", n-2)
	}
}

// CoinGecko's terms ask for its name where its data shows.
func TestCoinGeckoAttributionOnTheCryptoMap(t *testing.T) {
	heatForget()
	h := heatOpen(t, "/heatmap/crypto/", heatUSFake(10), image.Pt(1280, 800))
	h.frames(2)
	if !h.has("Data from CoinGecko") {
		t.Error("the crypto map doesn't name CoinGecko")
	}
	s := heatOpen(t, "/heatmap/stock/", heatUSFake(10), image.Pt(1280, 800))
	s.frames(2)
	if s.hasPart("CoinGecko") {
		t.Error("the stock map names CoinGecko")
	}
}

// A map with nothing says what is missing and why, in the map's place; so does a page without a market.
func TestAnEmptyMapSaysWhy(t *testing.T) {
	heatForget()
	fake := &heatFake{pages: map[string]market.HeatmapPage{"crypto": {Attribution: "Data from CoinGecko",
		Missing: &market.Missing{What: "Coins' market caps", Why: "CoinGecko is resting until 14:40 UTC: too many requests."}}}}
	h := heatOpen(t, "/heatmap/crypto/", fake, image.Pt(1280, 800))
	h.frames(2)
	if !h.has("Coins' market caps") || !h.hasPart("CoinGecko is resting") {
		t.Error("an empty map doesn't say why")
	}
	none := heatOpen(t, "/heatmap/stock/", nil, image.Pt(1280, 800))
	none.frames(2)
	if !none.hasPart("no market data") {
		t.Error("a page without a market is blank")
	}
}
