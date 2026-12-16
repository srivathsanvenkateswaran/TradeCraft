package newsflow

import (
	"context"
	"fmt"
	"image"
	"slices"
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
	"tradecraft/internal/state"
)

var newsNow = time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

// newsMarket answers News from its table, and remembers what was asked.
type newsMarket struct {
	market.Source
	mu    sync.Mutex
	asked []market.NewsQuery
	pages func(q market.NewsQuery) (market.NewsPage, error)
}

func (m *newsMarket) News(_ context.Context, q market.NewsQuery) (market.NewsPage, error) {
	m.mu.Lock()
	m.asked = append(m.asked, q)
	m.mu.Unlock()
	return m.pages(q)
}

func (m *newsMarket) queries() []market.NewsQuery {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.asked)
}

// newsItems is n headlines of a feed, a minute apart, the newest first, the first one at.
func newsItems(feed string, at time.Time, n int) []market.NewsItem {
	out := make([]market.NewsItem, n)
	for i := range out {
		out[i] = market.NewsItem{Title: fmt.Sprintf("%s headline %d", feed, i+1), Source: feed + " Wire", Time: at.Add(-time.Duration(i) * time.Minute),
			URL: fmt.Sprintf("https://example.com/%s/%d", feed, i+1)}
	}
	return out
}

type newsTest struct {
	*kittest.Window
	p      *page
	m      *newsMarket
	opened []string
}

// openNews opens the page at addr on m, with the watchlist's symbols in its state, and draws it once the
// first answer has come.
func openNews(t *testing.T, addr string, m *newsMarket, watchlist ...string) *newsTest {
	t.Helper()
	th := kit.NewTheme(theme.Dark, text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection())))
	host := &kit.Host{}
	th.Host = host
	nt := &newsTest{m: m}
	env := pages.Env{Theme: th, Market: m, Now: func() time.Time { return newsNow }, Wake: func() {},
		OpenURL: func(u string) { nt.opened = append(nt.opened, u) }}
	if len(watchlist) > 0 {
		st := &state.State{}
		lists := &state.Ordered[[]string]{}
		lists.Set("Mine", watchlist)
		name := "Mine"
		st.Watchlists, st.ActiveWatchlist = lists, &name
		env.View = func(fn func(*state.State)) { fn(st) }
	}
	nt.p = New(env, addr).(*page)
	t.Cleanup(nt.p.Close)
	nt.Window = kittest.New(t, image.Pt(1000, 700), 1, func(gtx layout.Context) {
		nt.p.Layout(gtx)
		host.Layout(gtx, th)
	})
	nt.settle()
	return nt
}

// settle draws until no answer is under way.
func (nt *newsTest) settle() {
	nt.Frame()
	for i := 0; i < 2000 && nt.p.loads.Busy(); i++ {
		time.Sleep(time.Millisecond)
		nt.Frame()
	}
	nt.Frame()
}

func (nt *newsTest) click(t *testing.T, name string) {
	t.Helper()
	r, ok := nt.FindButton(name)
	if !ok {
		t.Fatalf("no %q on the page", name)
	}
	nt.Click(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2))
	nt.settle()
}

// byCategory answers a category with its own feed's headlines, and a symbol with its ticker's.
func byCategory(q market.NewsQuery) (market.NewsPage, error) {
	feed := q.Category
	if q.Symbol != "" {
		feed = q.Symbol
	}
	return market.NewsPage{Items: newsItems(feed, newsNow.Add(-time.Minute), 3)}, nil
}

