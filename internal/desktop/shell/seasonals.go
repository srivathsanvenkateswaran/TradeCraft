package shell

import (
	"image"
	"image/color"
	"strconv"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/desktop/watch"
	"tradecraft/internal/market"
	"tradecraft/internal/seasonals"
)

// Seasonals in the details (overview, decision 26; measurements 32.8 confirms the section, "Seasonals (2026,
// 2025, 2024)"): a small chart of the last three years' paths through the calendar year, each from the year
// before's last close, and the average of the complete years, with the years' names over it. A click on the
// chart shows the monthly table under it: each month's average change and how often it rose (P: TradingView's
// "More seasonals" opens a page TradeCraft hasn't). The figures are internal/seasonals', the browser's own.

// The section's lengths in dp and its colours (P).
const (
	seasonsShown  = 3   // years drawn
	seasonsChartH = 120 // the chart's height
	seasonsLegend = 20  // the years' names over it
	seasonsRow    = 20  // a month's row in the table
)

// seasonsColours are the years' lines, the newest first: the accent, then two of the theme's (P).
var seasonsColours = []color.NRGBA{theme.Hex("#2962ff"), theme.Hex("#ff9800"), theme.Hex("#9c27b0")}

// seasonsMonths are the months' names in the table.
var seasonsMonths = [12]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

// layoutSeasonals draws the seasonals' part of the column at y, width px wide, and returns its height.
func (s *Shell) layoutSeasonals(gtx layout.Context, y, width int) int {
	p, th := &s.watchlist.details, s.th
	dp := gtx.Dp
	x, top := dp(detailsPad), y
	if y < p.off+p.view { // in view: the bars are asked for now
		s.askSeasonals()
	}
	y += s.detailsLine(gtx, x, y, "Seasonals", kit.Emphasis, th.Text, 17).Y + dp(headlineGap)
	switch {
	case p.seasErr != nil:
		return y - top + s.detailsMissing(gtx, y, width, market.Missing{What: "Seasonals", Why: p.seasErr.Error()})
	case !p.hasSeas:
		return y - top + s.detailsLine(gtx, x, y, "Loading…", kit.Body, th.Muted, 18).Y
	case len(p.seas.Years) == 0:
		return y - top + s.detailsLine(gtx, x, y, "No daily bars for "+ticker(p.symbol)+".", kit.Body, th.Muted, 18).Y
	}
	years := p.seas.Years[max(0, len(p.seas.Years)-seasonsShown):]

	// The years' names, the newest first, and Average.
	lx := x
	for k := len(years) - 1; k >= 0; k-- {
		col := seasonsColours[len(years)-1-k]
		lx += s.detailsLine(gtx, lx, y, strconv.Itoa(years[k].Year), kit.Small, col, seasonsLegend).X + dp(12)
	}
	if len(p.seas.Average) > 0 {
		s.detailsLine(gtx, lx, y, "Average", kit.Small, th.Muted, seasonsLegend)
	}
	y += dp(seasonsLegend)

	// The chart: day of the year across, % up.
	box := image.Rect(x, y, width-x, y+dp(seasonsChartH))
	lo, hi := 0.0, 0.0
	for _, yr := range years {
		for _, pt := range yr.Points {
			lo, hi = min(lo, pt.Pct), max(hi, pt.Pct)
		}
	}
	for _, pt := range p.seas.Average {
		lo, hi = min(lo, pt.Pct), max(hi, pt.Pct)
	}
	if hi-lo < 1e-9 {
		hi, lo = hi+1, lo-1
	}
	at := func(doy int, pct float64) f32.Point {
		fx := float32(box.Min.X) + float32(box.Dx())*float32(doy-1)/365
		fy := float32(box.Max.Y) - float32(box.Dy())*float32((pct-lo)/(hi-lo))
		return f32.Pt(fx, fy)
	}
	// The zero line.
	z := int(at(1, 0).Y)
	paint.FillShape(gtx.Ops, th.Border, clip.Rect{Min: image.Pt(box.Min.X, z), Max: image.Pt(box.Max.X, z+max(1, dp(1)))}.Op())
	line := func(pts []seasonals.Point, col color.NRGBA) {
		// One point for each pixel across, the day's last, and each piece filled on its own: Gio's stroke of
		// one path of many pieces leaves faint streaks over the path's whole box in the golden images'
		// renderer, which the chart's own stroker avoids for its lines (chart/render_line.go). A piece's box
		// is a few pixels, and the pieces' round ends meet in the line's one colour.
		width := float32(max(1, dp(1))) * 1.5
		last := at(pts[0].Doy, pts[0].Pct)
		for k, pt := range pts[1:] {
			p := at(pt.Doy, pt.Pct)
			if k+2 < len(pts) && int(p.X) == int(at(pts[k+2].Doy, pts[k+2].Pct).X) {
				continue // a later point has this pixel
			}
			if p == last {
				continue
			}
			var path clip.Path
			path.Begin(gtx.Ops)
			path.MoveTo(last)
			path.LineTo(p)
			paint.FillShape(gtx.Ops, col, clip.Stroke{Path: path.End(), Width: width}.Op())
			last = p
		}
	}
	if len(p.seas.Average) > 0 {
		line(p.seas.Average, th.Muted)
	}
	for k := range years {
		line(years[k].Points, seasonsColours[len(years)-1-k])
	}
	a := &p.seasArea
	a.Label = "Seasonals of " + ticker(p.symbol)
	t := op.Offset(box.Min).Push(gtx.Ops)
	a.Layout(gtx, th, box.Size(), 0)
	t.Pop()
	y = box.Max.Y + dp(headlineGap)
	if !p.monthly {
		return y - top
	}

	// The monthly table: each month's average change, coloured, and how often it rose.
	for m, avg := range p.seas.MonthAvg {
		s.detailsLine(gtx, x, y, seasonsMonths[m], kit.Body, th.Text, seasonsRow)
		if avg.N > 0 {
			col := theme.Hex("#22ab94")
			if avg.Avg < 0 {
				col = th.Down
			}
			v := detailsMinus(watch.FormatPct(avg.Avg))
			up := strconv.Itoa(int(avg.UpPct+0.5)) + "% up"
			uw := th.Measure(gtx, up, kit.Small).X
			s.detailsLine(gtx, width-x-uw, y, up, kit.Small, th.Muted, seasonsRow)
			vw := th.Measure(gtx, v, kit.Emphasis).X
			s.detailsLine(gtx, width-x-uw-dp(16)-vw, y, v, kit.Emphasis, col, seasonsRow)
		}
		y += dp(seasonsRow)
	}
	return y - top
}

// seasonalsYear is the year the seasonals take for the current one, by the shell's clock.
func (s *Shell) seasonalsYear() int { return s.cfg.Now().In(time.UTC).Year() }
