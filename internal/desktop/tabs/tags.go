package tabs

import "image/color"

// Tag is one of TradingView Desktop's colour tags, which link the tabs that share it (H6).
type Tag struct {
	Name  string // as TradingView Desktop names it, and as desktop.json keeps it
	Color color.NRGBA
}

// Tags is TradingView Desktop's nine tags in its order (measurements file, section 22.2). Their colour
// values weren't read from the app: they are TradingView's palette colours of those names (P).
var Tags = []Tag{
	{"Red", color.NRGBA{R: 0xf2, G: 0x36, B: 0x45, A: 0xff}},
	{"Green", color.NRGBA{R: 0x08, G: 0x99, B: 0x81, A: 0xff}},
	{"Blue", color.NRGBA{R: 0x29, G: 0x62, B: 0xff, A: 0xff}},
	{"Yellow", color.NRGBA{R: 0xfb, G: 0xc0, B: 0x2d, A: 0xff}},
	{"Orange", color.NRGBA{R: 0xff, G: 0x98, B: 0x00, A: 0xff}},
	{"Sky Blue", color.NRGBA{R: 0x00, G: 0xbc, B: 0xd4, A: 0xff}},
	{"Grapes Purple", color.NRGBA{R: 0x67, G: 0x3a, B: 0xb7, A: 0xff}},
	{"Rose", color.NRGBA{R: 0xe9, G: 0x1e, B: 0x63, A: 0xff}},
	{"Purple", color.NRGBA{R: 0x9c, G: 0x27, B: 0xb0, A: 0xff}},
}

// TagColor is the colour of the tag called name; zero for none, and for a name this build doesn't know.
func TagColor(name string) color.NRGBA {
	for _, t := range Tags {
		if t.Name == name {
			return t.Color
		}
	}
	return color.NRGBA{}
}