// The page's filters are what TradeCraft's sources have: the watchlist's symbols, market news, crypto, forex
// and mergers. With a watchlist it opens on it; a pill asks its own feed.
func TestNewsFlowsFilters(t *testing.T) {
	m := &newsMarket{pages: byCategory}
	nt := openNews(t, "/news-flow/", m, "US:AAPL", "###TECH", "BINANCE:BTCUSDT")
	for _, name := range []string{"Watchlist", "Market", "Crypto", "Forex", "Mergers"} {
		if _, ok := nt.FindButton(name); !ok {
			t.Errorf("no %q filter", name)
		}
	}
	// The watchlist's symbols, each asked once, sections passed by.
	var syms []string
	for _, q := range m.queries() {
		syms = append(syms, q.Symbol)
	}
	slices.Sort(syms)
	if !slices.Equal(syms, []string{"BINANCE:BTCUSDT", "US:AAPL"}) {
		t.Errorf("the watchlist's filter asked %q", syms)
	}
	if _, ok := nt.Find("US:AAPL headline 1"); !ok {
		t.Error("the watchlist's headlines aren't listed")
	}
	nt.click(t, "Crypto")
	if q := m.queries(); q[len(q)-1].Category != "crypto" || q[len(q)-1].Symbol != "" {
		t.Errorf("Crypto asked %+v", q[len(q)-1])
	}
	if _, ok := nt.Find("crypto headline 1"); !ok {
		t.Error("Crypto's headlines aren't listed")
	}
	if nt.p.Title() != "News Flow" || nt.p.Addr() != "/news-flow/" {
		t.Errorf("the page is %q at %q", nt.p.Title(), nt.p.Addr())
	}
	// Without a watchlist the page opens on the market's news.
	m2 := &newsMarket{pages: byCategory}
	nt2 := openNews(t, "/news-flow/", m2)
	if _, ok := nt2.FindButton("Watchlist"); ok {
		t.Error("a Watchlist filter without a watchlist")
	}
	if q := m2.queries(); len(q) != 1 || q[0].Category != "general" {
		t.Errorf("without a watchlist the page asked %+v", q)
	}
}

// Headlines are listed the newest first whatever order they came in; the list's end asks for the ones
// before its oldest, once, a page that isn't full is the feed's last, and a click opens the publisher's page.
func TestNewerFirstAndMoreOnScroll(t *testing.T) {
	first := newsItems("crypto", newsNow.Add(-time.Minute), 30)
	older := newsItems("older", first[29].Time.Add(-time.Minute), 5)
	shuffled := slices.Clone(first)
	slices.Reverse(shuffled)
	m := &newsMarket{pages: func(q market.NewsQuery) (market.NewsPage, error) {
		switch {
		case q.Before.IsZero():
			return market.NewsPage{Items: shuffled}, nil
		case q.Before.Equal(first[29].Time.Add(time.Second)):
			return market.NewsPage{Items: older}, nil
		}
		return market.NewsPage{Missing: &market.Missing{What: "Headlines", Why: "There are no headlines for this right now."}}, nil
	}}
	nt := openNews(t, "/news-flow/", m)
	if got := nt.p.items; len(got) != 30 || got[0].Title != "crypto headline 1" || got[29].Title != "crypto headline 30" {
		t.Fatalf("%d headlines, the first %q", len(got), got[0].Title)
	}
	if len(m.queries()) != 1 {
		t.Fatalf("asked %d times before any scroll", len(m.queries()))
	}
	r, _ := nt.Find("crypto headline 1")
	nt.Click(float32(r.Min.X+5), float32(r.Min.Y+5))
	nt.Frame()
	if len(nt.opened) != 1 || nt.opened[0] != "https://example.com/crypto/1" {
		t.Errorf("a click opened %q", nt.opened)
	}
	for i := 0; i < 12; i++ {
		nt.Scroll(300, 400, 0, 400)
		nt.settle()
	}
	q := m.queries()
	if len(q) != 2 || !q[1].Before.Equal(first[29].Time.Add(time.Second)) || q[1].Limit != 30 {
		t.Fatalf("scrolling to the end asked %+v", q)
	}
	if got := nt.p.items; len(got) != 35 || got[34].Title != "older headline 5" {
		t.Errorf("%d headlines after the scroll", len(got))
	}
	// The end was reached: nothing more is asked, and the headlines stay.
	nt.Scroll(300, 400, 0, 400)
	nt.settle()
	if len(m.queries()) != 2 {
		t.Errorf("asked again after the feed's end: %d", len(m.queries()))
	}
}

// A filter no source serves says what is missing and why, in the source's words.
func TestAFilterWithoutASourceSaysWhy(t *testing.T) {
	missing := market.Missing{What: "News for NSE stocks", Why: "No free source has news for Indian stocks yet."}
	m := &newsMarket{pages: func(q market.NewsQuery) (market.NewsPage, error) {
		if q.Symbol == "NSE:RELIANCE" {
			return market.NewsPage{Missing: &missing}, nil
		}
		return market.NewsPage{Missing: &market.Missing{What: "Market news", Why: "Only Finnhub has market news, and it needs a free key.", Provider: "finnhub"}}, nil
	}}
	nt := openNews(t, Addr("NSE:RELIANCE"), m)
	for _, text := range []string{missing.What, missing.Why} {
		if _, ok := nt.Find(text); !ok {
			t.Errorf("the page doesn't say %q", text)
		}
	}
	// A key that would fill it is named, with where it goes: the page has no Settings of its own.
	nt.click(t, "Market")
	if _, ok := nt.Find("Only Finnhub has market news, and it needs a free key. Add a key for Finnhub in Settings › Data, on the chart."); !ok {
		t.Errorf("the page doesn't name the key: %v", nt.Texts())
	}
	// An error is said too.
	m.pages = func(market.NewsQuery) (market.NewsPage, error) {
		return market.NewsPage{}, fmt.Errorf("the host is away")
	}
	nt.click(t, "Forex")
	if _, ok := nt.Find("the host is away"); !ok {
		t.Error("the page doesn't say the error")
	}
}

