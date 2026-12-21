package providers

import (
	"context"
	"slices"
	"strings"

	"tradecraft/internal/series"
)

// ChainFor is the providers serving class and kind on the user's keys and plans, in rank order: keyless
// sources and those whose keys are set; interactive ones only when interactive is true.
func ChainFor(class AssetClass, kind Kind, interactive bool) []Provider {
	return ChainForTf(class, kind, "", interactive)
}

// ChainForTf is ChainFor for bars on timeframe tf, where a provider may rank differently for intraday and
// daily bars (Nasdaq's daily bars go before Yahoo's, its intraday ones after). tf "" takes each provider's
// first capability for class and kind.
func ChainForTf(class AssetClass, kind Kind, tf string, interactive bool) []Provider {
	type ranked struct {
		p    Provider
		rank int
	}
	var out []ranked
	for _, p := range All() {
		if !keyed(p) {
			continue
		}
		d := declared(p)
		if d.Within != "" || interactive && !d.Interactive {
			continue
		}
		c, ok := capabilityOf(d, class, kind, tf)
		if !ok {
			continue
		}
		r := d.Rank
		if c.Rank != 0 {
			r = c.Rank
		}
		out = append(out, ranked{p, r})
	}
	slices.SortStableFunc(out, func(a, b ranked) int { return a.rank - b.rank })
	ps := make([]Provider, len(out))
	for i, r := range out {
		ps[i] = r.p
	}
	return ps
}

// capabilityOf is d's capability for class and kind on tf.
func capabilityOf(d Declaration, class AssetClass, kind Kind, tf string) (Capability, bool) {
	for _, c := range d.Serves {
		if c.Class != class || c.Kind != kind {
			continue
		}
		if c.Tf == "" || tf == "" || (c.Tf == "intraday") == series.IsIntraday(tf) {
			return c, true
		}
	}
	return Capability{}, false
}

// freshnessOf is how current p's answers for class and kind on tf are, with its name as the source.
func freshnessOf(p Provider, class AssetClass, kind Kind, tf string) series.Freshness {
	d := declared(p)
	c, _ := capabilityOf(d, class, kind, tf)
	f := c.Fresh
	if f.Kind != "" && f.Source == "" {
		f.Source = d.Name
	}
	return f
}

// classOf is the asset class whose chain serves s's bars.
func classOf(s Symbol) AssetClass {
	t := s.Ticker
	perp := strings.HasSuffix(t, ".P")
	switch {
	case s.Exchange == "CSV":
		return CSV
	case perp && (s.Exchange == "BINANCE" || s.Exchange == "BYBIT" || s.Exchange == "BLOFIN"):
		return CryptoPerp
	case s.Exchange == "BINANCE" || s.Exchange == "COINBASE" || s.Exchange == "KRAKEN":
		return Crypto
	case s.Exchange == "DERIV":
		return Synthetic
	case s.Exchange == "FRED":
		return Economic
	case s.Exchange == "FX" || s.Exchange == "OANDA":
		return Forex
	case s.Exchange == "CME" && isFutureTicker(t):
		return CMEFutures
	case indexOf(s) != nil && !isIndiaIndexID(s.ID): // SP:SPX, XETR:DAX, a saved US:SPX (India's go with its shares)
		return USIndex
	case s.Exchange == "US":
		return USStock
	case isIndia(s):
		return INStock
	}
	return Global
}

// barsAsk is one request for bars, as a provider's bars function sees it.
type barsAsk struct {
	ctx   context.Context
	s     Symbol
	class AssetClass
	tf    string
	limit int
	end   int64
}

// barsChain is the links for a's symbol: each provider of its class's chain, in rank order, adding the links
// it has for the symbol (none when it doesn't serve it: Binance for a Coinbase symbol, Kraken for gold).
func barsChain(a barsAsk) []link {
	var chain []link
	for _, p := range ChainForTf(a.class, Bars, a.tf, true) {
		s, ok := p.(*source)
		if !ok || s.bars == nil {
			continue
		}
		for i, l := range s.bars(a) {
			l.source = p.ID()
			chain = append(chain, throughStore(a, l, i, s.bars))
		}
	}
	return chain
}

// linkFreshness is how current the bars l served for s are: its provider's declaration, or a stand-in's
// when l serves another instrument.
func linkFreshness(l link, s Symbol, class AssetClass, tf string) series.Freshness {
	p := lookup(l.source)
	if p == nil {
		return series.Freshness{}
	}
	if l.instrument != "" {
		return series.Freshness{Kind: series.StandIn, Source: declared(p).Name,
			Reason: declared(p).Name + "'s " + l.instrument + " stands in for " + s.Ticker}
	}
	f := freshnessOf(p, class, Bars, tf)
	if class == INStock && l.source == "yahoo" {
		f.Fix = "upstox"
	}
	return f
}

// BarsFreshness is how current the bars of the provider registered as id are for class, with its name as the
// source: what a live stream of its bars says too. It is zero for a provider that isn't registered or
// doesn't serve the class.
func BarsFreshness(id string, class AssetClass) series.Freshness {
	p := lookup(id)
	if p == nil {
		return series.Freshness{}
	}
	return freshnessOf(p, class, Bars, "")
}
