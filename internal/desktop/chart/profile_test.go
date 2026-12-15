package chart

import (
	"fmt"
	"image/color"
	"math"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// profileBars is n hourly bars from midnight UTC, so that a day is 24 of them, which close up and down,
// with ranges and volumes that change from bar to bar.
func profileBars(n int) []series.Candle {
	bars := make([]series.Candle, n)
	for i := range bars {
		p := 100 + 10*math.Sin(float64(i)/20) + 3*math.Sin(float64(i)/3)
		o, c := p-0.4, p+0.4
		if i%3 == 0 {
			o, c = c, o
		}
		bars[i] = series.Candle{
			Time: 1700006400 + int64(i)*3600, Open: o, Close: c,
			High: p + 1 + float64(i%4)*0.3, Low: p - 1 - float64(i%5)*0.2, Volume: 5 + float64(i%7)*3,
		}
	}
	return bars
}

// profileChart is a candle chart of n profileBars on 1h with the studies, after its first frame.
func profileChart(n int, st ...Study) *Chart {
	c := New(shaper, Dark)
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h", Provider: "test", Bars: profileBars(n)})
	c.SetStudies(st)
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	return c
}

func profileStudy(p Profile) Study { return Study{ID: "vp", Name: "VP", Profile: &p} }

// jsRect is a rectangle the browser's volume-profile.js fills, in dp, with its fillStyle.
type jsRect struct {
	x0, y0, x1, y1 float64
	style          string
}

// jsRows is what volume-profile.js's draw loop fills for prof, written out from it: rows of up and down
// volume w wide from x0, growing left from x0+w (the visible range's) or right from x0 (the others), in
// the alphas of kind.
func jsRows(f *frame, prof *ta.Profile, kind ProfileKind, x0, w float64) (up, down []jsRect) {
	in, out := "0.45", "0.2"
	switch kind {
	case Sessions:
		in, out = "0.4", "0.16"
	case FixedRange:
		out = "0.18"
	}
	for k := range prof.Total {
		yTop := f.ps.Y(prof.Lo + float64(k+1)*prof.Step)
		yBot := f.ps.Y(prof.Lo + float64(k)*prof.Step)
		h := math.Max(1, yBot-yTop-1)
		alpha := out
		if k >= prof.VALow && k <= prof.VAHigh {
			alpha = in
		}
		uw, dw := prof.Up[k]/prof.Max*w, prof.Down[k]/prof.Max*w
		ux := x0 + w - uw - dw
		dx := x0 + w - dw
		if kind != Visible {
			ux, dx = x0, x0+uw
		}
		if uw > 0 {
			up = append(up, jsRect{ux, yTop, ux + uw, yTop + h, "rgba(8,153,129," + alpha + ")"})
		}
		if dw > 0 {
			down = append(down, jsRect{dx, yTop, dx + dw, yTop + h, "rgba(242,54,69," + alpha + ")"})
		}
	}
	return up, down
}

// laidOut is the rectangles of the parts that layoutProfile laid out, in dp, with the colour each part has
// before it is corrected for Gio's blending.
func laidOut(c *Chart, f *frame, kind ProfileKind, parts ...profPart) []jsRect {
	var out []jsRect
	r := float32(f.ratio)
	for _, part := range parts {
		for _, q := range c.batch.prof[part] {
			out = append(out, jsRect{float64(q.x0 / r), float64(q.y0 / r), float64(q.x1 / r), float64(q.y1 / r), cssOf(profileColor(kind, part))})
		}
	}
	return out
}

// cssOf writes a colour as the browser file does: rgba() with the alpha as written there, or #rrggbb.
func cssOf(c color.NRGBA) string {
	for _, a := range []string{"0.06", "0.16", "0.18", "0.2", "0.4", "0.45"} {
		if v, _ := strconv.ParseFloat(a, 64); theme.RGBA(c.R, c.G, c.B, v) == c {
			return fmt.Sprintf("rgba(%d,%d,%d,%s)", c.R, c.G, c.B, a)
		}
	}
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

func sameRects(t *testing.T, what string, got, want []jsRect) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d rectangles, want %d", what, len(got), len(want))
	}
	for i := range got {
		g, w := got[i], want[i]
		if math.Abs(g.x0-w.x0) > 1e-3 || math.Abs(g.x1-w.x1) > 1e-3 || math.Abs(g.y0-w.y0) > 1e-3 || math.Abs(g.y1-w.y1) > 1e-3 || g.style != w.style {
			t.Fatalf("%s: rectangle %d is %+v, want %+v", what, i, g, w)
		}
	}
}

