package shell

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/loader"
	"tradecraft/internal/desktop/pages/financials"
	"tradecraft/internal/market"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/ta"
)

// Financials on the chart (overview, decision 22): the Indicators dialog has Built-In › Fundamentals
// (measurements 32.13), which lists the figures the chart's symbol has under their statements; a figure is
// a study with the id "fin:<metric>" and its period (FQ, FY or TTM) in its params, so it is saved, synced
// and templated as any study, and today's browser version keeps it as an indicator it doesn't know. It has
// a pane of its own, and its values step at the dates the figures were reported: a bar has the last report
// on or before it, so a replay shows nothing that was reported after its cut.
//
// A figure's points are asked for once for a symbol and a period and kept for an hour, so a replay's step
// and a live bar ask nothing.
//
// Beside tradingview.com: the statements are headings of one list, not tabs (the dialog's sources have no
// tabs of their own, P); the line is drawn as the other studies' lines; the legend has the figure's name,
// its unit and its period, not the fiscal period of the value under the crosshair.

const (
	finPrefix    = "fin:"
	finMoreLabel = "More financials"
	// finAge is how long a figure's points are kept: the reference cache's lifetime for fundamentals.
	finAge = time.Hour
	// finErrAge is how long a figure that failed isn't asked for again: a live chart runs its studies often,
	// and a source that failed would be asked at each run (P).
	finErrAge = 5 * time.Minute
)

// finCategories is the statements' order in the list (32.13); others follow as they come.
var finCategories = []string{"Income statement", "Balance sheet", "Cash flow", "Statistics", "Forecasts"}

// finNames is the figures the process has heard of, by id: a study's name and unit in the legend.
var finNames sync.Map // string to market.Metric

// finKey names a figure's points: the source they are of, the symbol, the metric and the period.
type finKey struct {
	src                    market.Source
	symbol, metric, period string
}

type finKept struct {
	pts []market.MetricPoint
	err error // what failed, asked again after finErrAge
	at  time.Time
}

var (
	finMu     sync.Mutex
	finSeries = map[finKey]finKept{}
)

// finListed is a symbol's figures as the source listed them.
type finListed struct {
	symbol string
	list   []market.Metric
}

// finParts is a shell's part of the financials: the figures of the symbols the dialog was opened for.
type finParts struct {
	metrics map[string][]market.Metric
	loads   loader.Loader[finListed]
	more    kit.Area // the details' More financials
}

func (f *finParts) busy() bool { return f.loads.Busy() }

func init() {
	addPickerSource(pickerSource{ID: "fundamentals", Name: "Fundamentals", Group: "BUILT-IN", Order: 30,
		Shown: (*Shell).hasMarket, Items: finItems, Add: finAdd})
	addStudyKind(studyKind{Prefix: finPrefix, Run: finRun, Def: finDef})
	// The figures that came are listed from the next frame.
	onSlotFrame(func(s *Shell, sl *slot, _ layout.Context, late bool) {
		if late || sl != s.cur() {
			return
		}
		f := &s.newsOf().fin
		if r, ok := f.loads.Take(); ok {
			if r.Err != nil {
				r.Val.list = nil
			}
			f.metrics[r.Val.symbol] = r.Val.list
			for _, m := range r.Val.list {
				finNames.Store(m.ID, m)
			}
			s.pickerSourcesChanged()
		}
	})
	addMenuRow(MenuMain, menuRow{ID: "financials", Order: 69, Group: 3,
		Row: func(s *Shell, _ menuCtx) (kit.MenuItem, bool) {
			return kit.MenuItem{Label: "Financials of " + ticker(s.cur().shown.Symbol)}, s.hasMarket() && s.cfg.OpenPage != nil
		},
		Act: func(s *Shell, _ menuCtx) { s.openPage(financials.Addr(s.cur().shown.Symbol, "")) },
	})
}

// finItems is the list of the dialog's chart's symbol: its figures under their statements, a line that
// says so while they are asked for, or that there are none and why.
func finItems(s *Shell) []pickerItem {
	f := &s.newsOf().fin
	sym := s.shown.Symbol
	if sl := s.picker.slot; sl != nil {
		sym = sl.shown.Symbol
	}
	list, ok := f.metrics[sym]
	if !ok {
		if f.metrics == nil {
			f.metrics = map[string][]market.Metric{}
		}
		if f.loads.Pending() != sym {
			src := s.cfg.Market
			f.loads.Wake = s.cfg.Wake
			f.loads.Start(sym, func(ctx context.Context) (finListed, error) {
				list, err := src.Metrics(ctx, sym)
				return finListed{sym, list}, err
			})
		}
		return []pickerItem{{Name: "Loading " + ticker(sym) + "'s figures…"}}
	}
	if len(list) == 0 {
		return []pickerItem{{Name: "No figures for " + ticker(sym) + ": only US companies' figures come from a free official source."}}
	}
	cats := slices.Clone(finCategories)
	for _, m := range list {
		if !slices.Contains(cats, m.Category) {
			cats = append(cats, m.Category)
		}
	}
	var items []pickerItem
	for _, cat := range cats {
		head := false
		for _, m := range list {
			if m.Category != cat {
				continue
			}
			if !head && cat != "" {
				items, head = append(items, pickerItem{Name: cat, Heading: true}), true
			}
			items = append(items, pickerItem{ID: m.ID, Name: m.Name})
		}
	}
	return items
}

