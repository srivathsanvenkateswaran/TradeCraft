package shell

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"golang.org/x/image/math/fixed"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// loadKey is what a load asked for.
type loadKey struct{ symbol, tf string }

// loaded is a load's result: the chart's data and the symbol that was asked for, which the data's may
// differ from when Data resolved it.
type loaded struct {
	asked   string
	data    *chart.Data
	dropped int // bars cleanBars dropped
}

// load starts loading bars of symbol on tf. The load before it is cancelled and its result dropped. The
// chart keeps what it shows until the bars arrive, as TradingView's does, with the loading dots in its
// legend. A chart with no bars shows the new symbol's title meanwhile.
//
// The chart gets a copy of the bars (see chart.SetSeries), because Data may hand out its cache's. Times
// are shifted to the local time zone unless the state says UTC.
func (s *Shell) load(symbol, tf string, bars int) {
	data, now, utc := s.cfg.Data, s.cfg.Now, s.shown.UTC
	s.asked, s.loadErr, s.loading = loadKey{symbol, tf}, nil, true
	if d := s.chart.Data(); d == nil || len(d.Bars) == 0 {
		s.chart.SetSeries(&chart.Data{Symbol: symbol, Tf: tf})
	}
	s.loads.Start(symbol+" "+tf, func(ctx context.Context) (*loaded, error) {
		ch, err := data.Candles(ctx, symbol, tf, bars)
		if err != nil {
			return nil, err
		}
		// The chart's timeframe is what came back, or what was asked for if that says nothing usable.
		t, perr := series.ParseTf(ch.Tf)
		if perr != nil {
			ch.Tf = tf
			t, _ = series.ParseTf(tf)
		}
		if ch.Symbol == "" {
			ch.Symbol = symbol
		}
		kept, dropped := cleanBars(slices.Clone(ch.Candles))
		if len(kept) == 0 && dropped > 0 {
			// Bars came, but none can be drawn: that is a fault of the data, not a market without any.
			return nil, fmt.Errorf("%d bars had no price", dropped)
		}
		intraday := t.Seconds < 86400
		d := &chart.Data{
			Symbol: ch.Symbol, Tf: ch.Tf, Provider: ch.Provider, Bars: kept,
			Time: scale.TimeFormat{TimeVisible: intraday, SecondsVisible: t.Seconds < 60},
		}
		if !utc {
			d.Shift = scale.Shift(intraday, now())
		}
		return &loaded{asked: symbol, data: d, dropped: dropped}, nil
	})
}

// cleanBars is bars without those whose open, high, low or close isn't a finite number (1a Ruling KK):
// one such bar leaves Heikin Ashi empty from there on, and the browser would draw it. It reuses bars'
// array, whose order it keeps.
func cleanBars(bars []series.Candle) (kept []series.Candle, dropped int) {
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	kept = bars[:0]
	for _, b := range bars {
		if finite(b.Open) && finite(b.High) && finite(b.Low) && finite(b.Close) {
			kept = append(kept, b)
		}
	}
	return kept, len(bars) - len(kept)
}

// applyLoad shows the latest load's result once it has arrived, and reports whether there was one. A
// failed load empties the chart but for the asked symbol's title, and the chart area says why. When Data
// resolved the symbol to another id, the state gets that id, if the pane still has the one asked for.
func (s *Shell) applyLoad() bool {
	r, ok := s.loads.Take()
	if !ok {
		return false
	}
	// How the data sources are is asked once the load has ended, whatever it brought.
	s.checkSources()
	if r.Err != nil {
		s.loadErr, s.emptyLoad = r.Err, true
		s.chart.SetSeries(&chart.Data{Symbol: s.asked.symbol, Tf: s.asked.tf})
		return true
	}
	l := r.Val
	s.emptyLoad = len(l.data.Bars) == 0
	if l.dropped > 0 {
		logf("%s on %s: %d bars without a price were left out", l.data.Symbol, l.data.Tf, l.dropped)
	}
	s.chart.SetSeries(l.data)
	if got := l.data.Symbol; got != l.asked && s.shown.Symbol == l.asked {
		// The shown view has it first, so that the write doesn't load the chart again.
		s.shown.Symbol, s.asked.symbol = got, got
		s.change(func(_ *state.State, p *state.Pane) {
			if p.Symbol != nil && *p.Symbol == l.asked {
				p.Symbol = &got
			}
		})
	}
	return true
}

// The chart area's message, from TradingView's card over an empty chart (measurements file, section 14.2):
// a title, a line of text under it and a button under that, centred in the chart.
const (
	msgTitleSize = unit.Sp(18)
	msgTextSize  = unit.Sp(16)
	msgLine      = unit.Dp(24) // both lines' height
	msgGap       = unit.Dp(12) // under the title
	msgMaxWidth  = unit.Dp(640)
	msgPadding   = unit.Dp(12) // the card's, around the text
	msgButtonGap = unit.Dp(20) // between the text and the button
)

// changeSymbol is the button under the message: TradingView's words.
const changeSymbol = "Change symbol"

// message is what the chart area says, title first, or "" when it has something to show or is loading.
// another is whether another symbol may help, which the button under the message then offers. It goes by
// s.loading, which is as of the start of the frame, and the chart's Status, which is as of its Layout in
// this frame.
func (s *Shell) message() (title, detail string, another bool) {
	if s.loading {
		return "", "", false
	}
	if s.loadErr != nil {
		return fmt.Sprintf("Couldn't load %s on %s.", s.asked.symbol, s.asked.tf), s.loadErr.Error(), true
	}
	switch s.chart.Status() {
	case chart.NoBars:
		return "No data for this symbol and timeframe.", "", true
	case chart.NothingToShow:
		return "This chart type's box size is too small for these bars.", "", false
	}
	return "", "", false
}

