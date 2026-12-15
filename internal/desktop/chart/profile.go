// The volume profiles are ported from the browser UI's web/js/volume-profile.js (VolumeProfile,
// SessionVolumeProfile and RangeVolumeProfile), which Lightweight Charts draws as primitives of the main
// series with zOrder "bottom": before the grid (src/gui/pane-widget.ts, v5.2.1), under everything else.
// Here they come right after the grid, whose dots are opaque (see drawPlotGrid).

package chart

import (
	"image"
	"image/color"
	"math"
	"slices"
	"sort"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/ta"
)

// ProfileKind is which bars a volume profile is made of.
type ProfileKind uint8

const (
	// Visible is one profile of the bars in view, against the plot's right edge (VPVR). It changes as the
	// view moves.
	Visible ProfileKind = iota
	// Sessions is a profile for each session, from the session's first bar (SVP).
	Sessions
	// FixedRange is one profile of the bars from From to To, over a band across them (FRVP).
	FixedRange
)

// Profile is a volume profile a study draws behind the bars of the price pane: rows of the volume of the bars
// that closed up and down at each price, stronger in the value area, and the point of control's line.
type Profile struct {
	Kind ProfileKind
	// Rows is how many price rows, 4 to 200. Width is how wide the busiest row is: in percent of the plot for
	// Visible (5 to 80), of the session or range for the others (5 to 100). With a NaN width there are no
	// rows, but the point of control, its label and the fixed range's band are drawn, as in the browser.
	// ValueArea is the value area's share of the volume, in percent.
	Rows             int
	Width, ValueArea float64
	// Period is the session's length for Sessions: "Day", "Week", "Month", or "Auto" for days on intraday
	// charts, months on daily ones and years on slower ones (ta.ProfilePeriod).
	Period string
	// From and To are FixedRange's first and last bar times in seconds: the first bar at or after From to
	// the last at or before To. A To of 0 is the last bar, and a From of 0 the last 150 bars.
	From, To int64
}

// The browser's rows go from 4 to 200 and its widths from 5% to 80% of the plot or 100% of a session.
const (
	minProfileRows, maxProfileRows = 4, 200
	minProfileWidth                = 5
)

// profPart is a part of a profile with a colour of its own (profileColor).
type profPart uint8

const (
	profUpVA profPart = iota // up volume in the value area
	profUp
	profDownVA
	profDown
	profPOC  // the point of control's line
	profBand // the fixed range's band
	profParts
)

var (
	profUpIn     = [...]float64{Visible: 0.45, Sessions: 0.4, FixedRange: 0.45}
	profUpOut    = [...]float64{Visible: 0.2, Sessions: 0.16, FixedRange: 0.18}
	profPOCColor = theme.Hex("#ff9800")
)

// profileColor is the browser's colour of a part of a profile of kind, before it is made to blend as the
// browser's does (Theme.onBg).
func profileColor(kind ProfileKind, part profPart) color.NRGBA {
	switch part {
	case profUpVA:
		return theme.RGBA(8, 153, 129, profUpIn[kind])
	case profUp:
		return theme.RGBA(8, 153, 129, profUpOut[kind])
	case profDownVA:
		return theme.RGBA(242, 54, 69, profUpIn[kind])
	case profDown:
		return theme.RGBA(242, 54, 69, profUpOut[kind])
	case profBand:
		return theme.RGBA(41, 98, 255, 0.06)
	}
	return profPOCColor
}

// frect is a rectangle in device pixels, which need not be whole: the browser fills its profiles' rectangles
// where they fall, with soft edges.
type frect struct{ x0, y0, x1, y1 float32 }

// profNotYet, profNone and profDone are what is known of a session's profile: not computed yet, computed
// with no profile (no price range or no volume), and computed.
const (
	profNotYet uint8 = iota
	profNone
	profDone
)

// studyProfile is a study's profile on the display bars. Its sessions' profiles are computed when they are
// first drawn, so that only what comes into view costs anything.
type studyProfile struct {
	p       *Profile
	rows    int
	spans   []ta.Span    // Sessions: the sessions; FixedRange: the range, if it has bars
	longest int          // the most bars a span has
	profs   []ta.Profile // a profile for each span, in flat
	state   []uint8      // profNotYet, profNone or profDone, for each span
	flat    []float64    // the profiles' rows
	// Visible: the profile of the bars lo to hi at the chart's data version ver. lo > hi before the first.
	vis    ta.Profile
	visOK  bool // whether vis is a profile
	lo, hi int
	ver    uint64
}

