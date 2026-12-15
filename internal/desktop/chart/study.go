// That a histogram's 0 is on the price scale, when the histogram has values in view, is from TradingView
// Lightweight Charts, Apache-2.0, src/model/series.ts (_autoscaleInfoImpl merges the histogram's base
// into its range, and has no range without a value in the visible bars).

package chart

import (
	"image/color"
	"math"

	"tradecraft/internal/desktop/chart/dash"
	"tradecraft/internal/desktop/chart/scale"
)

// SeriesKind is how a study's series is drawn.
type SeriesKind uint8

const (
	// LineSeries is a line through the values, in pieces where there are none.
	LineSeries SeriesKind = iota
	// HistogramSeries is a column from 0 to each value.
	HistogramSeries
	// DotsSeries is a dot on each value, as Parabolic SAR has.
	DotsSeries
)

// Series is one output of a study.
type Series struct {
	Kind  SeriesKind
	Label string
	Color color.NRGBA
	Width float32 // of a line, in dp; 1 when 0
	// Dash is the pattern of a LineSeries' dashes in dp, as dash.Dashed(Width) and dash.Dotted(Width) have it;
	// none for a solid line.
	Dash dash.Pattern
	// Values has one value per display bar (see DisplayBars), NaN where there is none. Values after the
	// last bar's are drawn where bars would be after it, up to the plot's right edge. With fewer values
	// than bars the bars at the end have none, as after a live bar that the study hasn't been computed
	// for yet.
	Values []float64
	Colors []color.NRGBA // HistogramSeries: a colour per value, or nil; the zero colour is Color
	Breaks []bool        // LineSeries: a new piece of line starts at each true
	// Through is, for a LineSeries, the bars without a value that the line goes through to its next one, as that
	// of a higher timeframe whose values are on the bars that close it. It ends at any other bar without one.
	Through []bool
}

// Study is an indicator as the chart draws it: its series, and how they are scaled.
type Study struct {
	ID   string // the indicator's uid; a study without one has no buttons in the legend
	Name string // the legend's text
	// Args follows the name in the legend in a quieter colour, as an indicator's inputs do on TradingView
	// ("9 close" after "EMA").
	Args string
	// Pane is 0 for the price pane, where the studies are drawn over the bars in their order.
	Pane   int
	Series []Series
	Levels []float64
	// Markers are shapes over, under and on the price pane's bars, whatever the study's pane, as
	// Lightweight Charts' series markers of the main series (see markers.go).
	Markers []Marker
	// BarColors is a colour per display bar for candles, hollow candles and bars, body, border and wick
	// together, in the price pane (Pine's barcolor). The zero colour keeps the bar's own. A later study's
	// colour wins over an earlier one's.
	BarColors []color.NRGBA
	// Profile is a volume profile behind the price pane's bars, whatever the study's pane (see profile.go).
	Profile      *Profile
	NoAutoscale  bool // the price scale doesn't fit the study's values
	VolumeFormat bool
	// Precision is how many decimals the values have in the legend, on the pane's axis and in its tags: 0
	// for the symbol's price precision, as the price axis has it (scale.Precision of the last close, with
	// zeros past 2 left out), or that many always, as TradingView prints an oscillator such as the RSI
	// with 2 (Ruling 1b-AD). VolumeFormat wins over it.
	Precision int
	// A study that is hidden, failed (Err) or still being computed (Pending) draws nothing.
	Hidden  bool
	Err     string
	Pending bool
	// Generation is the chart's Generation of the display bars the values were computed on. With another
	// one SetStudies takes the study as Pending. 0 takes the values as being for the bars there are.
	Generation uint64

	// exact is for a study made from an Overlay, which is drawn only when it has exactly one value per
	// display bar, as 1a's overlays were.
	exact bool
}

