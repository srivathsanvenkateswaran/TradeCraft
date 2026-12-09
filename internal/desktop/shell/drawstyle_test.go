package shell

import (
	"image/color"
	"testing"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/state"
)

// rawOne is a saved drawing from its JSON, as the state reads it.
func rawOne(t *testing.T, js string) state.Drawing {
	t.Helper()
	st, err := state.Parse([]byte(`{"drawings":{"s":[` + js + `]}}`))
	if err != nil {
		t.Fatal(err)
	}
	ds, _ := st.Drawings.Get("s")
	return ds[0]
}

// decodeOne is a drawing from its JSON.
func decodeOne(t *testing.T, js string) drawings.Drawing {
	t.Helper()
	d, ok := drawings.Decode(rawOne(t, js))
	if !ok {
		t.Fatalf("%s doesn't decode", js)
	}
	return d
}

// A key that isn't saved reads as the tool's default: a Trendline is #2962ff, 2 px, solid, with text in the
// same blue at 14; a saved key reads as saved.
func TestStyleValueDefaults(t *testing.T) {
	d := decodeOne(t, `{"id":"A","type":"trend","points":[{"time":1,"price":2},{"time":3,"price":4}]}`)
	blue := color.NRGBA{0x29, 0x62, 0xff, 0xff}
	for _, c := range []struct {
		key  string
		want any
	}{
		{"color", blue}, {"style.textColor", blue}, {"style.width", 2.0}, {"style.dash", "solid"},
		{"style.fontSize", 14.0}, {"text", ""}, {"points.1.price", 4.0}, {"points.0.time", 1.0},
		{"inputs.accountSize", 1000.0}, {"inputs.risk", 25.0}, {"inputs.riskUnit", "percent"},
	} {
		if got := styleValue(&d, c.key); got != c.want {
			t.Errorf("%s reads %v (%T), want %v", c.key, got, got, c.want)
		}
	}
	d = decodeOne(t, `{"id":"A","type":"trend","points":[{"time":1,"price":2},{"time":3,"price":4}],"color":"rgba(242, 54, 69, 0.5)","text":"hi","style":{"width":3,"dash":"dotted"}}`)
	for _, c := range []struct {
		key  string
		want any
	}{
		{"color", color.NRGBA{242, 54, 69, 128}}, {"style.width", 3.0}, {"style.dash", "dotted"}, {"text", "hi"},
	} {
		if got := styleValue(&d, c.key); got != c.want {
			t.Errorf("saved: %s reads %v, want %v", c.key, got, c.want)
		}
	}
}

// setStyle writes the key it is given and keeps every other key of the drawing, its style and its points,
// known or not; the drawing it was given a copy of doesn't change. A value equal to the default is written.
func TestSetStyleKeepsUnknownKeys(t *testing.T) {
	js := `{"id":"A","type":"trend","points":[{"time":1,"price":2,"bar":7},{"time":3,"price":4}],"color":"#2962ff","mine":1,"style":{"width":3,"glow":true}}`
	orig := rawOne(t, js)
	raw := orig
	setStyle(&raw, "style.dash", "dashed")
	setStyle(&raw, "color", color.NRGBA{242, 54, 69, 128})
	setStyle(&raw, "points.0.price", 9.5)
	setStyle(&raw, "style.width", 2.0)
	got := oneJSON(t, raw)
	want := `[{"id":"A","type":"trend","points":[{"time":1,"price":9.5,"bar":7},{"time":3,"price":4}],"color":"rgba(242, 54, 69, 0.5)","style":{"width":2,"dash":"dashed","glow":true},"mine":1}]`
	if got != want {
		t.Errorf("after setStyle:\n%s\nwant\n%s", got, want)
	}
	if b := oneJSON(t, orig); b != `[{"id":"A","type":"trend","points":[{"time":1,"price":2,"bar":7},{"time":3,"price":4}],"color":"#2962ff","style":{"width":3,"glow":true},"mine":1}]` {
		t.Errorf("the original changed: %s", b)
	}
}
