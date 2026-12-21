package shell

import (
	"context"
	"image"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/theme"

	"tradecraft/internal/paper"
)

// Buy and Sell are two buttons in the chart's status line, each with the last price, while Settings ›
// Trading's Buy/sell buttons is on (its start). A click opens the ticket on that side; with One-click
// trading it places a market order at once. Sell is red and Buy blue, TradingView Desktop's (measurements 47.2).
func TestBuySellButtonsInTheStatusLine(t *testing.T) {
	ft := newTradingFake()
	ts := tradeShell(t, btcChart+`}`, ft)
	last := ts.priceLabel(btc, ts.lastClose())
	bs := ts.buySellButtons(ts.cur())
	if len(bs) != 2 || bs[0].ID != "trading:sell" || bs[0].Text != "Sell" || bs[0].Sub != last || bs[0].Color != theme.Hex("#f23645") ||
		bs[1].ID != "trading:buy" || bs[1].Text != "Buy" || bs[1].Sub != last || bs[1].Color != theme.Hex("#2962ff") {
		t.Fatalf("the buttons are %+v, want Sell and Buy at %s", bs, last)
	}
	if given := ts.tradingOf().bs.set[ts.cur().id]; len(given) != 2 {
		t.Fatalf("the chart was given %+v", given)
	}
	tk := &ts.tradingOf().ticket
	ts.buySellEvent("buy")
	if !tk.open || tk.side != paper.Buy || tk.orderType() != paper.Market || tk.symbol != btc || len(ft.said()) != 0 {
		t.Fatalf("Buy opened the ticket %v to %s a %s", tk.open, tk.side, tk.orderType())
	}
	ts.buySellEvent("sell")
	if !tk.open || tk.side != paper.Sell {
		t.Errorf("Sell left the ticket to %s", tk.side)
	}
	ts.closeTicket()

	patch(t, ts, "settings", `{"trading":{"oneClick":true}}`)
	ts.w.Frame()
	ts.buySellEvent("sell")
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 1 || !strings.HasPrefix(calls[0], "place "+btc+" sell market 1 cid ") || tk.open {
		t.Fatalf("with One-click trading Sell asked %q, the ticket open %v", calls, tk.open)
	}

	patch(t, ts, "settings", `{"trading":{"buySell":false}}`)
	ts.w.Frame()
	if bs := ts.buySellButtons(ts.cur()); len(bs) != 0 || len(ts.tradingOf().bs.set[ts.cur().id]) != 0 {
		t.Errorf("with Buy/sell buttons off the chart has %+v", bs)
	}
}

