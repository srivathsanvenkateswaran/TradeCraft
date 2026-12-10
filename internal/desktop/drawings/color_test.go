package drawings

import (
	"image/color"
	"testing"
)

func TestParseColor(t *testing.T) {
	for _, c := range []struct {
		in   string
		want color.NRGBA
	}{
		{"#2962ff", color.NRGBA{41, 98, 255, 255}},
		{"#2962FF", color.NRGBA{41, 98, 255, 255}},
		{" #2962ff ", color.NRGBA{41, 98, 255, 255}},
		{"#fff", color.NRGBA{255, 255, 255, 255}},
		{"#2962ff33", color.NRGBA{41, 98, 255, 51}},
		{"rgba(41, 98, 255, 0.2)", color.NRGBA{41, 98, 255, 51}},
		{"rgba(41,98,255,0.2)", color.NRGBA{41, 98, 255, 51}},
		{"rgba(41, 98, 255, 0.15)", color.NRGBA{41, 98, 255, 38}},
		{"rgb(8, 153, 129)", color.NRGBA{8, 153, 129, 255}},
		{"RGB(8,153,129)", color.NRGBA{8, 153, 129, 255}},
		{"rgba(242, 54, 69, 1)", color.NRGBA{242, 54, 69, 255}},
		{"rgba(0, 0, 0, 0)", color.NRGBA{}},
		// Out of range is clamped, as a canvas does.
		{"rgba(300, -4, 255, 2)", color.NRGBA{255, 0, 255, 255}},
	} {
		got, ok := ParseColor(c.in)
		if !ok || got != c.want {
			t.Errorf("ParseColor(%q) = %v, %v; want %v", c.in, got, ok, c.want)
		}
	}
	for _, bad := range []string{"", "blue", "#12", "#12345", "#gggggg", "#1234567", "rgb(1, 2)", "rgba(1, 2, 3, 4, 5)",
		"rgb(1, 2, x)", "rgb(1, 2, 3", "rgba(1, 2, 3, NaN)", "rgb(Inf, 2, 3)", "hsl(0, 0%, 0%)"} {
		if c, ok := ParseColor(bad); ok {
			t.Errorf("ParseColor(%q) = %v, ok", bad, c)
		}
	}
}

func TestFormatColor(t *testing.T) {
	for _, c := range []struct {
		in   color.NRGBA
		want string
	}{
		{color.NRGBA{41, 98, 255, 255}, "#2962ff"},
		{color.NRGBA{0, 0, 0, 255}, "#000000"},
		{color.NRGBA{41, 98, 255, 51}, "rgba(41, 98, 255, 0.2)"},
		{color.NRGBA{41, 98, 255, 38}, "rgba(41, 98, 255, 0.15)"},
		{color.NRGBA{41, 98, 255, 64}, "rgba(41, 98, 255, 0.25)"},
		{color.NRGBA{1, 2, 3, 1}, "rgba(1, 2, 3, 0.004)"},
		{color.NRGBA{1, 2, 3, 0}, "rgba(1, 2, 3, 0)"},
	} {
		if got := FormatColor(c.in); got != c.want {
			t.Errorf("FormatColor(%v) = %q, want %q", c.in, got, c.want)
		}
	}
	// Every colour comes back from its text.
	for a := 0; a < 256; a++ {
		c := color.NRGBA{12, 34, 56, uint8(a)}
		if got, ok := ParseColor(FormatColor(c)); !ok || got != c {
			t.Fatalf("ParseColor(FormatColor(%v)) = %v, %v", c, got, ok)
		}
	}
}