func TestVisibleProfileRows(t *testing.T) {
	const n = 300
	bars := profileBars(n)
	for _, ratio := range []float32{1, 2} {
		c := profileChart(n, profileStudy(Profile{Kind: Visible, Rows: 24, Width: 30, ValueArea: 70}))
		f := frameAt(t, c, 6, 0, ratio)
		e := &c.profiles.list[0]
		c.layoutProfile(f, e)
		prof := ta.VolumeProfileOf(bars[f.lo:f.hi+1], 24, 70)
		if len(prof.Total) != 24 {
			t.Fatalf("%d rows", len(prof.Total))
		}
		w := f.plotW * 30 / 100
		up, down := jsRows(f, prof, Visible, f.plotW-w, w)
		sameRects(t, "up", laidOut(c, f, Visible, profUpVA, profUp), sortedByPart(up, "0.45"))
		sameRects(t, "down", laidOut(c, f, Visible, profDownVA, profDown), sortedByPart(down, "0.45"))

		// The widest row reaches from Width percent of the plot from its right edge to the edge.
		widest := math.Inf(1)
		for _, q := range laidOut(c, f, Visible, profUpVA, profUp, profDownVA, profDown) {
			widest = math.Min(widest, q.x0)
		}
		if math.Abs(widest-(f.plotW-w)) > 1e-3 {
			t.Errorf("at %g×: the widest row starts at %v dp, want %v (30%% of %v from the right)", ratio, widest, f.plotW-w, f.plotW)
		}
		// The value area's rows, and only they, have the stronger alpha.
		for _, q := range laidOut(c, f, Visible, profUpVA, profDownVA) {
			k := int(math.Floor((f.ps.Price(q.y0) - prof.Lo) / prof.Step))
			if k < prof.VALow || k > prof.VAHigh {
				t.Errorf("row %d at %v has the value area's colour, the area is %d..%d", k, q.y0, prof.VALow, prof.VAHigh)
			}
		}
		if len(c.batch.prof[profUpVA]) == 0 || len(c.batch.prof[profUp]) == 0 {
			t.Error("no rows inside or outside the value area")
		}
		// The point of control is a dashed line 1 dp thick through its row's middle, 4 on and 3 off from the
		// plot's left edge.
		yPoc := f.ps.Y(prof.Lo + (float64(prof.POC)+0.5)*prof.Step)
		poc := laidOut(c, f, Visible, profPOC)
		if len(poc) != int(math.Ceil(f.plotW/7)) {
			t.Fatalf("%d dashes on a plot %v dp wide", len(poc), f.plotW)
		}
		for i, q := range poc {
			want := jsRect{float64(i) * 7, yPoc - 0.5, math.Min(float64(i)*7+4, f.plotW), yPoc + 0.5, "#ff9800"}
			if math.Abs(q.x0-want.x0) > 1e-3 || math.Abs(q.x1-want.x1) > 1e-3 || math.Abs(q.y0-want.y0) > 1e-3 || math.Abs(q.y1-want.y1) > 1e-3 || q.style != want.style {
				t.Fatalf("dash %d is %+v, want %+v", i, q, want)
			}
		}
		if len(c.batch.prof[profBand]) != 0 {
			t.Error("the visible range has a band")
		}
	}

	// Rows are 4 to 200 and the width 5% to 80%, as volume-profile.js clamps them.
	for _, v := range []struct {
		rows, width float64
		wantRows    int
		wantWidth   float64
	}{{2, 90, 4, 80}, {500, 1, 200, 5}, {math.NaN(), 30, 4, 30}} {
		c := profileChart(n, profileStudy(Profile{Kind: Visible, Rows: int(v.rows), Width: v.width, ValueArea: 70}))
		if math.IsNaN(v.rows) {
			c = profileChart(n, profileStudy(Profile{Kind: Visible, Width: v.width, ValueArea: 70}))
		}
		f := frameAt(t, c, 6, 0, 2)
		e := &c.profiles.list[0]
		c.layoutProfile(f, e)
		if p := c.visibleProfile(f, e); p == nil || len(p.Total) != v.wantRows {
			t.Errorf("rows %v: profile %v", v.rows, p)
		}
		widest := math.Inf(1)
		for _, q := range laidOut(c, f, Visible, profUpVA, profUp, profDownVA, profDown) {
			widest = math.Min(widest, q.x0)
		}
		if want := f.plotW * (1 - v.wantWidth/100); math.Abs(widest-want) > 1e-3 {
			t.Errorf("width %v: the widest row starts at %v, want %v", v.width, widest, want)
		}
	}
}