// layoutMessage draws the message over the chart, which has been laid out in this frame so that its
// Status is current.
func (s *Shell) layoutMessage(gtx layout.Context) {
	title, detail, another := s.message()
	r := s.regions.chart
	// The button's clicks are read also when it isn't drawn any more, so that none is left for later.
	for s.msgButton.Clicked(gtx) {
		if another && s.header.onSymbol != nil {
			s.header.onSymbol()
		}
	}
	if title == "" || r.Empty() {
		return
	}
	width := min(gtx.Dp(msgMaxWidth), r.Dx()-2*gtx.Dp(msgPadding))
	if width <= 0 {
		return
	}
	line := gtx.Dp(msgLine)
	head := s.centredText(gtx, title, msgTitleSize, font.SemiBold, width, line)
	height := head.size.Y
	var body centred
	if detail != "" {
		body = s.centredText(gtx, detail, msgTextSize, font.Normal, width, line)
		height += gtx.Dp(msgGap) + body.size.Y
	}
	// The button, as under tradingview.com's message for a symbol that doesn't exist: the kit's main
	// button, which is its 34 dp with the inverted fill.
	var button op.CallOp
	var buttonSize image.Point
	if another {
		s.msgButton.Kind, s.msgButton.Label = kit.Primary, changeSymbol
		bgtx := gtx
		bgtx.Constraints = layout.Constraints{Max: image.Pt(width, r.Dy())}
		m := op.Record(gtx.Ops)
		buttonSize = s.msgButton.Layout(bgtx, s.th).Size
		button = m.Stop()
		height += gtx.Dp(msgButtonGap) + buttonSize.Y
	}
	y := r.Min.Y + (r.Dy()-height)/2
	head.add(gtx.Ops, image.Pt(r.Min.X+(r.Dx()-head.size.X)/2, y))
	y += head.size.Y
	if detail != "" {
		y += gtx.Dp(msgGap)
		body.add(gtx.Ops, image.Pt(r.Min.X+(r.Dx()-body.size.X)/2, y))
		y += body.size.Y
	}
	if another {
		t := op.Offset(image.Pt(r.Min.X+(r.Dx()-buttonSize.X)/2, y+gtx.Dp(msgButtonGap))).Push(gtx.Ops)
		button.Add(gtx.Ops)
		t.Pop()
	}
}

// centred is text recorded by centredText, to be put at the top left of its box.
type centred struct {
	call op.CallOp
	size image.Point
}

func (c centred) add(ops *op.Ops, at image.Point) {
	defer op.Offset(at).Push(ops).Pop()
	c.call.Add(ops)
}

// centredText records s broken between words into lines of at most width px, each line centred in the
// box, which is as wide as the longest line, and lineHeight px high. It is labelled with s for screen
// readers and kittest.
func (s *Shell) centredText(gtx layout.Context, str string, size unit.Sp, weight font.Weight, width, lineHeight int) centred {
	f := s.th.Font
	f.Weight = weight
	s.shaper.LayoutString(text.Parameters{
		Font: f, PxPerEm: fixed.I(gtx.Sp(size)), MaxWidth: width, Locale: gtx.Locale,
	}, str)
	type line struct {
		glyphs       []text.Glyph
		start, end   fixed.Int26_6 // the x of its first glyph, and where its last visible one ends
		ascent, desc int
	}
	var lines []line
	cur := line{}
	for g, ok := s.shaper.NextGlyph(); ok; g, ok = s.shaper.NextGlyph() {
		if len(cur.glyphs) == 0 {
			cur.start, cur.ascent, cur.desc = g.X, g.Ascent.Ceil(), g.Descent.Ceil()
		}
		cur.glyphs = append(cur.glyphs, g)
		// The space a line was broken at isn't part of its width.
		if g.Bounds.Max.X > g.Bounds.Min.X {
			cur.end = g.X + g.Advance
		}
		if g.Flags&text.FlagLineBreak != 0 {
			lines, cur = append(lines, cur), line{}
		}
	}
	if len(cur.glyphs) > 0 {
		lines = append(lines, cur)
	}
	boxW := 0
	for _, l := range lines {
		boxW = max(boxW, (l.end - l.start).Ceil())
	}
	col := s.th.Text
	m := op.Record(gtx.Ops)
	for i, l := range lines {
		top := int(math.Round(float64(lineHeight-l.ascent-l.desc) / 2))
		x := float32(boxW-(l.end-l.start).Ceil()) / 2
		fillGlyphs(gtx.Ops, s.shaper, l.glyphs, f32.Pt(x, float32(i*lineHeight+top+l.ascent)), col)
	}
	box := image.Pt(boxW, len(lines)*lineHeight)
	area := clip.Rect{Max: box}.Push(gtx.Ops)
	semantic.LabelOp(str).Add(gtx.Ops)
	area.Pop()
	return centred{m.Stop(), box}
}

// fillGlyphs paints glyphs as one path, the first one's origin at at.
func fillGlyphs(ops *op.Ops, shaper *text.Shaper, gs []text.Glyph, at f32.Point, col color.NRGBA) {
	defer op.Affine(f32.AffineId().Offset(at)).Push(ops).Pop()
	paint.FillShape(ops, col, clip.Outline{Path: shaper.Shape(gs)}.Op())
}