// profileState is the profiles of the drawn studies.
type profileState struct {
	// dirty says the studies or the display bars' times changed since the profiles were set up (see
	// marksChanged), and n is how many display bars there were then. A live tick that only changes prices
	// leaves both: the studies' next run brings its volume in, as SetStudies sets them up again.
	dirty bool
	n     int
	list  []studyProfile
	// builds is how many times the profiles were set up again, and visibleBuilds how many times a visible
	// range's profile was computed, for tests.
	builds, visibleBuilds int
	// splits is how many times bars were split into sessions from the first, and layouts how many times a
	// visible range's profile was laid out, for tests.
	splits, layouts int

	sessions []sessionSplit // see sessionsOf

	// The visible range's profiles as Chart.visOps records them, and what from (see addVisibleProfiles).
	visCall op.CallOp
	visKey  visKey
	visOK   bool
}

// sessionSplit is the display bars split into sessions of a period, and the bars it was made from: the
// Generation, how many there were, and the first and last one's times.
type sessionSplit struct {
	period      string
	gen         uint64
	n           int
	first, last int64
	spans       []ta.Span
}

// maxSplits is how many periods' sessions are kept. A chart has at most the four that svp offers.
const maxSplits = 4

// sessionsOf is the display bars split into sessions of period (ta.ProfileSessions). It is kept while the bars'
// times are the same, as new studies and live ticks leave them, so that it isn't made again on the UI thread
// with every run of the studies. Bars added after the last are split from the last session on.
func (c *Chart) sessionsOf(period string) []ta.Span {
	ps := &c.profiles
	bars := c.disp.bars
	n := len(bars)
	var s *sessionSplit
	for i := range ps.sessions {
		if ps.sessions[i].period == period {
			s = &ps.sessions[i]
		}
	}
	if s == nil {
		if len(ps.sessions) == maxSplits {
			ps.sessions = ps.sessions[:0]
		}
		ps.sessions = append(ps.sessions, sessionSplit{period: period, n: -1})
		s = &ps.sessions[len(ps.sessions)-1]
	}
	same := s.gen == c.gen && s.n > 0 && n >= s.n && s.first == bars[0].Time && bars[s.n-1].Time == s.last
	switch {
	case same && n == s.n:
		return s.spans
	case same && len(s.spans) > 0:
		from := s.spans[len(s.spans)-1].From
		s.spans = s.spans[:len(s.spans)-1]
		for _, sp := range ta.ProfileSessions(bars[from:], period, c.on()) {
			s.spans = append(s.spans, ta.Span{From: sp.From + from, To: sp.To + from})
		}
	default:
		s.spans = append(s.spans[:0], ta.ProfileSessions(bars, period, c.on())...)
		ps.splits++
	}
	s.gen, s.n, s.first, s.last = c.gen, n, bars[0].Time, bars[n-1].Time
	return s.spans
}

// on is whose bars the chart has, and their interval.
func (c *Chart) on() ta.On {
	if c.data == nil {
		return ta.On{}
	}
	return ta.On{Symbol: c.data.Symbol, Tf: c.data.Tf}
}