// sortedByPart puts the rectangles of the value area (alpha in) before the others, as laidOut lists the
// parts.
func sortedByPart(rs []jsRect, in string) []jsRect {
	var a, b []jsRect
	for _, r := range rs {
		if len(r.style) > len(in) && r.style[len(r.style)-len(in)-1:len(r.style)-1] == in {
			a = append(a, r)
		} else {
			b = append(b, r)
		}
	}
	return append(a, b...)
}

func TestVisibleProfileFollowsTheView(t *testing.T) {
	const n = 600
	bars := profileBars(n)
	var r input.Router
	var ops op.Ops
	c := profileChart(n)
	layoutFrame(c, &r, &ops)
	without := dump(&c.body).sum
	c.SetStudies([]Study{profileStudy(Profile{Kind: Visible, Rows: 24, Width: 30, ValueArea: 70})})
	layoutFrame(c, &r, &ops)
	// The profile is drawn in every frame, under the body: the body is as without it.
	if dump(&c.body).sum != without {
		t.Error("the visible range's profile is in the body")
	}
	e := &c.profiles.list[0]
	check := func(when string) {
		t.Helper()
		lo, hi := c.last.lo, c.last.hi
		want := ta.VolumeProfileOf(bars[lo:hi+1], 24, 70)
		got := c.visibleProfile(&c.last, e)
		if got == nil || got.Lo != want.Lo || got.Step != want.Step || got.POC != want.POC || got.VALow != want.VALow ||
			got.VAHigh != want.VAHigh || !equalFloats(got.Up, want.Up) || !equalFloats(got.Down, want.Down) {
			t.Fatalf("%s: the profile isn't that of bars %d..%d", when, lo, hi)
		}
	}
	check("first frame")
	lo, builds := c.last.lo, c.profiles.visibleBuilds

	// Only the pointer moves: nothing is computed or drawn again but the frame.
	bodies := c.bodyBuilds
	c.SetHover(f32.Pt(100, 100))
	layoutFrame(c, &r, &ops)
	if c.profiles.visibleBuilds != builds || c.bodyBuilds != bodies {
		t.Errorf("a frame where only the pointer moved computed the profile %d times and the body %d times",
			c.profiles.visibleBuilds-builds, c.bodyBuilds-bodies)
	}

	// A pan by less than a bar that keeps the bars in view keeps the profile.
	panned := false
	for _, d := range []float64{0.1, -0.1, 0.2, -0.2, 0.3, -0.3, 0.45, -0.45} {
		v := c.view
		v.Pan(d * v.Spacing)
		if v != c.view && func() bool { a, b := v.Visible(); x, y := c.view.Visible(); return a == x && b == y }() {
			c.Pan(d * c.view.Spacing)
			panned = true
			break
		}
	}
	if !panned {
		t.Fatal("no small pan keeps the bars in view")
	}
	layoutFrame(c, &r, &ops)
	if c.last.lo != lo {
		t.Fatalf("a quarter-bar pan moved the first bar in view from %d to %d", lo, c.last.lo)
	}
	if c.profiles.visibleBuilds != builds {
		t.Error("the profile was computed again for the same bars")
	}

	// A pan of 100 bars gives the profile of the bars now in view.
	c.Pan(100 * c.view.Spacing)
	layoutFrame(c, &r, &ops)
	if c.last.lo == lo {
		t.Fatal("the pan didn't move the view")
	}
	if c.profiles.visibleBuilds != builds+1 {
		t.Errorf("the profile was computed %d times after a pan", c.profiles.visibleBuilds-builds)
	}
	check("after a pan")

	// A live tick on the last bar in view changes it.
	c.Pan(-100 * c.view.Spacing)
	layoutFrame(c, &r, &ops)
	last := bars[n-1]
	last.Volume, last.High = 1000, last.High+5
	c.UpdateLastBar(last, nil)
	bars[n-1] = last
	layoutFrame(c, &r, &ops)
	check("after a live tick")
}

