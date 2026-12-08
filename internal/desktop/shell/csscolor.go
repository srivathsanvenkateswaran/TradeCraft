package shell

import (
	"image/color"
	"math"
	"strconv"
	"strings"

	"tradecraft/internal/ta"
)

// Lightweight Charts' default colours (v5.2.1 src/api/options/series-options-defaults.ts), which the
// browser's series have when an indicator's output gives none: a line's and a histogram's.
var (
	defaultLineColor      = color.NRGBA{0x21, 0x96, 0xf3, 0xff}
	defaultHistogramColor = color.NRGBA{0x26, 0xa6, 0x9a, 0xff}
)

// outputColor is the colour an output is drawn in: s when it is a colour, else Lightweight Charts'
// default for the output's kind, as the browser's series has it.
func outputColor(s, kind string, colors colorCache) color.NRGBA {
	if c, ok := colors.parse(s); ok {
		return c
	}
	if kind == "histogram" {
		return defaultHistogramColor
	}
	return defaultLineColor
}

// outputDefault is the colour output o is drawn in without one of the user's.
func outputDefault(o ta.Output) color.NRGBA { return outputColor(o.Color, o.Kind, colorCache{}) }

// colorCache parses the colours of one run, each text once: a histogram has one per bar, of a few kinds.
type colorCache map[string]parsedColor

type parsedColor struct {
	col color.NRGBA
	ok  bool
}

// parse is cssColor of s, or the zero colour and false when s isn't one.
func (c colorCache) parse(s string) (color.NRGBA, bool) {
	if s == "" {
		return color.NRGBA{}, false
	}
	p, ok := c[s]
	if !ok {
		p.col, p.ok = cssColor(s)
		c[s] = p
	}
	return p.col, p.ok
}

// cssColor reads a colour as a browser's canvas does: a CSS colour name or transparent, #rgb, #rgba,
// #rrggbb, #rrggbbaa, rgb() and rgba(), hsl() and hsla(), with commas or with spaces and a "/" before the
// alpha, numbers or percentages. A colour of another CSS form (hwb(), lab(), color()) isn't one here.
func cssColor(s string) (color.NRGBA, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if h, ok := strings.CutPrefix(s, "#"); ok {
		return hexColor(h)
	}
	if v, ok := namedColors[s]; ok {
		return color.NRGBA{uint8(v >> 24), uint8(v >> 16), uint8(v >> 8), uint8(v)}, true
	}
	open := strings.IndexByte(s, '(')
	if open < 0 || !strings.HasSuffix(s, ")") {
		return color.NRGBA{}, false
	}
	fn, args := strings.TrimSpace(s[:open]), s[open+1:len(s)-1]
	parts, ok := colorArgs(args)
	if !ok {
		return color.NRGBA{}, false
	}
	alpha := 1.0
	if len(parts) == 4 {
		a, ok := cssNumber(parts[3], 1)
		if !ok {
			return color.NRGBA{}, false
		}
		alpha = a
	}
	var r, g, b float64
	switch fn {
	case "rgb", "rgba":
		var c [3]float64
		for i := range c {
			v, ok := cssNumber(parts[i], 255)
			if !ok {
				return color.NRGBA{}, false
			}
			c[i] = v
		}
		r, g, b = c[0], c[1], c[2]
	case "hsl", "hsla":
		h, ok := cssHue(parts[0])
		sat, ok2 := cssNumber(parts[1], 1)
		lig, ok3 := cssNumber(parts[2], 1)
		if !ok || !ok2 || !ok3 {
			return color.NRGBA{}, false
		}
		r, g, b = hslToRGB(h, sat, lig)
	default:
		return color.NRGBA{}, false
	}
	byte8 := func(v float64) uint8 { return uint8(math.Round(min(max(v, 0), 255))) }
	return color.NRGBA{byte8(r), byte8(g), byte8(b), byte8(alpha * 255)}, true
}

