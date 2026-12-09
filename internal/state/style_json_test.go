package state

import (
	"encoding/json"
	"testing"
)

// A style goes to JSON and back as state.json has it, with the keys this build doesn't know.
func TestStyleJSONRoundTrip(t *testing.T) {
	in := `{"width":3,"dash":"dashed","fill":"rgba(41, 98, 255, 0.2)","glow":{"on":true}}`
	var s Style
	if err := json.Unmarshal([]byte(in), &s); err != nil {
		t.Fatal(err)
	}
	if s.Width == nil || *s.Width != 3 || s.Dash == nil || *s.Dash != "dashed" {
		t.Fatalf("read %+v", s)
	}
	out, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != in {
		t.Errorf("wrote %s, read %s", out, in)
	}
	if err := json.Unmarshal([]byte(`[1]`), &s); err == nil {
		t.Error("an array read as a style")
	}
}
