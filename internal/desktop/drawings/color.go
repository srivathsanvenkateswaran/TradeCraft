package drawings

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"
)

// ParseColor reads a CSS colour as state.json holds them: "#rgb", "#rrggbb", "#rrggbbaa", "rgb(r, g, b)" and
// "rgba(r, g, b, a)", in either case, with r, g and b from 0 to 255 and a from 0 to 1. A number out of
// range is clamped, as a canvas does. A colour name such as "blue" isn't read.
func ParseColor(s string) (color.NRGBA, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if hex, ok := strings.CutPrefix(s, "#"); ok {
		return parseHex(hex)
	}
	var args string
	switch {
	case strings.HasPrefix(s, "rgba(") && strings.HasSuffix(s, ")"):
		args = s[len("rgba(") : len(s)-1]
	case strings.HasPrefix(s, "rgb(") && strings.HasSuffix(s, ")"):
		args = s[len("rgb(") : len(s)-1]
	default:
		return color.NRGBA{}, false
	}
	parts := strings.Split(args, ",")
	if len(parts) != 3 && len(parts) != 4 {
		return color.NRGBA{}, false
	}
	var v [4]float64
	v[3] = 1
	for i, p := range parts {
		f, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return color.NRGBA{}, false
		}
		v[i] = f
	}
	channel := func(f float64) uint8 { return uint8(math.Round(math.Max(0, math.Min(255, f)))) }
	return color.NRGBA{channel(v[0]), channel(v[1]), channel(v[2]), channel(v[3] * 255)}, true
}

func parseHex(h string) (color.NRGBA, bool) {
	switch len(h) {
	case 3:
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	case 6, 8:
	default:
		return color.NRGBA{}, false
	}
	n, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return color.NRGBA{}, false
	}
	if len(h) == 6 {
		n = n<<8 | 0xff
	}
	return color.NRGBA{uint8(n >> 24), uint8(n >> 16), uint8(n >> 8), uint8(n)}, true
}

// FormatColor is c as the app writes it: "#rrggbb" when it is opaque, else "rgba(r, g, b, a)" with a in as
// few decimals as read back to the same alpha, at most three: 0.2 rather than 0.196.
func FormatColor(c color.NRGBA) string {
	if c.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	a := float64(c.A) / 255
	var text string
	for places := 0; places <= 3; places++ {
		scale := math.Pow(10, float64(places))
		r := math.Round(a*scale) / scale
		if uint8(math.Round(r*255)) == c.A {
			text = strconv.FormatFloat(r, 'f', -1, 64)
			break
		}
	}
	return fmt.Sprintf("rgba(%d, %d, %d, %s)", c.R, c.G, c.B, text)
}
