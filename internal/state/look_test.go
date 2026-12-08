package state

import "testing"

// The chart look has typed keys for what the desktop app reads, and keeps the rest of it as it is.
func TestLook(t *testing.T) {
	const in = `{"settings":{"bars":5000,"look":{"up":"#00ff00","grid":"vert","borders":true,"marginTop":20,"marginBottom":5,"newer":[1,2]}}}`
	s, err := Parse([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	l := s.Settings.Look
	if l == nil || l.Grid == nil || *l.Grid != "vert" || l.MarginTop == nil || *l.MarginTop != 20 || l.MarginBottom == nil || *l.MarginBottom != 5 {
		t.Fatalf("the look was read as %+v", l)
	}
	if string(l.Extra["up"]) != `"#00ff00"` || string(l.Extra["borders"]) != "true" || string(l.Extra["newer"]) != "[1,2]" {
		t.Errorf("the look's other keys are %v", l.Extra)
	}
	out, err := s.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if same, err := SameJSON([]byte(in), out); err != nil || !same {
		t.Errorf("written back as %s (%v)", out, err)
	}

	// A copy shares nothing.
	c := s.Clone()
	*c.Settings.Look.MarginTop = 1
	c.Settings.Look.Extra["up"][1] = 'x'
	if *l.MarginTop != 20 || string(l.Extra["up"]) != `"#00ff00"` {
		t.Error("a change of the copy's look reached the original")
	}

	// A margin that is no whole number stays as it is, and the field is nil.
	odd, err := Parse([]byte(`{"settings":{"look":{"marginTop":"high","grid":7}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if l := odd.Settings.Look; l == nil || l.MarginTop != nil || l.Grid != nil || string(l.Extra["marginTop"]) != `"high"` {
		t.Errorf("an odd look was read as %+v", l)
	}
	// A look that is no object stays in the settings' other keys.
	none, err := Parse([]byte(`{"settings":{"look":null}}`))
	if err != nil {
		t.Fatal(err)
	}
	if none.Settings.Look != nil || string(none.Settings.Extra["look"]) != "null" {
		t.Errorf("a null look was read as %+v, extra %v", none.Settings.Look, none.Settings.Extra)
	}
}
