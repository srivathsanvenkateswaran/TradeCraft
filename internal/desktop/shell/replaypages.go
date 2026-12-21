package shell

import (
	"errors"
	"slices"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/replay"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// A replay's bars (overview, "Where history comes from"). A chart replays on the bars its load brought while
// the start is among them. A start before them asks Data.CandlesBefore for a window around it, replayContext
// bars before and replayPage after, and the chart shows that window in place of its load's bars; as the cut
// comes within replayAhead bars of the window's end, the next replayPage bars are asked for and joined after
// it, until they reach the load's bars, which are then joined too. While a page that the next step needs is
// missing, the replay waits: play stays on and no step is taken. A source without older bars (ErrNoHistory)
// moves the start to the chart's first bar, and a toast says so. A page that fails pauses the replay and says
// so; it is asked again once olderBackoff has passed.
//
// With an update interval shorter than the chart's, the chart also holds that interval's bars, paged the
// same way, which its forming bar is built from (replay.Forming).

// joinNewer puts newer after have without a repeat: a bar of newer whose time is have's last bar's or earlier
// is dropped. Both are ascending. The result is a new slice.
func joinNewer(have, newer []series.Candle) []series.Candle {
	if len(have) > 0 {
		i := 0
		for i < len(newer) && newer[i].Time <= have[len(have)-1].Time {
			i++
		}
		newer = newer[i:]
	}
	out := make([]series.Candle, 0, len(have)+len(newer))
	return append(append(out, have...), newer...)
}

// newReplayData is what a load that came for the chart the shell works on does to its replay: the window and
// the pages were for the bars before it.
func (s *Shell) newReplayData(d *chart.Data) {
	rs := &s.replay
	if rs.ask.kind != noPage {
		s.older.stop()
	}
	rs.data, rs.window, rs.loaded, rs.to, rs.joined, rs.noHistory, rs.ask = d, false, nil, 0, true, false, pageAsk{}
	if lb := &rs.lower; lb.tf != "" {
		if lb.pages != nil {
			lb.pages.stop()
		}
		rs.lower = lowerBars{pages: lb.pages}
	}
}

// askWindow asks for the window of bars around the moment at, which is before the chart's bars, and reports
// whether the cut waits for it: not when the source has no older bars or the bars are all it has.
func (s *Shell) askWindow(at int64) bool {
	rs := &s.replay
	if rs.noHistory || s.loadedAll && !rs.window {
		return false
	}
	d := s.chart.Data()
	end := at + replayPage*replay.Duration(d.Tf)
	if rs.ask.kind == windowPage && rs.ask.end == end {
		return true
	}
	// An ask that the pages refuse, during their wait after an error, is made again (replayRetry).
	if s.older.ask(s.bars(), d.Symbol, d.Tf, end, replayContext+replayPage) {
		rs.ask = pageAsk{windowPage, end, replayContext + replayPage}
	}
	return true
}

// askNewer asks for the bars after the window's end, unless they are asked for.
func (s *Shell) askNewer() {
	rs := &s.replay
	if rs.joined || rs.ask.kind != noPage {
		return
	}
	d := s.chart.Data()
	end := rs.to + replayPage*replay.Duration(d.Tf)
	if s.older.ask(s.bars(), d.Symbol, d.Tf, end, replayPage) {
		rs.ask = pageAsk{newerPage, end, replayPage}
	}
}

// askLower asks for the update interval's bars from the forming bar that opened at open on, or for the next
// page of them, unless they are asked for.
func (s *Shell) askLower(open int64) {
	rs := &s.replay
	lb := &rs.lower
	d := s.chart.Data()
	step := s.formingStep(d.Tf)
	if step == "" || lb.asked.kind != noPage {
		return
	}
	if lb.tf != step {
		if lb.pages != nil {
			lb.pages.stop()
		}
		*lb = lowerBars{tf: step, pages: lb.pages}
	}
	if lb.pages == nil {
		lb.pages = newOlderBars(s.cfg.Wake)
	}
	dur := replay.Duration(step)
	end := open + replayPage/2*dur // half a page before the forming bar's open, half after
	if len(lb.bars) > 0 && lb.from <= open {
		end = lb.to + replayPage*dur
	}
	if lb.pages.ask(s.barsAs(d.Tf), d.Symbol, step, end, replayPage) {
		lb.asked = pageAsk{newerPage, end, replayPage}
	}
}

// takeReplayPages takes the pages that came for the chart the shell works on.
func (s *Shell) takeReplayPages() {
	rs := &s.replay
	if d := s.chart.Data(); rs.data != nil && d != rs.data {
		// A load came, of another interval perhaps. The pages on their way, or just arrived, were for the bars
		// before it; those of the new ones are asked for when they are cut (prepareCut).
		s.older.stop()
		rs.ask = pageAsk{}
		if lb := &rs.lower; lb.pages != nil {
			lb.pages.stop()
			lb.asked = pageAsk{}
		}
	}
	came := false
	if p, err, ok := s.older.take(); ok && rs.ask.kind != noPage && p.end == rs.ask.end {
		kind := rs.ask.kind
		rs.ask = pageAsk{}
		came = true
		switch {
		case errors.Is(err, ErrNoHistory):
			rs.noHistory, rs.joined = true, true
			if kind == windowPage {
				s.noOlderBars()
			}
		case err != nil:
			s.replayPageFailed(err)
		case kind == windowPage:
			s.setWindow(p)
			s.rp.failSaid = false
		default:
			s.addNewer(p)
			s.rp.failSaid = false
		}
	}
	if lb := &rs.lower; lb.pages != nil {
		if p, err, ok := lb.pages.take(); ok && lb.asked.kind != noPage && p.end == lb.asked.end {
			lb.asked = pageAsk{}
			came = true
			switch {
			case errors.Is(err, ErrNoHistory):
				lb.none = true
				s.host.Toast("This data source has no bars of the update interval: the chart replays its own bars.", kit.Info)
			case err != nil:
				s.replayPageFailed(err)
			default:
				s.addLower(p)
				s.rp.failSaid = false
			}
		}
	}
	if came {
		s.rp.waiting = false
		if s.rp.stepping && !rs.cutOK {
			s.prepareCut()
		}
	}
}

// noOlderBars is a window that the source couldn't give: the replay starts at the chart's first bar instead,
// as TradingView's moves "a start before the data" to the first available bar (section 33.9).
func (s *Shell) noOlderBars() {
	rp := &s.rp
	s.host.Toast("This chart's data source has no older bars: the replay starts at its first bar.", kit.Info)
	d := s.chart.Data()
	if !rp.stepping || !rp.start || d == nil || len(d.Bars) == 0 {
		return
	}
	at := ta.EarliestEndOf(d.Symbol, d.Bars[0].Time, d.Tf)
	if at <= rp.stepAt {
		return
	}
	// The whole step goes to the new start: every chart is cut there.
	rp.stepAt = at
	for _, sl := range s.slots {
		if s.replaying(sl) {
			sl.replay.at, sl.replay.cutOK = at, false
		}
	}
}

// replayPageFailed pauses the replay and says why; the page is asked again once the pages' wait after an error
// has passed (replayRetry).
func (s *Shell) replayPageFailed(err error) {
	s.pauseReplay()
	// Once while a source keeps failing: the retries that fail say nothing more until a page has come.
	if rp := &s.rp; !rp.failSaid {
		rp.failSaid, rp.failToasts = true, rp.failToasts+1
		s.host.Toast("Couldn't load the bars the replay needs: "+err.Error()+". The replay is paused.", kit.Failure)
	}
}

// setWindow shows a window of older bars in place of the chart's load: from now on the replay pages after it.
func (s *Shell) setWindow(p olderPage) {
	rs := &s.replay
	d := s.chart.Data()
	bars, _ := cleanBars(slices.Clone(p.bars))
	if len(bars) == 0 {
		rs.noHistory, rs.joined = true, true
		s.noOlderBars()
		return
	}
	if !rs.window {
		rs.loaded = slices.Clone(d.Bars)
	}
	rs.window, rs.to, rs.joined = true, p.end, false
	if len(rs.loaded) > 0 && rs.to > rs.loaded[0].Time {
		bars, rs.joined = joinNewer(bars, rs.loaded), true
	}
	nd := *d
	nd.Bars, nd.Late = bars, max(d.Late, p.late)
	s.chart.SetSeries(&nd)
	rs.data = &nd
}

// addNewer joins a page of newer bars after the window.
func (s *Shell) addNewer(p olderPage) {
	rs := &s.replay
	d := s.chart.Data()
	newer, _ := cleanBars(slices.Clone(p.bars))
	bars := joinNewer(d.Bars, newer)
	rs.to = max(rs.to, p.end)
	if len(rs.loaded) > 0 && rs.to > rs.loaded[0].Time {
		bars, rs.joined = joinNewer(bars, rs.loaded), true
	}
	if rs.to > s.cfg.Now().Unix() {
		rs.joined = true // there is nothing newer to ask for
	}
	if len(bars) == len(d.Bars) {
		return
	}
	nd := *d
	nd.Bars, nd.Late = bars, max(d.Late, p.late)
	s.chart.ReplaceSeries(&nd)
	rs.data = &nd
	if rs.shownFor == d {
		rs.shownFor = &nd // the same cut over the same bars, with newer ones after it
	}
}

// addLower joins a page of the update interval's bars.
func (s *Shell) addLower(p olderPage) {
	lb := &s.replay.lower
	bars, _ := cleanBars(slices.Clone(p.bars))
	dur := replay.Duration(lb.tf)
	from := p.end - int64(replayPage)*dur
	if len(bars) < replayPage {
		from = min(from, p.end-int64(len(bars))*dur) // the source ran out: what is there is all
	}
	switch {
	case len(lb.bars) == 0 || from > lb.to || p.end < lb.from: // apart from what there is: in its place
		lb.bars, lb.from, lb.to = bars, from, p.end
	case from < lb.from: // an older page
		lb.bars, lb.from, lb.to = joinOlder(bars, lb.bars), from, max(lb.to, p.end)
	default:
		lb.bars, lb.to = joinNewer(lb.bars, bars), max(lb.to, p.end)
	}
	lb.done = lb.to > s.cfg.Now().Unix()
}
