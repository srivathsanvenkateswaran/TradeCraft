package tabs

import "image/color"

// Tag is one of TradingView Desktop's colour tags, which link the tabs that share it (H6).
type Tag struct {
	Name  string // as TradingView Desktop names it, and as desktop.json keeps it
	Color color.NRGBA
}

// Tags is TradingView Desktop's nine tags in its order (measurements file, sections 22.2 and 35.5). The colour
// values are the ones its tab menu draws, read live, left to right; they are not the sync tags' in the
// shell (a different feature). The names of the last three are matched to the colours by position: the
// pass read the colours, not the names under them (P).
var Tags = []Tag{
	{"Red", color.NRGBA{R: 0xf2, G: 0x36, B: 0x45, A: 0xff}},
	{"Green", color.NRGBA{R: 0x4c, G: 0xaf, B: 0x50, A: 0xff}},
	{"Blue", color.NRGBA{R: 0x31, G: 0x79, B: 0xf5, A: 0xff}},
	{"Yellow", color.NRGBA{R: 0xfd, G: 0xd8, B: 0x35, A: 0xff}},
	{"Orange", color.NRGBA{R: 0xfb, G: 0x8c, B: 0x00, A: 0xff}},
	{"Sky Blue", color.NRGBA{R: 0x00, G: 0xbc, B: 0xd4, A: 0xff}},
	{"Grapes Purple", color.NRGBA{R: 0x9c, G: 0x27, B: 0xb0, A: 0xff}},
	{"Rose", color.NRGBA{R: 0xff, G: 0x80, B: 0xab, A: 0xff}},
	{"Purple", color.NRGBA{R: 0x65, G: 0x1f, B: 0xff, A: 0xff}},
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