// The details' "More news" opens the page with the symbol's headlines: its address has the symbol, the
// page has the symbol's filter, selected, and asks for that symbol.
func TestASymbolFilterFromTheDetails(t *testing.T) {
	if got := Addr("US:AAPL"); got != "/news-flow/US-AAPL/" {
		t.Fatalf("the address is %q", got)
	}
	if Addr("") != "/news-flow/" {
		t.Error("no symbol, no plain address")
	}
	m := &newsMarket{pages: byCategory}
	nt := openNews(t, Addr("US:AAPL"), m, "BINANCE:BTCUSDT")
	if q := m.queries(); len(q) != 1 || q[0].Symbol != "US:AAPL" {
		t.Fatalf("the page asked %+v", q)
	}
	if _, ok := nt.FindButton("AAPL"); !ok {
		t.Error("no filter for the symbol")
	}
	if _, ok := nt.Find("US:AAPL headline 1"); !ok {
		t.Error("the symbol's headlines aren't listed")
	}
	if nt.p.Addr() != "/news-flow/US-AAPL/" || nt.p.Title() != "AAPL news" {
		t.Errorf("the page is %q at %q", nt.p.Title(), nt.p.Addr())
	}
	if p, ok := pages.Open(nt.p.env, "/news-flow/US-AAPL/").(*page); !ok || p.symbol != "US:AAPL" {
		t.Error("the address isn't News Flow's")
	}
}

// Headlines in the same second as a page's last one aren't skipped: the next page is asked from the second
// after it, and what the list has already isn't listed twice. A page with nothing new ends the feed.
func TestPagingKeepsHeadlinesOfTheSameSecond(t *testing.T) {
	all := newsItems("crypto", newsNow, 40)
	for i := 26; i < 34; i++ {
		all[i].Time = all[26].Time // eight headlines in one second, over the page's end
	}
	m := &newsMarket{pages: func(q market.NewsQuery) (market.NewsPage, error) {
		var out []market.NewsItem
		for _, it := range all {
			if (q.Before.IsZero() || it.Time.Before(q.Before)) && len(out) < q.Limit {
				out = append(out, it)
			}
		}
		return market.NewsPage{Items: out}, nil
	}}
	nt := openNews(t, "/news-flow/", m)
	for i := 0; i < 30; i++ {
		nt.Scroll(300, 400, 0, 400)
		nt.settle()
	}
	if got := nt.p.items; len(got) != 40 {
		t.Errorf("%d headlines after the scrolls, want the feed's 40", len(got))
	}
	seen := map[string]bool{}
	for _, it := range nt.p.items {
		if seen[it.Title] {
			t.Errorf("%q is listed twice", it.Title)
		}
		seen[it.Title] = true
	}
}

// No headline is highlighted until the pointer is on it: the list has no selected row (32.11).
func TestNoRowIsHighlightedWithoutTheHover(t *testing.T) {
	m := &newsMarket{pages: func(market.NewsQuery) (market.NewsPage, error) {
		return market.NewsPage{Items: newsItems("crypto", newsNow, 5)}, nil
	}}
	nt := openNews(t, "/news-flow/", m)
	nt.Move(1000, 600) // beside the list
	nt.Frame()
	if h := nt.p.list.Hovered(); h >= 0 || nt.p.list.Selected >= 0 {
		t.Errorf("row %d is hovered and row %d selected with the pointer beside the list", h, nt.p.list.Selected)
	}
	r, _ := nt.Find("crypto headline 2")
	nt.Move(float32(r.Min.X+5), float32(r.Min.Y+5))
	nt.Frame()
	if h := nt.p.list.Hovered(); h != 1 {
		t.Errorf("the pointer on the second headline hovers row %d", h)
	}
}
