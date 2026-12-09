package chart

// Type is a chart type.
type Type uint8

// The chart types, in the order of web/js/chart.js CHART_TYPES.
const (
	Candles Type = iota
	HollowCandles
	Bars
	HeikinAshi
	Line
	LineMarkers
	StepLine
	Area
	Baseline
	Columns
	Renko
	LineBreak
	RangeBars
	Kagi
	PointFigure
)

// Types lists the chart types in menu order.
var Types = [15]Type{
	Candles, HollowCandles, Bars, HeikinAshi, Line, LineMarkers, StepLine, Area, Baseline,
	Columns, Renko, LineBreak, RangeBars, Kagi, PointFigure,
}

var typeNames = [len(Types)]struct{ id, name string }{
	Candles:       {"candles", "Candles"},
	HollowCandles: {"hollow", "Hollow candles"},
	Bars:          {"bars", "Bars"},
	HeikinAshi:    {"heikin", "Heikin Ashi"},
	Line:          {"line", "Line"},
	LineMarkers:   {"linemarkers", "Line with markers"},
	StepLine:      {"step", "Step line"},
	Area:          {"area", "Area"},
	Baseline:      {"baseline", "Baseline"},
	Columns:       {"columns", "Columns"},
	Renko:         {"renko", "Renko"},
	LineBreak:     {"linebreak", "Line break"},
	RangeBars:     {"range", "Range bars"},
	Kagi:          {"kagi", "Kagi"},
	PointFigure:   {"pnf", "Point & figure"},
}

// ID is the type's id in saved layouts, the same as the browser UI's.
func (t Type) ID() string { return typeNames[t].id }

// Name is the type's name in menus.
func (t Type) Name() string { return typeNames[t].name }

// ParseType is the type with that ID.
func ParseType(id string) (Type, bool) {
	for _, t := range Types {
		if t.ID() == id {
			return t, true
		}
	}
	return Candles, false
}

// PriceOnly is whether the type's bars are built from price alone and so have no volume
// (PRICE_ONLY in web/js/chart.js).
func (t Type) PriceOnly() bool {
	switch t {
	case Renko, LineBreak, Kagi, PointFigure:
		return true
	}
	return false
}

// rebuilt is whether the type's bars are made by a transform in internal/series. The other
// types show the raw bars as they are.
func (t Type) rebuilt() bool { return t == HeikinAshi || !t.perRawBar() }

// perRawBar is whether the type shows one bar for each raw bar.
func (t Type) perRawBar() bool { return !t.PriceOnly() && t != RangeBars }

// TimeBased is whether the type shows one bar for each of the symbol's bars, at its time: not Renko, Line
// break, Kagi, Point & figure or Range, whose bars are made of prices alone and fall elsewhere.
func (t Type) TimeBased() bool { return t.perRawBar() }
