package shell

import (
	"context"
	"sync/atomic"
	"time"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/live"
	"tradecraft/internal/series"
	"tradecraft/internal/sessions"
)

// The two settings that change which bars a chart has: "Extended trading hours" (settings.extendedHours),
// which adds the pre- and post-market sessions, and ADJ (settings.adjust, adj.go), which adjusts prices for
// dividends. Both are the state's, so every chart of every tab follows them.
//
// Every request for bars goes through Shell.bars: a load, a reload, a compare, a page of older bars, a
// replay's pages and the bars an indicator asks for on another interval. It puts the settings on the request,
// so no path can show bars of one kind beside bars of the other. A setting counts only where it changes
// something (optsFor): extended hours for bars within the day of an exchange that has those sessions, ADJ for
// a day's bars and longer of a symbol somebody has dividends for. A chart it doesn't count for is asked for
// exactly as before, and a change of the setting leaves it alone.
//
// A chart it does count for is loaded again when the setting changes, keeping the bars it shows in view
// (syncSlot, reloadForOpts), and so are its compares (syncCompareOpts).

// extendedName is the row of Settings › Symbol: TradingView's words.
const extendedName = "Extended trading hours"

// barsOpts is what the settings ask of a request for one symbol's bars on one interval.
type barsOpts struct {
	ext bool // with the pre- and post-market sessions (series.WithExtended)
	adj bool // adjusted for dividends
}

// barsWant is the two settings as the last sync read them. A load's goroutine reads them too, so they are
// atomic. divs is what ADJ has learned (adj.go).
type barsWant struct {
	ext, adj atomic.Bool
	divs     divBook
}

// slotOpts is a chart's part: the load that a change of the settings started, which keeps the view when it
// lands, and what the session shade was last made from.
type slotOpts struct {
	keep   loadKey
	keepOn bool
	shade  shadeKey
}

// setBarsSettings takes the two settings from the view a sync read.
func (s *Shell) setBarsSettings(v view) {
	if v.Adjust && !s.barsSet.adj.Load() {
		s.barsSet.divs.forgetFailures() // turned on again: the dividends are asked for again
	}
	s.barsSet.ext.Store(v.ExtendedHours)
	s.barsSet.adj.Store(v.Adjust)
}

// optsFor is what the settings ask of a request for symbol's bars on tf. It may be called on any goroutine.
func (s *Shell) optsFor(symbol, tf string) barsOpts {
	ext, adj := s.barsSet.ext.Load(), s.barsSet.adj.Load()
	if !ext && !adj {
		return barsOpts{}
	}
	t, err := series.ParseTf(tf)
	if err != nil {
		return barsOpts{}
	}
	intraday := t.Seconds < 86400
	return barsOpts{
		ext: ext && intraday && sessions.For(symbol).ExtendedHours(),
		adj: adj && !intraday && s.noDividends(symbol) == "",
	}
}

// keyOf is what a load of symbol on tf asks for under the settings as they are.
func (s *Shell) keyOf(symbol, tf string) loadKey { return loadKey{symbol, tf, s.optsFor(symbol, tf)} }

// bars is Config.Data for a request for bars, with the settings applied to it. It may be called on any
// goroutine.
func (s *Shell) bars() Data { return barsData{Data: s.cfg.Data, s: s} }

// barsAs is bars for the bars a chart on tf is made from or cut with on another interval: a replay's update
// interval, whose bars within the day are adjusted when the chart's days are.
func (s *Shell) barsAs(tf string) Data { return barsData{Data: s.cfg.Data, s: s, as: tf} }

// barsData is a Data whose bars follow the settings.
type barsData struct {
	Data
	s  *Shell
	as string // the interval of the chart the bars are for, when it isn't the bars' own
}

func (d barsData) opts(symbol, tf string) barsOpts {
	o := d.s.optsFor(symbol, tf)
	if d.as != "" {
		o.adj = d.s.optsFor(symbol, d.as).adj
	}
	return o
}

func (d barsData) Candles(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
	o := d.opts(symbol, tf)
	if o.ext {
		ctx = series.WithExtended(ctx)
	}
	ch, err := d.Data.Candles(ctx, symbol, tf, limit)
	if err != nil || !o.adj {
		return ch, err
	}
	var short bool
	ch.Candles, short, err = d.s.adjusted(ctx, symbol, tf, ch.Candles)
	ch.Short = ch.Short || short
	return ch, err
}