// syncProfiles sets the profiles up again for the drawn studies after the studies or the display bars' times
// changed. Sessions and ranges are found again; their profiles are computed as they are drawn.
func (c *Chart) syncProfiles() {
	ps := &c.profiles
	bars := c.disp.bars
	if !ps.dirty && len(bars) == ps.n {
		return
	}
	ps.dirty, ps.n = false, len(bars)
	ps.builds++
	list := ps.list[:0]
	for i := range c.studies {
		s := &c.studies[i]
		if s.Profile == nil || !drawsMarks(s) || len(bars) == 0 {
			continue
		}
		if len(list) < cap(list) {
			list = list[:len(list)+1]
		} else {
			list = append(list, studyProfile{})
		}
		e := &list[len(list)-1]
		e.p, e.rows = s.Profile, max(minProfileRows, min(maxProfileRows, s.Profile.Rows))
		e.lo, e.hi, e.visOK = 0, -1, false
		e.spans = e.spans[:0]
		switch s.Profile.Kind {
		case Sessions:
			tf := c.tf.Seconds
			if tf == 0 {
				tf = 86400 // what the browser takes without a timeframe
			}
			e.spans = append(e.spans, c.sessionsOf(ta.ProfilePeriod(s.Profile.Period, tf))...)
		case FixedRange:
			if sp, ok := ta.RangeSpan(bars, s.Profile.From, s.Profile.To); ok {
				e.spans = append(e.spans, sp)
			}
		}
		n := len(e.spans)
		e.longest = 1
		for _, sp := range e.spans {
			e.longest = max(e.longest, sp.To-sp.From+1)
		}
		e.state = slices.Grow(e.state[:0], n)[:n]
		clear(e.state)
		if cap(e.profs) < n {
			e.profs = make([]ta.Profile, n)
		}
		e.profs = e.profs[:n]
		need := 3 * e.rows * n
		if cap(e.flat) < need {
			e.flat = make([]float64, need)
		}
		e.flat = e.flat[:need]
		for k := range e.profs {
			o := 3 * e.rows * k
			e.profs[k] = ta.Profile{
				Up:    e.flat[o : o+e.rows : o+e.rows],
				Down:  e.flat[o+e.rows : o+2*e.rows : o+2*e.rows],
				Total: e.flat[o+2*e.rows : o+3*e.rows : o+3*e.rows],
			}
		}
	}
	// What a shorter list leaves behind keeps its buffers for the next time, without the study.
	for k := len(list); k < len(ps.list); k++ {
		ps.list[k].p = nil
	}
	ps.list = list
}

// spanProfile is the profile of e's span k, computed the first time it is asked for, or nil.
func (c *Chart) spanProfile(e *studyProfile, k int) *ta.Profile {
	if e.state[k] == profNotYet {
		s := e.spans[k]
		e.state[k] = profNone
		if ta.VolumeProfileInto(&e.profs[k], c.disp.bars[s.From:s.To+1], e.rows, e.p.ValueArea) {
			e.state[k] = profDone
		}
	}
	if e.state[k] != profDone {
		return nil
	}
	return &e.profs[k]
}

// visibleProfile is the profile of the bars in view in f, the strict visible range as the browser's
// getVisibleLogicalRange gives it, or nil. It is computed again only when those bars or the data change.
func (c *Chart) visibleProfile(f *frame, e *studyProfile) *ta.Profile {
	if f.hi <= f.lo {
		return nil
	}
	if e.lo != f.lo || e.hi != f.hi || e.ver != c.dataVer {
		e.lo, e.hi, e.ver = f.lo, f.hi, c.dataVer
		e.visOK = ta.VolumeProfileInto(&e.vis, c.disp.bars[f.lo:f.hi+1], e.rows, e.p.ValueArea)
		c.profiles.visibleBuilds++
	}
	if !e.visOK {
		return nil
	}
	return &e.vis
}

// layoutProfile lays out the profile of e as f shows it in batch's prof, in the order the browser draws: the
// band, then for each profile its rows and its point of control. Sessions out of view are left out.
func (c *Chart) layoutProfile(f *frame, e *studyProfile) {
	b := &c.batch
	for part := range b.prof {
		b.prof[part] = b.prof[part][:0]
	}
	p := e.p
	if p.Kind == Visible {
		c.profiles.layouts++
		prof := c.visibleProfile(f, e)
		if prof == nil {
			return
		}
		w := f.plotW * max(minProfileWidth, min(80, p.Width)) / 100
		c.profileRows(f, prof, p.Kind, f.plotW-w, w)
		y := f.ps.Y(prof.Lo + (float64(prof.POC)+0.5)*prof.Step)
		r := float32(f.ratio)
		for x := 0.0; x < f.plotW; x += 7 { // setLineDash([4, 3]) from the left edge, 1 wide
			b.prof[profPOC] = append(b.prof[profPOC], frect{float32(x) * r, float32(y-0.5) * r, float32(min(x+4, f.plotW)) * r, float32(y+0.5) * r})
		}
		return
	}
	left, right := f.view.Logical()
	// SessionVolumeProfile skips the sessions that end more than a bar before the view or start more than a
	// bar after it. RangeVolumeProfile draws its range wherever it is.
	first := 0
	if p.Kind == Sessions {
		first = sort.Search(len(e.spans), func(k int) bool { return float64(e.spans[k].To) >= left-1 })
	}
	for k := first; k < len(e.spans); k++ {
		s := e.spans[k]
		if p.Kind == Sessions && float64(s.From) > right+1 {
			break
		}
		prof := c.spanProfile(e, k)
		if prof == nil {
			continue
		}
		xa, xz := f.view.X(float64(s.From)), f.view.X(float64(s.To))
		spacing := f.view.Spacing
		x0 := xa - spacing/2
		span := math.Max(spacing, xz-xa+spacing)
		r := float32(f.ratio)
		if p.Kind == FixedRange {
			b.prof[profBand] = append(b.prof[profBand], frect{float32(x0) * r, 0, float32(x0+span) * r, float32(f.plotH) * r})
		}
		c.profileRows(f, prof, p.Kind, x0, span*max(minProfileWidth, min(100, p.Width))/100)
		y := f.ps.Y(prof.Lo + (float64(prof.POC)+0.5)*prof.Step)
		b.prof[profPOC] = append(b.prof[profPOC], frect{float32(x0) * r, float32(y-0.75) * r, float32(x0+span) * r, float32(y+0.75) * r})
	}
}

