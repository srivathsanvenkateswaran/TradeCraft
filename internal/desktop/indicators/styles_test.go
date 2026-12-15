package indicators

import (
	"testing"

	"tradecraft/internal/state"
	"tradecraft/internal/ta"
)

// A spec reads each output's width and style from the entry's styles; a width outside 1 to 4 and a style
// that isn't one of the three are the output's own.
func TestSpecsReadStyles(t *testing.T) {
	styles := state.NewOrdered[state.LineStyle]()
	styles.Set("value", state.LineStyle{Width: ptr(3), Dash: ptr("dashed")})
	styles.Set("ma", state.LineStyle{Width: ptr(9), Dash: ptr("wavy")})
	styles.Set("odd", state.LineStyle{Width: ptr(2)})
	got := SpecsOf([]state.Indicator{{UID: ptr("a"), ID: ptr("rsi"), Styles: styles}})
	want := map[string]LineStyle{"value": {3, "dashed"}, "odd": {Width: 2}}
	if len(got) != 1 || len(got[0].Styles) != len(want) || got[0].Styles["value"] != want["value"] || got[0].Styles["odd"] != want["odd"] {
		t.Errorf("the styles are %+v", got[0].Styles)
	}
}

// An output's line has the width and the dash its spec gives it.
func TestALinesWidthAndDashComeFromTheSpec(t *testing.T) {
	d, ok := ta.Get("rsi")
	if !ok {
		t.Fatal("no rsi")
	}
	bars := testBars(100, 0, 3600)
	res, err := ta.Compute("rsi", bars, map[string]any{"length": 14.0, "maLength": 5.0})
	if err != nil {
		t.Fatal(err)
	}
	sp := Spec{UID: "a", ID: "rsi", Styles: map[string]LineStyle{"value": {Width: 3, Dash: "dotted"}, "ma": {Dash: "solid"}}}
	got, _ := lines(d, sp, res, len(bars))
	byKey := map[string]Line{}
	for _, l := range got {
		byKey[l.Key] = l
	}
	if l := byKey["value"]; l.Width != 3 || l.Dash != "dotted" {
		t.Errorf("value is %d wide, dash %q", l.Width, l.Dash)
	}
	if l := byKey["ma"]; l.Width != 1 || l.Dash != "" {
		t.Errorf("ma is %d wide, dash %q", l.Width, l.Dash)
	}
	plain, _ := lines(d, Spec{UID: "a", ID: "rsi"}, res, len(bars))
	if plain[0].Width != 1 || plain[0].Dash != "" {
		t.Errorf("without styles value is %d wide, dash %q", plain[0].Width, plain[0].Dash)
	}
}

// An output with a dash of its own (the Zig Zag's projected leg) is drawn with it until the person picks another.
func TestAnOutputsOwnDash(t *testing.T) {
	d := ta.Def{ID: "x", Outputs: []ta.Output{{Key: "value", Dash: "dashed"}}}
	res := ta.NewResult().Set("value", []float64{1, 2})
	for _, c := range []struct {
		style LineStyle
		want  string
	}{{LineStyle{}, "dashed"}, {LineStyle{Width: 3}, "dashed"}, {LineStyle{Dash: "dotted"}, "dotted"}, {LineStyle{Dash: "solid"}, ""}} {
		ls, _ := lines(d, Spec{Styles: map[string]LineStyle{"value": c.style}}, res, 2)
		if ls[0].Dash != c.want {
			t.Errorf("%+v: dash %q, want %q", c.style, ls[0].Dash, c.want)
		}
	}
}
