package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// The Buy and Sell buttons of every chart, in every window and tab, ask for their symbol's bid and ask every
// few seconds (the review of 2026-12-21: 16 crypto charts in three tabs made about 10 exchange requests a
// second, past Kraken's public limit). Their answers are kept for spreadFresh and shared: a symbol asked
// for while its answer is on the way waits for that answer, and Binance's spot symbols asked for together go
// as one bookTicker request.

// spreadFresh is how long a bid and ask are given again without asking the exchange.
const spreadFresh = 2 * time.Second

// spreadEntry is a symbol's last answer, or the one on the way while done is open.
type spreadEntry struct {
	sp    Spread
	err   error
	at    time.Time
	ready bool
	done  chan struct{}
}

var (
	spreadMu    sync.Mutex
	spreadCache = map[string]*spreadEntry{}
	spreadNow   = time.Now
	// spreadOne is a symbol's bid and ask from its exchange; a test puts another in its place.
	spreadOne = GetSpread
)

// spreadKey is the cache's key of a symbol as it was asked for.
func spreadKey(raw string) string { return strings.ToUpper(strings.TrimSpace(raw)) }

// spreadClaim is the symbol's fresh answer, or a claim to ask for it: then the caller must settle the entry
// it was given. A symbol on the way is waited for.
func spreadClaim(ctx context.Context, key string) (sp Spread, err error, fresh bool, claim *spreadEntry) {
	for {
		spreadMu.Lock()
		e := spreadCache[key]
		switch {
		case e != nil && !e.ready:
			ch := e.done
			spreadMu.Unlock()
			select {
			case <-ch:
				continue
			case <-ctx.Done():
				return Spread{}, ctx.Err(), true, nil
			}
		case e != nil && spreadNow().Sub(e.at) < spreadFresh:
			spreadMu.Unlock()
			return e.sp, e.err, true, nil
		}
		claim = &spreadEntry{done: make(chan struct{})}
		spreadCache[key] = claim
		spreadMu.Unlock()
		return Spread{}, nil, false, claim
	}
}

// spreadSettle gives the claimed entry its answer and wakes those that wait for it.
func spreadSettle(e *spreadEntry, sp Spread, err error) {
	spreadMu.Lock()
	e.sp, e.err, e.at, e.ready = sp, err, spreadNow(), true
	spreadMu.Unlock()
	close(e.done)
}

// GetSpreadShared is GetSpread through the shared answers: one kept for 2 s, or the one on the way. For the
// Buy and Sell buttons and the ticket; a fill asks GetSpread itself.
func GetSpreadShared(ctx context.Context, rawSymbol string) (Spread, error) {
	sp, err, fresh, claim := spreadClaim(ctx, spreadKey(rawSymbol))
	if fresh {
		return sp, err
	}
	sp, err = spreadOne(ctx, rawSymbol)
	spreadSettle(claim, sp, err)
	return sp, err
}

// SpreadAnswer is one symbol's answer of GetSpreads.
type SpreadAnswer struct {
	Spread
	Err string `json:"error,omitempty"`
}

// binanceUnlistedFor is how long a ticker that Binance refused stays out of the batches: a delisted or
// misspelled one would fail every batch it is in, and the rest would then be asked one by one, every poll.
const binanceUnlistedFor = 10 * time.Minute

// binanceUnlisted is when each refused ticker was refused, under spreadMu.
var binanceUnlisted = map[string]time.Time{}

// unlisted is whether Binance refused ticker lately.
func unlisted(ticker string) bool {
	spreadMu.Lock()
	defer spreadMu.Unlock()
	at, ok := binanceUnlisted[ticker]
	if ok && spreadNow().Sub(at) >= binanceUnlistedFor {
		delete(binanceUnlisted, ticker)
		return false
	}
	return ok
}

// GetSpreads is GetSpreadShared for several symbols at once, keyed as they were asked for. Spellings of one
// symbol (BINANCE:BTCUSDT and binance:btcusdt) are asked for once and given the same answer. Binance's spot
// symbols among them that have no fresh answer go as one bookTicker request, but for those Binance refused
// lately; the others are asked one by one.
func GetSpreads(ctx context.Context, rawSymbols []string) map[string]SpreadAnswer {
	out := map[string]SpreadAnswer{}
	answer := func(raw string, sp Spread, err error) {
		a := SpreadAnswer{Spread: sp}
		if err != nil {
			a.Err = err.Error()
		}
		out[raw] = a
	}
	type batched struct {
		raw, ticker, id string
		claim           *spreadEntry
	}
	var binance []batched
	var rest []string
	first := map[string]string{} // a cache key's first spelling
	var repeats []string
	for _, raw := range rawSymbols {
		key := spreadKey(raw)
		if _, seen := first[key]; seen {
			// The key is claimed already, maybe by this call itself: waiting on the claim would wait for good.
			repeats = append(repeats, raw)
			continue
		}
		first[key] = raw
		s, err := Resolve(ctx, raw)
		if err != nil || s.Exchange != "BINANCE" || strings.HasSuffix(s.Ticker, ".P") || unlisted(s.Ticker) {
			rest = append(rest, raw)
			continue
		}
		sp, err, fresh, claim := spreadClaim(ctx, key)
		if fresh {
			answer(raw, sp, err)
			continue
		}
		binance = append(binance, batched{raw, s.Ticker, s.ID, claim})
	}
	if len(binance) > 0 {
		var tickers []string
		for _, b := range binance {
			if !slices.Contains(tickers, b.ticker) {
				tickers = append(tickers, b.ticker)
			}
		}
		books, err := binanceBooks(ctx, tickers)
		for _, b := range binance {
			bk, ok := books[b.ticker]
			var sp Spread
			var e error
			switch {
			case err != nil || !ok:
				// One symbol Binance doesn't list fails the whole request: each is asked alone then. One that
				// fails alone too, after Binance called the request bad or left it out, isn't batched again
				// for a while.
				sp, e = spreadOne(ctx, b.raw)
				if e != nil && (errStatus(err) == 400 || err == nil) {
					spreadMu.Lock()
					binanceUnlisted[b.ticker] = spreadNow()
					spreadMu.Unlock()
				}
			case !(bk[0] > 0 && bk[1] >= bk[0]):
				e = fmt.Errorf("Binance sent no usable bid and ask")
			default:
				sp = Spread{Symbol: b.id, Bid: bk[0], Ask: bk[1], SpreadPct: 200 * (bk[1] - bk[0]) / (bk[1] + bk[0]), Source: "Binance"}
			}
			spreadSettle(b.claim, sp, e)
			answer(b.raw, sp, e)
		}
	}
	for _, raw := range rest {
		sp, err := GetSpreadShared(ctx, raw)
		answer(raw, sp, err)
	}
	for _, raw := range repeats {
		out[raw] = out[first[spreadKey(raw)]]
	}
	return out
}

// binanceBooks is the bid and ask of Binance spot tickers in one request (GET /api/v3/ticker/bookTicker with
// symbols, weight 4 for up to 20 and 40 above, where each alone is 2).
func binanceBooks(ctx context.Context, tickers []string) (map[string][2]float64, error) {
	list, _ := json.Marshal(tickers)
	raw, err := binanceGet(detach(ctx), "/api/v3/ticker/bookTicker?symbols="+url.QueryEscape(string(list)))
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Symbol             string
		BidPrice, AskPrice jnum
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	out := make(map[string][2]float64, len(rows))
	for _, r := range rows {
		out[r.Symbol] = [2]float64{float64(r.BidPrice), float64(r.AskPrice)}
	}
	return out, nil
}