// finAdd adds the figure as a study with the quarterly period, in one update. A line that isn't a figure
// adds nothing.
func finAdd(s *Shell, it pickerItem) {
	if it.ID == "" {
		return
	}
	uid, id := s.nextUID(), finPrefix+it.ID
	s.changeIndicators(func(inds []state.Indicator) []state.Indicator {
		return append(inds, state.Indicator{UID: &uid, ID: &id, Params: json.RawMessage(`{"period":"FQ"}`)})
	})
	s.host.Toast("Added "+it.Name, kit.Info)
}

// finDef is the study's definition: the figure's name and unit, its period as an input, and one line in a
// pane of its own, its figures written short (94.93B).
func finDef(ind state.Indicator) *ta.Def {
	metric := strings.TrimPrefix(*ind.ID, finPrefix)
	name := metric
	if v, ok := finNames.Load(metric); ok {
		if m := v.(market.Metric); m.Name != "" {
			name = m.Name
			if m.Unit != "" {
				name += " · " + m.Unit
			}
		}
	}
	return &ta.Def{ID: *ind.ID, Name: name, VolumeFormat: true,
		Inputs:  []ta.Input{{Key: "period", Label: "Period", Type: "select", Default: "FQ", Options: []string{"FQ", "FY", "TTM"}}},
		Outputs: []ta.Output{{Key: "value", Label: name, Kind: "line"}}}
}

// finRun is the study's values on bars: the figure's points, asked for or kept, stepped onto the bars.
func finRun(ctx context.Context, cfg *Config, ind state.Indicator, symbol, _ string, bars []series.Candle) (*ta.Result, error) {
	if cfg.Market == nil {
		return nil, errors.New("No market data is wired for financial figures")
	}
	var params struct {
		Period string `json:"period"`
	}
	json.Unmarshal(ind.Params, &params)
	if params.Period == "" {
		params.Period = "FQ"
	}
	key := finKey{cfg.Market, symbol, strings.TrimPrefix(*ind.ID, finPrefix), params.Period}
	now := cfg.Now()
	finMu.Lock()
	kept, ok := finSeries[key]
	finMu.Unlock()
	age := finAge
	if kept.err != nil {
		age = finErrAge
	}
	if !ok || now.Sub(kept.at) >= age {
		ms, err := cfg.Market.MetricSeries(ctx, symbol, key.metric, key.period)
		if ctx.Err() != nil {
			return nil, ctx.Err() // a run that was called off says nothing of the source
		}
		if err == nil && ms.Metric.ID != "" {
			finNames.Store(ms.Metric.ID, ms.Metric)
		}
		if err == nil && len(ms.Points) == 0 && ms.Missing != nil {
			err = errors.New(ms.Missing.What + ": " + ms.Missing.Why)
		}
		kept = finKept{pts: ms.Points, err: err, at: now}
		finMu.Lock()
		if len(finSeries) >= 256 {
			clear(finSeries)
		}
		finSeries[key] = kept
		finMu.Unlock()
	}
	if kept.err != nil {
		return nil, kept.err
	}
	return &ta.Result{Series: map[string][]float64{"value": stepMetric(bars, kept.pts)}}, nil
}

// stepMetric is a figure's value on each bar: that of the last point reported on or before the bar, and
// nothing before the first. pts are the oldest first; of two filings of a period the later one counts from
// its own date.
func stepMetric(bars []series.Candle, pts []market.MetricPoint) []float64 {
	out := make([]float64, len(bars))
	k, v := 0, math.NaN()
	for i := range bars {
		for k < len(pts) && pts[k].Time <= bars[i].Time {
			v = pts[k].Value
			k++
		}
		out[i] = v
	}
	return out
}

// finDetailsLink draws the details' More financials at y in a column width px wide, reads its click, and
// returns its height: the symbol's financials page, at the exchange its details name.
func (s *Shell) finDetailsLink(gtx layout.Context, y, width int) int {
	p, a := &s.watchlist.details, &s.newsOf().fin.more
	if a.Clicked(gtx) {
		s.openPage(financials.Addr(p.symbol, p.det.Exchange))
	}
	return s.detailsMore(gtx, y, width, a, finMoreLabel)
}