func equalFloats(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestSessionProfiles(t *testing.T) {
	const n = 24 * 20
	bars := profileBars(n)
	for _, v := range []struct {
		period string
		tf     string
		want   string // ta.ProfilePeriod's
	}{{"Auto", "1h", "day"}, {"Week", "1h", "week"}} {
		for _, ratio := range []float32{1, 2} {
			c := profileChart(n, profileStudy(Profile{Kind: Sessions, Period: v.period, Rows: 24, Width: 70, ValueArea: 70}))
			f := frameAt(t, c, 2, 0, ratio)
			c.marksChanged() // forget the sessions the first frame computed in its own view
			c.syncProfiles()
			e := &c.profiles.list[0]
			c.layoutProfile(f, e)
			sessions := ta.ProfileSessions(bars, v.want, ta.On{})
			if len(e.spans) != len(sessions) {
				t.Fatalf("%s: %d sessions, want %d", v.period, len(e.spans), len(sessions))
			}
			left, right := f.view.Logical()
			var up, down []jsRect
			var poc []jsRect
			for _, s := range sessions {
				if float64(s.To) < left-1 || float64(s.From) > right+1 {
					continue
				}
				prof := ta.VolumeProfileOf(bars[s.From:s.To+1], 24, 70)
				xa, xz := f.view.X(float64(s.From)), f.view.X(float64(s.To))
				x0 := xa - f.view.Spacing/2
				span := math.Max(f.view.Spacing, xz-xa+f.view.Spacing)
				u, d := jsRows(f, prof, Sessions, x0, span*0.7)
				up, down = append(up, u...), append(down, d...)
				yPoc := f.ps.Y(prof.Lo + (float64(prof.POC)+0.5)*prof.Step)
				poc = append(poc, jsRect{x0, yPoc - 0.75, x0 + span, yPoc + 0.75, "#ff9800"})
				// Each profile is within its session's bars.
				for _, q := range append(u, d...) {
					if q.x0 < x0-1e-9 || q.x1 > x0+span+1e-9 {
						t.Errorf("a row of the session of bars %d..%d is at %v..%v, outside %v..%v", s.From, s.To, q.x0, q.x1, x0, x0+span)
					}
				}
			}
			if len(poc) < 2 {
				t.Fatalf("%s: %d sessions in view", v.period, len(poc))
			}
			sameRects(t, v.period+" up", laidOut(c, f, Sessions, profUpVA, profUp), sortedByPart(up, "0.4"))
			sameRects(t, v.period+" down", laidOut(c, f, Sessions, profDownVA, profDown), sortedByPart(down, "0.4"))
			sameRects(t, v.period+" points of control", laidOut(c, f, Sessions, profPOC), poc)
			// Only the sessions in view were computed.
			computed := 0
			for _, s := range e.state {
				if s != profNotYet {
					computed++
				}
			}
			if computed != len(poc) {
				t.Errorf("%s: %d sessions computed, %d in view", v.period, computed, len(poc))
			}
		}
	}

	// On a daily chart "Auto" is a month.
	c := New(shaper, Dark)
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1D", Provider: "test", Bars: profileBars(n)})
	c.SetStudies([]Study{profileStudy(Profile{Kind: Sessions, Period: "Auto", Rows: 24, Width: 70, ValueArea: 70})})
	c.syncProfiles()
	if got, want := len(c.profiles.list[0].spans), len(ta.ProfileSessions(bars, "month", ta.On{})); got != want {
		t.Errorf("Auto on 1D: %d sessions, want %d months", got, want)
	}
}

// Session and fixed range profiles are in the body. They are set up again when the studies or the bars'
// times change, not with a live tick, which the studies' next run brings in.
func TestProfilesAreInTheBody(t *testing.T) {
	const n = 24 * 20
	var r input.Router
	var ops op.Ops
	for _, kind := range []ProfileKind{Sessions, FixedRange} {
		c := profileChart(n)
		without := dump(&c.body).sum
		c.SetStudies([]Study{profileStudy(Profile{Kind: kind, Period: "Auto", Rows: 24, Width: 70, ValueArea: 70})})
		layoutFrame(c, &r, &ops)
		if dump(&c.body).sum == without {
			t.Errorf("kind %d: the profile isn't in the body", kind)
		}
		builds := c.profiles.builds
		last := c.data.Bars[n-1]
		last.Close += 1
		c.UpdateLastBar(last, nil)
		layoutFrame(c, &r, &ops)
		if c.profiles.builds != builds {
			t.Errorf("kind %d: a live tick set the profiles up again", kind)
		}
		next := last
		next.Time += 3600
		c.AppendBar(next, nil)
		layoutFrame(c, &r, &ops)
		if c.profiles.builds != builds+1 {
			t.Errorf("kind %d: a new bar set the profiles up %d times", kind, c.profiles.builds-builds)
		}
		c.SetStudies([]Study{profileStudy(Profile{Kind: kind, Period: "Auto", Rows: 12, Width: 70, ValueArea: 70})})
		layoutFrame(c, &r, &ops)
		if c.profiles.builds != builds+2 {
			t.Errorf("kind %d: new studies set the profiles up %d times", kind, c.profiles.builds-builds-1)
		}
		// Hidden, failed or waiting, it draws nothing.
		for _, st := range []Study{{Hidden: true}, {Err: "no"}, {Pending: true}} {
			st.Profile = &Profile{Kind: kind, Rows: 24, Width: 70, ValueArea: 70}
			c.SetStudies([]Study{st})
			layoutFrame(c, &r, &ops)
			if len(c.profiles.list) != 0 {
				t.Errorf("kind %d: a study %+v has a profile", kind, st)
			}
		}
	}
}

func TestFixedRangeProfile(t *testing.T) {
	const n = 400
	bars := profileBars(n)
	for _, v := range []struct {
		name     string
		from, to int64
		lo, hi   int
	}{
		{"between", bars[300].Time, bars[340].Time, 300, 340},
		{"between bar times", bars[300].Time - 1800, bars[340].Time + 1800, 300, 340},
		{"the wrong way round", bars[340].Time, bars[300].Time, 300, 340},
		{"to the last bar", bars[300].Time, 0, 300, n - 1},
		{"no start: the last 150 bars", 0, 0, n - 150, n - 1},
	} {
		for _, ratio := range []float32{1, 2} {
			c := profileChart(n, profileStudy(Profile{Kind: FixedRange, From: v.from, To: v.to, Rows: 24, Width: 70, ValueArea: 70}))
			f := frameAt(t, c, 2, 0, ratio)
			e := &c.profiles.list[0]
			c.layoutProfile(f, e)
			if len(e.spans) != 1 || e.spans[0] != (ta.Span{From: v.lo, To: v.hi}) {
				t.Fatalf("%s: spans %v, want %d..%d", v.name, e.spans, v.lo, v.hi)
			}
			prof := ta.VolumeProfileOf(bars[v.lo:v.hi+1], 24, 70)
			xa, xz := f.view.X(float64(v.lo)), f.view.X(float64(v.hi))
			x0 := xa - f.view.Spacing/2
			span := math.Max(f.view.Spacing, xz-xa+f.view.Spacing)
			up, down := jsRows(f, prof, FixedRange, x0, span*0.7)
			sameRects(t, v.name+" up", laidOut(c, f, FixedRange, profUpVA, profUp), sortedByPart(up, "0.45"))
			sameRects(t, v.name+" down", laidOut(c, f, FixedRange, profDownVA, profDown), sortedByPart(down, "0.45"))
			yPoc := f.ps.Y(prof.Lo + (float64(prof.POC)+0.5)*prof.Step)
			sameRects(t, v.name+" point of control", laidOut(c, f, FixedRange, profPOC), []jsRect{{x0, yPoc - 0.75, x0 + span, yPoc + 0.75, "#ff9800"}})
			// The band is over the range, from the top of the pane to its bottom.
			sameRects(t, v.name+" band", laidOut(c, f, FixedRange, profBand), []jsRect{{x0, 0, x0 + span, f.plotH, "rgba(41,98,255,0.06)"}})
		}
	}

	// A range with no bars draws nothing.
	c := profileChart(n, profileStudy(Profile{Kind: FixedRange, From: bars[n-1].Time + 3600, Rows: 24, Width: 70, ValueArea: 70}))
	f := frameAt(t, c, 2, 0, 1)
	c.layoutProfile(f, &c.profiles.list[0])
	for part := range c.batch.prof {
		if len(c.batch.prof[part]) != 0 {
			t.Errorf("a range after the last bar has %d rectangles of part %d", len(c.batch.prof[part]), part)
		}
	}
}

// The upside-down scale draws the rows of the scale the right way up, mirrored: the same heights, with the gap
// between rows on the side of the lower price.
func TestProfileRowsInverted(t *testing.T) {
	const n = 300
	for _, kind := range []ProfileKind{Visible, Sessions, FixedRange} {
		layout := func(inverted bool) (*frame, [profParts][]frect) {
			c := profileChart(n, profileStudy(Profile{Kind: kind, Period: "Auto", Rows: 24, Width: 30, ValueArea: 70}))
			c.SetInverted(inverted)
			f := frameAt(t, c, 6, 0, 2)
			c.layoutProfile(f, &c.profiles.list[0])
			var out [profParts][]frect
			for part := range out {
				out[part] = append(out[part], c.batch.prof[part]...)
			}
			return f, out
		}
		fn, normal := layout(false)
		fi, inverted := layout(true)
		// A price's y on the inverted scale is mirror - its y on the normal one.
		p := fn.ps.Price(100)
		mirror := float32((fn.ps.Y(p) + fi.ps.Y(p)) * fn.ratio)
		for part := range normal {
			if (part == int(profUpVA) || part == int(profDownVA) || part == int(profPOC)) && len(normal[part]) == 0 {
				t.Errorf("kind %d: nothing of part %d to compare", kind, part)
			}
			if len(inverted[part]) != len(normal[part]) {
				t.Fatalf("kind %d part %d: %d rectangles upside down, %d the right way up", kind, part, len(inverted[part]), len(normal[part]))
			}
			for i, q := range normal[part] {
				want := frect{q.x0, mirror - q.y1, q.x1, mirror - q.y0}
				if part == int(profBand) {
					want = q // the band is the pane's height either way
				}
				if g := inverted[part][i]; math.Abs(float64(g.x0-want.x0)) > 1e-3 || math.Abs(float64(g.x1-want.x1)) > 1e-3 ||
					math.Abs(float64(g.y0-want.y0)) > 1e-2 || math.Abs(float64(g.y1-want.y1)) > 1e-2 {
					t.Fatalf("kind %d part %d rectangle %d upside down is %+v, want %+v", kind, part, i, g, want)
				}
			}
		}
	}
}

// thinChart is a chart of n profileBars on which one bar in view reaches far above the others, so that a
// profile of the others has rows under a dp apart.
func thinChart(n int, st Study) *Chart {
	bars := profileBars(n)
	bars[n-5].High = 2000
	c := New(shaper, Dark)
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h", Provider: "test", Bars: bars})
	c.SetStudies([]Study{st})
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	return c
}

// Rows less than a dp apart would overlap if each were a dp high, and shapes in one path may not overlap.
// They fill their own share of the price range instead, so the rows tile it.
func TestThinProfileRowsDontOverlap(t *testing.T) {
	const n = 300
	bars := profileBars(n)
	for _, kind := range []ProfileKind{Sessions, FixedRange} {
		for _, ratio := range []float32{1, 2} {
			c := thinChart(n, profileStudy(Profile{Kind: kind, Period: "Auto", From: bars[n-60].Time, To: bars[n-10].Time, Rows: 24, Width: 70, ValueArea: 70}))
			f := frameAt(t, c, 6, 0, ratio)
			e := &c.profiles.list[0]
			c.layoutProfile(f, e)
			pitch := 0.0
			for k := range e.spans {
				if p := c.spanProfile(e, k); p != nil && e.spans[k].To < n-5 {
					pitch = f.ps.Y(p.Lo) - f.ps.Y(p.Lo+p.Step)
					break
				}
			}
			if pitch <= 0 || pitch >= 1 {
				t.Fatalf("kind %d: rows %v dp apart; the test needs them under 1", kind, pitch)
			}
			for part := range c.batch.prof {
				rs := c.batch.prof[part]
				for i := range rs {
					for j := i + 1; j < len(rs); j++ {
						a, b := rs[i], rs[j]
						if min(a.x1, b.x1)-max(a.x0, b.x0) > 1e-3 && min(a.y1, b.y1)-max(a.y0, b.y0) > 1e-3 {
							t.Fatalf("kind %d at %g×: part %d's rectangles %+v and %+v overlap", kind, ratio, part, a, b)
						}
					}
				}
			}
		}
	}
}

// A width that isn't a number draws no rows, but the rest as the browser does: its W is NaN and so are
// the rows' rectangles, which a canvas skips, while the point of control, its label and the band don't use W.
func TestProfileWithoutAWidth(t *testing.T) {
	const n = 300
	bars := profileBars(n)
	for _, kind := range []ProfileKind{Visible, Sessions, FixedRange} {
		c := profileChart(n, profileStudy(Profile{Kind: kind, Period: "Auto", From: bars[n-60].Time, Width: math.NaN(), Rows: 24, ValueArea: 70}))
		f := frameAt(t, c, 6, 0, 2)
		c.layoutProfile(f, &c.profiles.list[0])
		b := &c.batch
		if rows := len(b.prof[profUpVA]) + len(b.prof[profUp]) + len(b.prof[profDownVA]) + len(b.prof[profDown]); rows != 0 {
			t.Errorf("kind %d: %d rows", kind, rows)
		}
		if len(b.prof[profPOC]) == 0 {
			t.Errorf("kind %d: no point of control", kind)
		}
		if got, want := len(b.prof[profBand]), map[bool]int{true: 1}[kind == FixedRange]; got != want {
			t.Errorf("kind %d: %d bands, want %d", kind, got, want)
		}
	}
}

// The sessions are found again only when the bars' times change: not with new studies or a live tick, and
// from the last session on when a bar is added.
func TestSessionsAreSplitWhenTheTimesChange(t *testing.T) {
	const n = 24 * 20
	var r input.Router
	var ops op.Ops
	st := func(rows int) []Study {
		return []Study{profileStudy(Profile{Kind: Sessions, Period: "Auto", Rows: rows, Width: 70, ValueArea: 70})}
	}
	c := profileChart(n, st(24)...)
	splits := c.profiles.splits
	c.SetStudies(st(12))
	layoutFrame(c, &r, &ops)
	if c.profiles.splits != splits {
		t.Errorf("new studies split the bars into sessions again")
	}
	last := c.data.Bars[n-1]
	last.Close++
	c.UpdateLastBar(last, nil)
	c.SetStudies(st(24)) // the studies' next run
	layoutFrame(c, &r, &ops)
	if c.profiles.splits != splits {
		t.Errorf("a live tick split the bars into sessions again")
	}
	for k := range 30 { // into the next day
		next := c.data.Bars[len(c.data.Bars)-1]
		next.Time += 3600
		c.AppendBar(next, nil)
		layoutFrame(c, &r, &ops)
		if want := ta.ProfileSessions(c.disp.bars, "day", ta.On{}); !slices.Equal(c.profiles.list[0].spans, want) {
			t.Fatalf("after %d new bars the sessions are %v, want %v", k+1, c.profiles.list[0].spans, want)
		}
	}
	if c.profiles.splits != splits {
		t.Errorf("new bars split all the bars into sessions again")
	}
	c.SetSeries(&Data{Symbol: "TEST:Y", Tf: "1h", Provider: "test", Bars: profileBars(n)[1:]})
	c.SetStudies(st(24))
	layoutFrame(c, &r, &ops)
	if c.profiles.splits != splits+1 {
		t.Errorf("new bars split into sessions %d times", c.profiles.splits-splits)
	}
	if want := ta.ProfileSessions(c.disp.bars, "day", ta.On{}); !slices.Equal(c.profiles.list[0].spans, want) {
		t.Errorf("after new bars the sessions are wrong")
	}
	// A rebuilt type has other display bars: Renko's bricks are split anew, and again when a live bar
	// changes its box (rebuilt on the UI thread here, without Wake).
	c.SetType(Renko)
	c.SetStudies(st(24))
	layoutFrame(c, &r, &ops)
	if c.profiles.splits != splits+2 {
		t.Errorf("Renko's bricks were split into sessions %d times", c.profiles.splits-splits-1)
	}
	if want := ta.ProfileSessions(c.disp.bars, "day", ta.On{}); !slices.Equal(c.profiles.list[0].spans, want) {
		t.Errorf("Renko's sessions are %v, want %v", c.profiles.list[0].spans, want)
	}
	gen, box := c.Generation(), c.disp.box
	b := c.data.Bars[len(c.data.Bars)-1]
	b.Time += 3600
	b.High, b.Low = b.Close*1.5, b.Close*0.5
	c.AppendBar(b, nil)
	c.SetStudies(st(24))
	layoutFrame(c, &r, &ops)
	if c.disp.box == box || c.Generation() == gen {
		t.Fatal("the bar didn't change Renko's box; the test proves nothing")
	}
	if c.profiles.splits != splits+3 {
		t.Errorf("bricks of another box were split %d times", c.profiles.splits-splits-2)
	}
	if want := ta.ProfileSessions(c.disp.bars, "day", ta.On{}); !slices.Equal(c.profiles.list[0].spans, want) {
		t.Errorf("after another box the sessions are %v, want %v", c.profiles.list[0].spans, want)
	}
}

// A frame where only the pointer moved lays out no profile: the visible range's is recorded once for what it
// shows, as the body is.
func TestVisibleProfileIsRecorded(t *testing.T) {
	var r input.Router
	var ops op.Ops
	c := profileChart(300, profileStudy(Profile{Kind: Visible, Rows: 24, Width: 30, ValueArea: 70}))
	layouts := c.profiles.layouts
	for i := range 5 {
		c.SetHover(f32.Pt(100+float32(i)*10, 100))
		layoutFrame(c, &r, &ops)
	}
	if c.profiles.layouts != layouts {
		t.Errorf("%d layouts of the profile in frames where only the pointer moved", c.profiles.layouts-layouts)
	}
	if !dump(&ops).reaches(&c.visOps) {
		t.Error("the frame doesn't draw the recorded profile")
	}
	c.Pan(100 * c.view.Spacing)
	layoutFrame(c, &r, &ops)
	if c.profiles.layouts != layouts+1 {
		t.Errorf("a pan laid the profile out %d times", c.profiles.layouts-layouts)
	}
	// Another theme, and a live tick that changes the data, lay it out again; the pointer still doesn't.
	c.Theme = Light
	layoutFrame(c, &r, &ops)
	if c.profiles.layouts != layouts+2 {
		t.Errorf("another theme laid the profile out %d times", c.profiles.layouts-layouts-1)
	}
	last := c.data.Bars[len(c.data.Bars)-1]
	last.Close, last.Volume = last.Close+1, last.Volume+100
	c.UpdateLastBar(last, nil)
	layoutFrame(c, &r, &ops)
	if c.profiles.layouts != layouts+3 {
		t.Errorf("a live tick laid the profile out %d times", c.profiles.layouts-layouts-2)
	}
	c.SetHover(f32.Pt(150, 120))
	layoutFrame(c, &r, &ops)
	if c.profiles.layouts != layouts+3 {
		t.Error("the pointer laid the profile out after the theme and the tick")
	}
}

// The visible profile's key compares a price scale by its numbers' bits: one with a NaN in it (a Percent
// scale without a base) equals itself, so the profile isn't laid out again in every frame.
func TestVisibleKeyWithANaN(t *testing.T) {
	ps := scale.PriceScale{H: 300, Min: 1, Max: 2, Conv: scale.Conv{Mode: scale.Percent, Base: math.NaN()}}
	a := visKey{lo: 1, hi: 9, ps: scaleKeyOf(ps)}
	b := a
	if a != b {
		t.Error("a key with a NaN isn't equal to itself")
	}
	other := ps
	other.Max = 3
	if a == (visKey{lo: 1, hi: 9, ps: scaleKeyOf(other)}) {
		t.Error("keys of two scales are equal")
	}
	// scaleKeyOf names every field but Conv's Fixed and Decimals, which are for its labels: one added to the scale
	// has to be added there too.
	if n, m, l := reflect.TypeFor[scale.PriceScale]().NumField(), reflect.TypeFor[scale.Conv]().NumField(), reflect.TypeFor[scale.LogFormula]().NumField(); n != 9 || m != 5 || l != 2 {
		t.Errorf("PriceScale has %d fields, Conv %d, LogFormula %d: scaleKeyOf knows 9, 5 and 2", n, m, l)
	}
}

// A session profile is of the exchange's trading day: a Nasdaq future's begins at 17:00 Chicago, 23:00 UTC in
// winter, and one that a live bar begins does too.
func TestSessionProfilesOfAFuturesDays(t *testing.T) {
	var r input.Router
	var ops op.Ops
	c := profileChart(48, profileStudy(Profile{Kind: Sessions, Period: "day", Rows: 24, Width: 70, ValueArea: 70}))
	bars := profileBars(40)
	for i := range bars { // from Monday's 17:00, 2026-12-14 23:00 UTC
		bars[i].Time = 1_797_289_200 + int64(i)*3600
	}
	c.SetSeries(&Data{Symbol: "CME:NQ1!", Tf: "1h", Provider: "test", Bars: bars[:24]})
	c.SetStudies([]Study{profileStudy(Profile{Kind: Sessions, Period: "day", Rows: 24, Width: 70, ValueArea: 70})})
	layoutFrame(c, &r, &ops)
	if got, want := c.profiles.list[0].spans, []ta.Span{{From: 0, To: 23}}; !slices.Equal(got, want) {
		t.Errorf("one day: %v, want %v", got, want)
	}
	for _, b := range bars[24:] {
		c.AppendBar(b, nil)
		layoutFrame(c, &r, &ops)
	}
	if got, want := c.profiles.list[0].spans, []ta.Span{{From: 0, To: 23}, {From: 24, To: 39}}; !slices.Equal(got, want) {
		t.Errorf("with the next day's bars: %v, want %v", got, want)
	}
}