// The dogfood run of 2026-12-21 (S1-5): with the ticket closed and the Trading panel shut, the buttons kept
// the bid and ask they had when the ticket closed, $25 from the market, for minutes. They show the book
// while it is fresh and asked for again as the ticket's is, and the last price when there is none.
func TestBuySellFollowTheBookWithTheTicketClosed(t *testing.T) {
	ft := newTradingFake()
	books := map[string]paper.Price{btc: {Bid: 46014.41, Ask: 46014.42}}
	ts := openTestShellWith(t, btcChart+`}`, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, c *Config) {
		c.Trading = ft
		c.Data = &pmBookData{fakeData: f, books: books}
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.setPrice(btc, 46014)
	ts.settleTrading(t)
	ts.openTicket(btc, paper.Buy, paper.Market, 0, "")
	ts.w.Frame()
	ts.settleTrading(t)
	ts.closeTicket()
	ts.w.Frame()
	subs := func() (string, string) {
		bs := ts.tradingOf().bs.set[ts.cur().id]
		if len(bs) != 2 {
			t.Fatalf("the chart has %+v", bs)
		}
		return bs[0].Sub, bs[1].Sub
	}
	if sell, buy := subs(); sell != "46,014.41" || buy != "46,014.42" {
		t.Fatalf("the buttons say %s / %s, want the book's 46,014.41 / 46,014.42", sell, buy)
	}
	// The spread is between them, as tradingview.com draws it.
	if bs := ts.tradingOf().bs.set[ts.cur().id]; bs[0].Before != "" || bs[1].Before != "0.01" {
		t.Errorf("between the buttons is %q, want the spread 0.01", bs[1].Before)
	}
	// The market moves; the ticket stays closed.
	books[btc] = paper.Price{Bid: 45993.74, Ask: 45993.75}
	ts.setPrice(btc, 45994)
	ts.w.Advance(tradingQuoteEvery + time.Second)
	ts.settleTrading(t)
	if sell, buy := subs(); sell != "45,993.74" || buy != "45,993.75" {
		t.Errorf("after the move the buttons say %s / %s, want 45,993.74 / 45,993.75", sell, buy)
	}
	// Once the book is old the buttons say the last price, not a gone bid.
	st := ts.tradingOf()
	st.bookAt[btc] = st.bookAt[btc].Add(-pmBooksLast - time.Second)
	ts.setPrice(btc, 45990)
	ts.w.Frame()
	last := ts.priceLabel(btc, 45990)
	if sell, buy := subs(); sell != last || buy != last {
		t.Errorf("with an old book the buttons say %s / %s, want the last %s", sell, buy, last)
	}
	if bs := ts.tradingOf().bs.set[ts.cur().id]; bs[1].Before != "" {
		t.Errorf("without a book the legend has the spread %q", bs[1].Before)
	}
}

// manyBookData is pmBookData that also reads several books at once, counting how often it is asked.
type manyBookData struct {
	pmBookData
	mu    sync.Mutex
	asked [][]string
}

func (d *manyBookData) SpreadsOf(_ context.Context, symbols []string) (map[string]SpreadAnswer, error) {
	d.mu.Lock()
	d.asked = append(d.asked, slices.Clone(symbols))
	d.mu.Unlock()
	out := map[string]SpreadAnswer{}
	for _, s := range symbols {
		if b, ok := d.books[s]; ok {
			out[s] = SpreadAnswer{Spread: Spread{Symbol: s, Bid: b.Bid, Ask: b.Ask}}
		} else {
			out[s] = SpreadAnswer{Err: "no book"}
		}
	}
	return out, nil
}

// Two charts with Buy and Sell ask for their books in one request, not one each, and each button says its
// own symbol's bid and ask.
func TestTheChartsBooksAreOneRequest(t *testing.T) {
	ft := newTradingFake()
	eth := "BINANCE:ETHUSDT"
	var d *manyBookData
	js := `{"layout":"2h","active":0,"panes":[{"symbol":"` + btc + `","tf":"1h"},{"symbol":"` + eth + `","tf":"1h"}]}`
	ts := openTestShellWith(t, js, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, c *Config) {
		c.Trading = ft
		d = &manyBookData{pmBookData: pmBookData{fakeData: f, books: map[string]paper.Price{btc: {Bid: 100, Ask: 100.5}, eth: {Bid: 50, Ask: 50.25}}}}
		c.Data = d
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.setPrice(btc, 100.2) // the last trades, beside the books
	ts.setPrice(eth, 50.1)
	ts.settleTrading(t)
	ts.w.Frame()
	ts.settleTrading(t)
	d.mu.Lock()
	asked := slices.Clone(d.asked)
	d.mu.Unlock()
	if len(asked) != 1 || !slices.Equal(asked[0], []string{btc, eth}) {
		t.Fatalf("the books were asked for as %q, want one request for both", asked)
	}
	for _, sl := range ts.slots {
		k := ts.buySellOf(sl)
		if want := d.books[sl.shown.Symbol]; k.book.Bid != want.Bid || k.book.Ask != want.Ask {
			t.Errorf("%s's buttons have %+v, want %+v", sl.shown.Symbol, k.book, want)
		}
	}
}

// countedBooks is pmBookData that counts how often it is asked.
type countedBooks struct {
	pmBookData
	asked atomic.Int32
}

func (d *countedBooks) Spread(ctx context.Context, symbol string) (Spread, error) {
	d.asked.Add(1)
	return d.pmBookData.Spread(ctx, symbol)
}

// On a chart that draws no frames, the book the buttons show goes when it is old: one frame comes for it,
// and that frame asks for nothing (re-review of fix/trading-ticket), so a quiet page stays quiet after it.
func TestAStaleBookLeavesTheButtonsOfAQuietChart(t *testing.T) {
	ft := newTradingFake()
	data := &countedBooks{}
	ts := openTestShellWith(t, btcChart+`}`, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, c *Config) {
		c.Trading = ft
		data.pmBookData = pmBookData{fakeData: f, books: map[string]paper.Price{btc: {Bid: 46014.41, Ask: 46014.42}}}
		c.Data = data
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.setPrice(btc, 46014)
	ts.w.Frame()
	ts.settleTrading(t)
	ts.w.Frame()
	bs := func() []chart.LegendButton { return ts.tradingOf().bs.set[ts.cur().id] }
	if b := bs(); len(b) != 2 || b[0].Sub != "46,014.41" {
		t.Fatalf("the buttons are %+v, want the book's", b)
	}
	st := ts.tradingOf()
	if want := st.bookAt[btc].Add(pmBooksLast); !st.bookDrop.Equal(want) {
		t.Fatalf("the drop is at %v, want the book's age limit %v", st.bookDrop, want)
	}
	// The test's chart draws its clock every second; a quiet one draws none. Its stretch is the stamps moved
	// back: the book, the last poll and the drop, all past, as at the frame the drop asked for.
	back := -pmBooksLast - time.Second
	st.bookAt[btc], st.booksAt, st.bookDrop = st.bookAt[btc].Add(back), st.booksAt.Add(back), st.bookDrop.Add(back)
	asked := data.asked.Load()
	ts.w.Frame() // the frame the drop asked for; a quiet chart draws no other
	last := ts.priceLabel(btc, 46014)
	if b := bs(); b[0].Sub != last || b[1].Sub != last {
		t.Errorf("an old book's buttons say %s / %s, want the last %s", b[0].Sub, b[1].Sub, last)
	}
	if n := data.asked.Load(); n != asked {
		t.Errorf("the frame that dropped the book asked for it again (%d asks, was %d)", n, asked)
	}
	if !st.bookDrop.IsZero() {
		t.Errorf("with no fresh book a drop is still asked for at %v", st.bookDrop)
	}
}