func (d barsData) CandlesBefore(ctx context.Context, symbol, tf string, end int64, limit int) (series.Chart, error) {
	o := d.opts(symbol, tf)
	if o.ext {
		ctx = series.WithExtended(ctx)
	}
	ch, err := d.Data.CandlesBefore(ctx, symbol, tf, end, limit)
	if err != nil || !o.adj {
		return ch, err
	}
	var short bool
	ch.Candles, short, err = d.s.adjusted(ctx, symbol, tf, ch.Candles)
	ch.Short = ch.Short || short
	return ch, err
}

// ExtendedLive is a Data whose live feed can follow the pre- and post-market sessions. Data.Live has no place
// for the option and its feeds are shared by every chart of a symbol and interval, so a Data that can tell
// the two apart has this method beside it; one that can't keeps a chart loaded with extended hours up to
// date in the regular session only.
type ExtendedLive interface {
	// LiveExtended is Data.Live for a chart whose bars were loaded with extended hours.
	LiveExtended(symbol, provider, tf string, out func(live.Update)) Feed
}

// liveFeed is Data.Live for symbol's bars on tf as the settings have them.
func (s *Shell) liveFeed(symbol, provider, tf string, out func(live.Update)) Feed {
	if x, ok := s.cfg.Data.(ExtendedLive); ok && s.optsFor(symbol, tf).ext {
		return x.LiveExtended(symbol, provider, tf, out)
	}
	return s.cfg.Data.Live(symbol, provider, tf, out)
}

// reloadForOpts loads the chart the shell works on again because a setting changed what its bars are. The
// bars it shows stay until the new ones come, and those keep the view (optsKeepView).
func (s *Shell) reloadForOpts() {
	bars := s.askedBars
	if bars <= 0 {
		bars = s.rangeBars(s.shown.Symbol, s.shown.TF, s.shown.Bars)
	}
	s.load(s.shown.Symbol, s.shown.TF, bars)
	s.opts.keep, s.opts.keepOn = s.asked, true
}

// optsKeepView is whether l, which has just arrived, is the load that a change of the settings started for
// the bars on screen: it then takes their place without moving the view. It is asked once for each load.
func (s *Shell) optsKeepView(l *loaded) bool {
	o := &s.opts
	keep := o.keepOn && o.keep == s.asked
	o.keepOn = false
	d := s.chart.Data()
	return keep && d != nil && len(d.Bars) > 0 && len(l.data.Bars) > 0 && d.Symbol == l.data.Symbol && d.Tf == l.data.Tf
}

// syncCompareOpts loads the compares again whose bars the settings now ask for differently, each by its own
// symbol: a stock beside a crypto chart is adjusted, and the crypto chart isn't loaded again for it.
func (s *Shell) syncCompareOpts() {
	changed := false
	for _, it := range s.compare.items {
		if s.optsFor(it.sym, it.key.tf) != it.opts {
			s.resetCompare(it)
			s.startCompareLoad(it)
			changed = true
		}
	}
	if changed {
		s.showCompares()
	}
}

// shadeKey is what a chart's session shade was made from: its bars by their array, count and last time.
type shadeKey struct {
	first *series.Candle
	n     int
	last  int64
	ext   bool
}

// shadeSessions marks the bars outside the regular session on the chart the shell works on, when it was loaded
// with extended hours, and takes the marks away when it wasn't. It runs in every frame and does its work only
// when the bars changed.
func (s *Shell) shadeSessions() {
	d := s.chart.Data()
	var key shadeKey
	if d != nil && len(d.Bars) > 0 {
		key = shadeKey{&d.Bars[0], len(d.Bars), d.Bars[len(d.Bars)-1].Time, s.asked.opts.ext && s.asked.symbol == d.Symbol && s.asked.tf == d.Tf}
	}
	if key == s.opts.shade {
		return
	}
	s.opts.shade = key
	if !key.ext {
		s.chart.SetSessionShade(nil)
		return
	}
	s.chart.SetSessionShade(outOfSession(sessions.For(d.Symbol), d.Bars))
}

// outOfSession is, for each of bars, where it opened in its day on ex: before the open, after the close (or on
// a day without a session), or in the regular session.
func outOfSession(ex sessions.Exchange, bars []series.Candle) []chart.SessionPart {
	out := make([]chart.SessionPart, len(bars))
	var day sessions.Day
	have := false
	for i, b := range bars {
		t := time.Unix(b.Time, 0)
		if !have || t.Before(day.Start) || !t.Before(day.End) {
			day, have = ex.DayAt(t)
			if !have {
				return nil // an exchange without hours has nothing to shade
			}
		}
		switch {
		case t.Before(day.Open):
			out[i] = chart.PreMarket
		case !t.Before(day.Close):
			out[i] = chart.PostMarket
		}
	}
	return out
}