// SetStudies replaces the studies the chart draws, and Data.Lines with them. The view stays where it
// is. The chart takes ownership of st, its series and their slices, as SetSeries does of its data.
//
// The values are for the display bars of the study's Generation. Studies for bars that are gone stay
// until the next SetStudies, as Pending (see Generation). A live bar that only adds or changes the last
// bar leaves the studies as they are: they draw the values they have.
func (c *Chart) SetStudies(st []Study) {
	c.dataVer++
	c.marksChanged()
	c.fromLines = false
	c.markStale(st)
	if c.hidden.on {
		c.hidden.kept = st
	} else {
		c.studies = st
	}
	if c.data != nil {
		c.data.Lines = nil
	}
}

// markStale marks the studies of st that were computed on other display bars as Pending.
func (c *Chart) markStale(st []Study) {
	for i := range st {
		if g := st[i].Generation; g != 0 && g != c.gen {
			st[i].Pending = true
		}
	}
}

// Studies is the studies the chart has, also while they are hidden (SetHideStudies). They are the chart's,
// for reading only: changes go through SetStudies.
func (c *Chart) Studies() []Study {
	if c.hidden.on {
		return c.hidden.kept
	}
	return c.studies
}

// hiddenStudies is what SetHideStudies keeps.
type hiddenStudies struct {
	on   bool
	kept []Study // the studies, while on
}

// SetHideStudies hides the studies or shows them again: the drawing column's Hide indicators. Hidden, none is
// drawn, nor its pane, nor its row of the legend, and the price pane has the whole height; the chart keeps
// them, and SetStudies while they are hidden replaces what it keeps. Nothing of the state changes.
func (c *Chart) SetHideStudies(on bool) {
	if on == c.hidden.on {
		return
	}
	c.hidden.on = on
	if on {
		c.hidden.kept, c.studies = c.studies, nil
	} else {
		c.studies, c.hidden.kept = c.hidden.kept, nil
		c.markStale(c.studies)
	}
	c.dataVer++
	c.marksChanged()
}

// HidesStudies is whether the studies are hidden.
func (c *Chart) HidesStudies() bool { return c.hidden.on }

// Generation goes up whenever display bars that studies' values were computed on move or go: with
// SetSeries, with SetType to or from a type that doesn't show the raw bars as they are, and with a live
// bar (AppendBar, UpdateLastBar) that changes another display bar than the last. The studies of
// SetStudies are then Pending until they are set again. A computation that takes DisplayBars notes the
// Generation with them and gives it to its studies, so that values for bars that are gone by the time
// they come aren't drawn.
func (c *Chart) Generation() uint64 { return c.gen }

// studyLabel is v as the legend and an indicator pane print a value of a study with that VolumeFormat
// and Precision, in a chart whose symbol has dec decimals (frame.decimals).
func studyLabel(volume bool, precision, dec int, v float64) string {
	switch {
	case volume:
		return scale.FormatVolume(v)
	case precision > 0:
		return scale.FormatFixed(v, precision)
	}
	if math.Abs(v) >= 1e6 {
		return scale.FormatValueUpTo(v, dec)
	}
	return scale.FormatFixed(v, dec)
}

// barsReplaced is what Generation says: the display bars under the studies moved or went.
func (c *Chart) barsReplaced() {
	c.gen++
	c.studiesPending()
}

// linesToStudies makes the studies from Data.Lines, one for each overlay.
func (c *Chart) linesToStudies() {
	var lines []Overlay
	if c.data != nil {
		lines = c.data.Lines
	}
	c.marksChanged()
	c.studies, c.fromLines = nil, len(lines) > 0
	if len(lines) == 0 {
		return
	}
	c.studies = make([]Study, len(lines))
	for i, l := range lines {
		c.studies[i] = Study{
			Name:   l.Label,
			Series: []Series{{Kind: LineSeries, Label: l.Label, Color: l.Color, Width: l.Width, Values: l.Values}},
			exact:  true,
		}
	}
}

// syncLines points the studies made from Data.Lines at the lines' values again, after they were
// appended to.
func (c *Chart) syncLines() {
	if !c.fromLines {
		return
	}
	for i := range min(len(c.studies), len(c.data.Lines)) {
		c.studies[i].Series[0].Values = c.data.Lines[i].Values
	}
}