// hexColor reads the digits after a "#".
func hexColor(h string) (color.NRGBA, bool) {
	var v [8]uint8
	if len(h) > len(v) {
		return color.NRGBA{}, false
	}
	for i, ch := range []byte(h) {
		n, ok := hexDigit(ch)
		if !ok {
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

// colorArgs splits a colour function's arguments: three or four separated by commas, or three separated
// by spaces and an optional "/ alpha".
func colorArgs(args string) ([]string, bool) {
	if strings.Contains(args, ",") {
		parts := strings.Split(args, ",")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		return parts, len(parts) == 3 || len(parts) == 4
	}
	main, alpha, slash := strings.Cut(args, "/")
	parts := strings.Fields(main)
	if len(parts) != 3 {
		return nil, false
	}
	if slash {
		a := strings.TrimSpace(alpha)
		if a == "" || strings.ContainsAny(a, " \t") {
			return nil, false
		}
		parts = append(parts, a)
	}
	return parts, true
}

// cssNumber reads a number, or a percentage of full.
func cssNumber(s string, full float64) (float64, bool) {
	pct := strings.HasSuffix(s, "%")
	v, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	if pct {
		v = v / 100 * full
	}
	return v, true
}

// cssHue reads an angle in degrees: a number, or one with deg, grad, rad or turn.
func cssHue(s string) (float64, bool) {
	unit := 1.0
	for _, u := range []struct {
		suffix string
		deg    float64
	}{{"deg", 1}, {"grad", 0.9}, {"rad", 180 / math.Pi}, {"turn", 360}} {
		if v, ok := strings.CutSuffix(s, u.suffix); ok {
			s, unit = v, u.deg
			break
		}
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v * unit, true
}

// hslToRGB is CSS Color 4's hslToRgb: hue in degrees, saturation and lightness from 0 to 1, the result
// from 0 to 255.
func hslToRGB(h, s, l float64) (r, g, b float64) {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	s, l = min(max(s, 0), 1), min(max(l, 0), 1)
	f := func(n float64) float64 {
		k := math.Mod(n+h/30, 12)
		a := s * min(l, 1-l)
		return 255 * (l - a*max(-1, min(k-3, 9-k, 1)))
	}
	return f(0), f(8), f(4)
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

// namedColors is CSS Color 4's named colours and transparent, as 0xRRGGBBAA.
var namedColors = map[string]uint32{
	"transparent": 0x00000000,
	"aliceblue":   0xf0f8ffff, "antiquewhite": 0xfaebd7ff, "aqua": 0x00ffffff, "aquamarine": 0x7fffd4ff,
	"azure": 0xf0ffffff, "beige": 0xf5f5dcff, "bisque": 0xffe4c4ff, "black": 0x000000ff,
	"blanchedalmond": 0xffebcdff, "blue": 0x0000ffff, "blueviolet": 0x8a2be2ff, "brown": 0xa52a2aff,
	"burlywood": 0xdeb887ff, "cadetblue": 0x5f9ea0ff, "chartreuse": 0x7fff00ff, "chocolate": 0xd2691eff,
	"coral": 0xff7f50ff, "cornflowerblue": 0x6495edff, "cornsilk": 0xfff8dcff, "crimson": 0xdc143cff,
	"cyan": 0x00ffffff, "darkblue": 0x00008bff, "darkcyan": 0x008b8bff, "darkgoldenrod": 0xb8860bff,
	"darkgray": 0xa9a9a9ff, "darkgreen": 0x006400ff, "darkgrey": 0xa9a9a9ff, "darkkhaki": 0xbdb76bff,
	"darkmagenta": 0x8b008bff, "darkolivegreen": 0x556b2fff, "darkorange": 0xff8c00ff, "darkorchid": 0x9932ccff,
	"darkred": 0x8b0000ff, "darksalmon": 0xe9967aff, "darkseagreen": 0x8fbc8fff, "darkslateblue": 0x483d8bff,
	"darkslategray": 0x2f4f4fff, "darkslategrey": 0x2f4f4fff, "darkturquoise": 0x00ced1ff, "darkviolet": 0x9400d3ff,
	"deeppink": 0xff1493ff, "deepskyblue": 0x00bfffff, "dimgray": 0x696969ff, "dimgrey": 0x696969ff,
	"dodgerblue": 0x1e90ffff, "firebrick": 0xb22222ff, "floralwhite": 0xfffaf0ff, "forestgreen": 0x228b22ff,
	"fuchsia": 0xff00ffff, "gainsboro": 0xdcdcdcff, "ghostwhite": 0xf8f8ffff, "gold": 0xffd700ff,
	"goldenrod": 0xdaa520ff, "gray": 0x808080ff, "green": 0x008000ff, "greenyellow": 0xadff2fff,
	"grey": 0x808080ff, "honeydew": 0xf0fff0ff, "hotpink": 0xff69b4ff, "indianred": 0xcd5c5cff,
	"indigo": 0x4b0082ff, "ivory": 0xfffff0ff, "khaki": 0xf0e68cff, "lavender": 0xe6e6faff,
	"lavenderblush": 0xfff0f5ff, "lawngreen": 0x7cfc00ff, "lemonchiffon": 0xfffacdff, "lightblue": 0xadd8e6ff,
	"lightcoral": 0xf08080ff, "lightcyan": 0xe0ffffff, "lightgoldenrodyellow": 0xfafad2ff, "lightgray": 0xd3d3d3ff,
	"lightgreen": 0x90ee90ff, "lightgrey": 0xd3d3d3ff, "lightpink": 0xffb6c1ff, "lightsalmon": 0xffa07aff,
	"lightseagreen": 0x20b2aaff, "lightskyblue": 0x87cefaff, "lightslategray": 0x778899ff, "lightslategrey": 0x778899ff,
	"lightsteelblue": 0xb0c4deff, "lightyellow": 0xffffe0ff, "lime": 0x00ff00ff, "limegreen": 0x32cd32ff,
	"linen": 0xfaf0e6ff, "magenta": 0xff00ffff, "maroon": 0x800000ff, "mediumaquamarine": 0x66cdaaff,
	"mediumblue": 0x0000cdff, "mediumorchid": 0xba55d3ff, "mediumpurple": 0x9370dbff, "mediumseagreen": 0x3cb371ff,
	"mediumslateblue": 0x7b68eeff, "mediumspringgreen": 0x00fa9aff, "mediumturquoise": 0x48d1ccff, "mediumvioletred": 0xc71585ff,
	"midnightblue": 0x191970ff, "mintcream": 0xf5fffaff, "mistyrose": 0xffe4e1ff, "moccasin": 0xffe4b5ff,
	"navajowhite": 0xffdeadff, "navy": 0x000080ff, "oldlace": 0xfdf5e6ff, "olive": 0x808000ff,
	"olivedrab": 0x6b8e23ff, "orange": 0xffa500ff, "orangered": 0xff4500ff, "orchid": 0xda70d6ff,
	"palegoldenrod": 0xeee8aaff, "palegreen": 0x98fb98ff, "paleturquoise": 0xafeeeeff, "palevioletred": 0xdb7093ff,
	"papayawhip": 0xffefd5ff, "peachpuff": 0xffdab9ff, "peru": 0xcd853fff, "pink": 0xffc0cbff,
	"plum": 0xdda0ddff, "powderblue": 0xb0e0e6ff, "purple": 0x800080ff, "rebeccapurple": 0x663399ff,
	"red": 0xff0000ff, "rosybrown": 0xbc8f8fff, "royalblue": 0x4169e1ff, "saddlebrown": 0x8b4513ff,
	"salmon": 0xfa8072ff, "sandybrown": 0xf4a460ff, "seagreen": 0x2e8b57ff, "seashell": 0xfff5eeff,
	"sienna": 0xa0522dff, "silver": 0xc0c0c0ff, "skyblue": 0x87ceebff, "slateblue": 0x6a5acdff,
	"slategray": 0x708090ff, "slategrey": 0x708090ff, "snow": 0xfffafaff, "springgreen": 0x00ff7fff,
	"steelblue": 0x4682b4ff, "tan": 0xd2b48cff, "teal": 0x008080ff, "thistle": 0xd8bfd8ff,
	"tomato": 0xff6347ff, "turquoise": 0x40e0d0ff, "violet": 0xee82eeff, "wheat": 0xf5deb3ff,
	"white": 0xffffffff, "whitesmoke": 0xf5f5f5ff, "yellow": 0xffff00ff, "yellowgreen": 0x9acd32ff,
}
