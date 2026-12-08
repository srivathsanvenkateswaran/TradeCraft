package shell

import (
	"image/color"
	"strconv"
	"strings"
)

// colorCache parses the colours of one run, each text once: a histogram has one per bar, of a few kinds.
type colorCache map[string]color.NRGBA

// parse is cssColor of s, or the zero colour (the series' own) when s isn't one.
func (c colorCache) parse(s string) (color.NRGBA, bool) {
	if s == "" {
		return color.NRGBA{}, false
	}
	if col, ok := c[s]; ok {
		return col, col != color.NRGBA{}
	}
	col, ok := cssColor(s)
	c[s] = col
	return col, ok
}

// cssColor reads the colours that indicators give: #rgb, #rgba, #rrggbb, #rrggbbaa, rgb(r, g, b) and
// rgba(r, g, b, a) with a from 0 to 1.
func cssColor(s string) (color.NRGBA, bool) {
	s = strings.TrimSpace(s)
	if h, ok := strings.CutPrefix(s, "#"); ok {
		var v [8]uint8
		for i, ch := range []byte(h) {
			n, ok := hexDigit(ch)
			if !ok || i >= len(v) {
				return color.NRGBA{}, false
			}
			v[i] = n
		}
		switch len(h) {
		case 3, 4:
			c := color.NRGBA{v[0] * 17, v[1] * 17, v[2] * 17, 255}
			if len(h) == 4 {
				c.A = v[3] * 17
			}
			return c, true
		case 6, 8:
			c := color.NRGBA{v[0]<<4 | v[1], v[2]<<4 | v[3], v[4]<<4 | v[5], 255}
			if len(h) == 8 {
				c.A = v[6]<<4 | v[7]
			}
			return c, true
		}
		return color.NRGBA{}, false
	}
	lower := strings.ToLower(s)
	var args string
	switch {
	case strings.HasPrefix(lower, "rgba(") && strings.HasSuffix(lower, ")"):
		args = lower[5 : len(lower)-1]
	case strings.HasPrefix(lower, "rgb(") && strings.HasSuffix(lower, ")"):
		args = lower[4 : len(lower)-1]
	default:
		return color.NRGBA{}, false
	}
	parts := strings.Split(args, ",")
	if len(parts) != 3 && len(parts) != 4 {
		return color.NRGBA{}, false
	}
	var c [4]float64
	c[3] = 1
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil {
			return color.NRGBA{}, false
		}
		c[i] = v
	}
	byte8 := func(v float64) uint8 { return uint8(min(max(v, 0), 255) + 0.5) }
	return color.NRGBA{byte8(c[0]), byte8(c[1]), byte8(c[2]), byte8(c[3] * 255)}, true
}

func hexDigit(c byte) (uint8, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}
