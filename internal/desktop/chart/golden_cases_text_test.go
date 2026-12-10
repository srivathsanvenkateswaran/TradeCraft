package chart

import (
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// The golden images of Text, Note and the text on lines (PR 9), on candles in both themes at 1× and 2×:
// textsGolden has their scenes. draw-line-hint has the pointer on the selected line (renderOnHint).
func init() {
	for _, scene := range textScenes {
		for _, gc := range goldenCases(Candles) {
			gc.Name, gc.Texts = strings.Replace(gc.Name, Candles.ID(), "draw-"+scene, 1), scene
			addGoldenCases(gc)
		}
	}
}

// textScenes is textsGolden's scenes.
var textScenes = []string{"text", "text-browser", "note-selected", "line-text", "line-hint", "text-aligned"}

// textTools is Text and Note, which the op-build budget's mix has beside the other tools, with a text each.
var textTools = []string{"text", "note"}

// textsGolden is the drawings of a text scene over the last bars of bars, and the one that is selected (""
// for none). A Note has the colours of the theme it is made in, dark's with dark:
//
//   - text: two Texts as the app writes them, one of a line and one of two;
//   - text-browser: a Text as the browser wrote it, white on a box in its colour;
//   - note-selected: a Note selected: its line, dot, label, two handles and marks;
//   - line-text: a rising Trendline, a Horizontal line and a Rectangle, each with a text;
//   - line-hint: a Trendline without a text, selected, with the pointer on it: its "Add text";
//   - text-aligned: texts with a saved Text alignment: a Trendline's under its right end, a Horizontal line's
//     under the line at the left, a Rectangle's above its left corner and another's inside at the right, and a
//     Parallel channel's under its lower line in the middle.
func textsGolden(scene string, bars []series.Candle, dark bool) ([]drawings.Drawing, string) {
	n := len(bars)
	lo, hi := bars[n-1].Low, bars[n-1].High
	for _, b := range bars[n-150:] {
		lo, hi = min(lo, b.Low), max(hi, b.High)
	}
	at := func(i int) float64 { return float64(bars[n-1].Time + int64(i-(n-1))*3600) }
	pt := func(i int, k float64) [2]float64 { return [2]float64{at(i), lo + k*(hi-lo)} }
	draw := func(typ, id, col, text string, st *state.Style, pts ...[2]float64) drawings.Drawing {
		raw := state.Drawing{ID: &id, Type: &typ, Color: &col, Style: st}
		if text != "" {
			raw.Text = &text
		}
		for _, p := range pts {
			raw.Points = append(raw.Points, state.Point{Time: new(p[0]), Price: new(p[1])})
		}
		d, ok := drawings.Decode(raw)
		if !ok {
			panic(id)
		}
		return d
	}
	blueText := func() *state.Style { return &state.Style{TextColor: new("#2962ff")} }
	switch scene {
	case "text":
		return []drawings.Drawing{
			draw("text", "t", "#2962ff", "Retest <here> & \"hold\" ₹", blueText(), pt(n-120, 0.85)),
			draw("text", "u", "#f23645", "Two lines,\nthe second longer", &state.Style{TextColor: new("#f23645"), FontSize: new(16.0)}, pt(n-80, 0.2)),
		}, ""
	case "text-browser":
		return []drawings.Drawing{draw("text", "t", "#2962ff", "Retest", nil, pt(n-100, 0.8))}, ""
	case "note-selected":
		line, fill := "#dbdbdb", "#222222"
		if !dark {
			line, fill = "#000000", "#ffffff"
		}
		return []drawings.Drawing{draw("note", "n", line, "Earnings next week", &state.Style{Fill: &fill, TextColor: &line},
			pt(n-110, 0.3), pt(n-80, 0.75))}, "n"
	case "line-text":
		return []drawings.Drawing{
			draw("trend", "a", "#2962ff", "breakout", nil, pt(n-140, 0.2), pt(n-70, 0.6)),
			draw("hline", "h", "#2962ff", "resistance", &state.Style{FontSize: new(12.0)}, pt(n-60, 0.9)),
			draw("rect", "r", "#9c27b0", "zone", nil, pt(n-60, 0.15), pt(n-20, 0.4)),
		}, ""
	case "text-aligned":
		al := func(s string) *state.Style { return &state.Style{TextAlign: &s} }
		return []drawings.Drawing{
			draw("trend", "a", "#2962ff", "bottom right", al("bottom right"), pt(n-120, 0.55), pt(n-85, 0.9)),
			draw("hline", "h", "#2962ff", "bottom left", al("bottom left"), pt(n-60, 0.97)),
			draw("rect", "r", "#9c27b0", "top left", al("top left"), pt(n-120, 0.12), pt(n-95, 0.35)),
			draw("rect", "s", "#9c27b0", "inside right", al("inside right"), pt(n-88, 0.12), pt(n-63, 0.35)),
			draw("channel", "c", "#2962ff", "bottom center", al("bottom center"), pt(n-55, 0.3), pt(n-15, 0.5), pt(n-55, 0.6)),
		}, ""
	case "line-hint":
		return []drawings.Drawing{draw("trend", "a", "#2962ff", "", nil, pt(n-130, 0.25), pt(n-50, 0.65))}, "a"
	}
	panic("no text scene " + scene)
}

// A text scene's case added from this file's init is in the list the golden test walks; on a chart each has
// its text, and line-hint, with the pointer on it, its hint.
func TestTheTextGoldenCasesAreListed(t *testing.T) {
	var names []string
	for _, gc := range committedCases() {
		names = append(names, gc.Name)
	}
	for _, scene := range textScenes {
		for _, name := range []string{"draw-" + scene + "-dark-1x", "draw-" + scene + "-light-2x"} {
			if !slices.Contains(names, name) {
				t.Errorf("the golden list has no %s", name)
			}
		}
		c := testChart()
		ds, sel := textsGolden(scene, c.data.Bars, true)
		c.SetDrawings(ds, 1)
		c.Select(sel)
		m := newMouse(c)
		m.frame()
		if scene == "line-hint" {
			c.setDrawHover(sel, -1) // what renderOnHint does
			m.frame()
		}
		texts := 0
		for _, s := range c.draw.scenes {
			for _, l := range s.Labels {
				if l.Editable && (scene != "line-hint" || l.Hint) {
					texts++
				}
			}
		}
		if want := map[string]int{"text": 2, "text-browser": 1, "note-selected": 1, "line-text": 3, "line-hint": 1, "text-aligned": 5}[scene]; texts != want {
			t.Errorf("%s: %d texts, want %d", scene, texts, want)
		}
	}
}