// profileRows appends the rows of prof to batch's prof: w dp wide at the most from x0, the visible range's
// growing to the left from x0+w with the down volume at the right, the others to the right from x0 with
// the up volume first. A row starts at its upper price and is a dp less high than its price range, and at
// least a dp. A NaN w has no rows, as a canvas skips a rectangle with a NaN in it.
//
// Two differences from the browser. Rows less than a dp apart fill only their own price range: a dp each
// would overlap the next ones in a path, where Gio fills an overlap once and the browser's separate fills
// add up. And on an upside-down scale the browser's row starts at its upper price on the wrong side and is
// 1 px high; here it ends at the upper price, so the rows are those of the normal scale mirrored.
func (c *Chart) profileRows(f *frame, prof *ta.Profile, kind ProfileKind, x0, w float64) {
	if math.IsNaN(w) {
		return
	}
	b := &c.batch
	r := float32(f.ratio)
	for k := range prof.Total {
		yUp, yLow := f.ps.Y(prof.Lo+float64(k+1)*prof.Step), f.ps.Y(prof.Lo+float64(k)*prof.Step)
		pitch := math.Abs(yLow - yUp)
		h := min(math.Max(1, pitch-1), pitch)
		yTop := yUp
		if yUp > yLow { // upside down
			yTop = yUp - h
		}
		uw, dw := prof.Up[k]/prof.Max*w, prof.Down[k]/prof.Max*w
		ux, dx := x0+w-uw-dw, x0+w-dw
		if kind != Visible {
			ux, dx = x0, x0+uw
		}
		upPart, downPart := profUp, profDown
		if k >= prof.VALow && k <= prof.VAHigh {
			upPart, downPart = profUpVA, profDownVA
		}
		y0, y1 := float32(yTop)*r, float32(yTop+h)*r
		if uw > 0 {
			b.prof[upPart] = append(b.prof[upPart], frect{float32(ux) * r, y0, float32(ux+uw) * r, y1})
		}
		if dw > 0 {
			b.prof[downPart] = append(b.prof[downPart], frect{float32(dx) * r, y0, float32(dx+dw) * r, y1})
		}
	}
}

// fillProfile draws what layoutProfile laid out, each part in its colour in strips (see fillStrips): the band,
// the rows, the points of control. Shapes of a part don't overlap. A part's rectangles go from left to
// right but for a profile's width, reach device pixels.
func (c *Chart) fillProfile(ops *op.Ops, f *frame, kind ProfileKind, reach float32) {
	b := &c.batch
	for _, part := range [...]profPart{profBand, profUpVA, profUp, profDownVA, profDown, profPOC} {
		rs := b.prof[part]
		if len(rs) == 0 {
			continue
		}
		fillStrips(ops, f, len(rs), reach, func(i int) (x0, x1 float32) {
			return rs[i].x0, rs[i].x1
		}, func(p *clip.Path, i int, _, _ float32) {
			q := rs[i]
			p.MoveTo(f32.Pt(q.x0, q.y0))
			p.LineTo(f32.Pt(q.x1, q.y0))
			p.LineTo(f32.Pt(q.x1, q.y1))
			p.LineTo(f32.Pt(q.x0, q.y1))
			p.Close()
		}, solid(f.plot.Dy(), c.Theme.onBg(profileColor(kind, part))))
	}
}