// newBars is what the studies do when the display bars are replaced: those made from Data.Lines are
// made again, and the others wait for their values (Pending).
func (c *Chart) newBars() {
	if c.fromLines || c.data != nil && len(c.data.Lines) > 0 {
		c.linesToStudies()
		return
	}
	c.studiesPending()
}

// studiesPending marks the studies as waiting for new values. Lines' studies are left as they are: they
// aren't drawn without a value for each display bar.
func (c *Chart) studiesPending() {
	c.marksChanged()
	if c.fromLines {
		return
	}
	for i := range c.studies {
		c.studies[i].Pending = true
	}
}

// drawsOn is whether s is drawn on the pane.
func (c *Chart) drawsOn(s *Study, pane int) bool {
	if s.Pane != pane || s.Hidden || s.Err != "" || s.Pending {
		return false
	}
	if s.exact {
		for i := range s.Series {
			if len(s.Series[i].Values) != len(c.disp.bars) {
				return false
			}
		}
	}
	return true
}

// width is the line's width in dp.
func (s *Series) width() float32 {
	if s.Width == 0 {
		return 1
	}
	return s.Width
}

// breakAt is whether a new piece of line starts at value i.
func (s *Series) breakAt(i int) bool { return i < len(s.Breaks) && s.Breaks[i] }

// colorAt is the colour of a histogram's column i.
func (s *Series) colorAt(i int) color.NRGBA {
	if i < len(s.Colors) && s.Colors[i] != (color.NRGBA{}) {
		return s.Colors[i]
	}
	return s.Color
}

// throughAt is whether the line goes through value i, which isn't there.
func (s *Series) throughAt(i int) bool { return i < len(s.Through) && s.Through[i] }

// beside is the value next to i in direction d (-1 or 1), over the ones the line goes through, and whether the
// line reaches it.
func (s *Series) beside(i, d, n int) (int, bool) {
	for i += d; i >= 0 && i < n; i += d {
		if finite(s.Values[i]) {
			return i, true
		}
		if !s.throughAt(i) {
			break
		}
	}
	return 0, false
}

// studyDrawn is the values of a series with n of them that f draws: from the first bar drawn to one
// past the plot's right edge, which can be after the last bar. lo > hi when there are none.
func (f *frame) studyDrawn(n int) (lo, hi int) {
	_, right := f.view.Strict()
	return f.dlo, min(right+1, f.values(n)-1)
}

// values is how many of n values f draws: all, or in replay those up to the cut.
func (f *frame) values(n int) int {
	if f.cut > 0 {
		return min(n, f.cut)
	}
	return n
}

// studySpan widens lo..hi to the values of the studies on the pane that are in f's view, which are those
// in the strict visible range, as the bars are. A histogram's span includes its 0 when it has a value there.
func (c *Chart) studySpan(f *frame, pane int, lo, hi float64) (float64, float64) {
	_, right := f.view.Strict()
	for i := range c.studies {
		s := &c.studies[i]
		if s.NoAutoscale || !c.drawsOn(s, pane) {
			continue
		}
		for j := range s.Series {
			sr := &s.Series[j]
			seen := false
			n := f.values(len(sr.Values))
			for _, v := range sr.Values[min(f.lo, n):min(right+1, n)] {
				if finite(v) {
					lo, hi, seen = math.Min(lo, v), math.Max(hi, v), true
				}
			}
			if !seen && len(sr.Through) > 0 && n > 0 {
				// The line crosses the view between two values outside it.
				at := min(f.lo, n-1)
				a, okA := sr.beside(at, -1, n)
				b, okB := sr.beside(at, 1, n)
				if okA && okB {
					va, vb := sr.Values[a], sr.Values[b]
					lo, hi = math.Min(lo, math.Min(va, vb)), math.Max(hi, math.Max(va, vb))
				}
			}
			if sr.Kind == HistogramSeries && seen {
				lo, hi = math.Min(lo, 0), math.Max(hi, 0)
			}
		}
	}
	return c.compareSpan(f, pane, lo, hi)
}
