// Package fonts embeds the desktop app's typeface: Inter 4.1 (Regular, Medium, SemiBold and Bold,
// static TTFs), under the SIL Open Font License 1.1 (OFL.txt).
//
// The browser UI asks for -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Ubuntu,
// which is SF Pro on the Mac it is mostly used on. Inter is the open font closest to SF Pro.
// Bundling it gives every platform the same text, real bold and semi-bold weights, and avoids
// parsing the system's variable fonts, which cost about 40 MB of heap.
package fonts

import (
	_ "embed"
	"fmt"
	"sync"

	"gioui.org/font"
	"gioui.org/font/opentype"
)

// Typeface is the name the collection's faces are registered under.
const Typeface = "Inter"

var (
	//go:embed Inter-Regular.ttf
	regular []byte
	//go:embed Inter-Medium.ttf
	medium []byte
	//go:embed Inter-SemiBold.ttf
	semiBold []byte
	//go:embed Inter-Bold.ttf
	bold []byte
)

var (
	once       sync.Once
	collection []font.FontFace
)

// Collection is Inter in its four weights, parsed once.
func Collection() []font.FontFace {
	once.Do(func() {
		for _, f := range []struct {
			w    font.Weight
			data []byte
		}{{font.Normal, regular}, {font.Medium, medium}, {font.SemiBold, semiBold}, {font.Bold, bold}} {
			face, err := opentype.Parse(f.data)
			if err != nil {
				panic(fmt.Sprintf("fonts: embedded Inter weight %v: %v", f.w, err))
			}
			collection = append(collection, font.FontFace{Font: font.Font{Typeface: Typeface, Weight: f.w}, Face: face})
		}
	})
	return collection
}