// drawProfiles draws the session and fixed range profiles of the drawn studies, in their order, for the body,
// before everything but the grid.
func (c *Chart) drawProfiles(ops *op.Ops, f *frame) {
	for k := range c.profiles.list {
		e := &c.profiles.list[k]
		if e.p.Kind == Visible {
			continue
		}
		c.layoutProfile(f, e)
		// A session's rows can start left of the end of the previous session's widest one.
		c.fillProfile(ops, f, e.p.Kind, float32(f.ratio*f.view.Spacing*float64(e.longest)))
	}
}

// visKey is what the visible range's profiles are drawn from: the bars in view and the data, the price scale,
// the plot, and what the label's text is shaped with.
type visKey struct {
	lo, hi  int
	data    uint64 // Chart.dataVer, with the studies
	ps      scaleKey
	plot    image.Rectangle
	ratio   float64
	ratioSp float32
	locale  system.Locale
	theme   Theme
}

// scaleKey is a price scale as visKey compares it: its numbers by their bits, so that one with a NaN, as a
// Percent scale's base can be, equals itself and doesn't have the profile laid out in every frame.
type scaleKey struct {
	nums     [10]uint64
	mode     scale.Mode
	inverted bool
}

func scaleKeyOf(ps scale.PriceScale) scaleKey {
	b := math.Float64bits
	return scaleKey{
		nums: [10]uint64{b(ps.H), b(ps.Min), b(ps.Max), b(ps.MarginTop), b(ps.MarginBot), b(ps.Above), b(ps.Below),
			b(ps.Conv.Base), b(ps.Conv.Log.LogicalOffset), b(ps.Conv.Log.CoordOffset)},
		mode: ps.Conv.Mode, inverted: ps.Inverted,
	}
}

// addVisibleProfiles adds the visible range's profiles to gtx.Ops, between the body's grid and the rest of it
// (see addBody), recording them again only when what they show changed. They are kept out of the body,
// whose recording follows every pan: they change only when the bars in view or the price scale do, and are
// computed again only when the bars in view change.
func (c *Chart) addVisibleProfiles(gtx layout.Context, f *frame) {
	ps := &c.profiles
	visible := false
	for k := range ps.list {
		visible = visible || ps.list[k].p.Kind == Visible
	}
	if !visible {
		ps.visOK = false
		return
	}
	k := visKey{f.lo, f.hi, c.dataVer, scaleKeyOf(f.ps), f.plot, f.ratio, gtx.Metric.PxPerSp, gtx.Locale, c.Theme}
	if !ps.visOK || k != ps.visKey {
		c.visOps.Reset()
		rec := gtx
		rec.Ops = &c.visOps
		m := op.Record(&c.visOps)
		c.drawVisibleProfiles(rec, f)
		ps.visCall = m.Stop()
		ps.visKey, ps.visOK = k, true
	}
	ps.visCall.Add(gtx.Ops)
}

// drawVisibleProfiles draws the visible range's profiles. The point of control has its name at the plot's
// right edge in 10 px text, as the browser writes it.
func (c *Chart) drawVisibleProfiles(gtx layout.Context, f *frame) {
	var pc clip.Stack
	clipped := false
	for k := range c.profiles.list {
		e := &c.profiles.list[k]
		if e.p.Kind != Visible {
			continue
		}
		if !clipped {
			pc, clipped = clip.Rect(f.plot).Push(gtx.Ops), true
		}
		c.layoutProfile(f, e)
		poc := c.batch.prof[profPOC]
		if len(poc) == 0 {
			continue
		}
		c.fillProfile(gtx.Ops, f, Visible, float32(f.plotW*f.ratio))
		ops := gtx.Ops
		m := op.Record(ops)
		d := c.label(gtx, ops, "POC", unit.Sp(10), profPOCColor, font.Normal)
		call := m.Stop()
		y := (poc[0].y0 + poc[0].y1) / 2 // the line's middle, device px
		x := int(math.Round((f.plotW-4)*f.ratio)) - d.Size.X
		base := int(math.Round(float64(y) - 4*f.ratio))
		drawAt(ops, call, image.Pt(x, base-(d.Size.Y-d.Baseline)))
	}
	if clipped {
		pc.Pop()
	}
}
