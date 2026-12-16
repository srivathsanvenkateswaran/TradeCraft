package fonts

import (
	"fmt"
	"sync"

	"gioui.org/font"
	"gioui.org/font/opentype"
	"golang.org/x/image/font/gofont/gomono"
)

// MonoTypeface is the name the code editor's face is registered under: Go Mono, the Go project's
// fixed-width font, which golang.org/x/image carries under the Go project's BSD licence.
const MonoTypeface = "Go Mono"

var (
	monoOnce sync.Once
	mono     []font.FontFace
)

// Mono is Go Mono's regular face, parsed once, and after it Inter's faces for what Go Mono has no glyph
// of. It is a collection of its own, for the code editor's shaper: Collection is as it was, so that no
// other text is drawn from another font than before.
func Mono() []font.FontFace {
	monoOnce.Do(func() {
		face, err := opentype.Parse(gomono.TTF)
		if err != nil {
			panic(fmt.Sprintf("fonts: Go Mono: %v", err))
		}
		mono = append([]font.FontFace{{Font: font.Font{Typeface: MonoTypeface}, Face: face}}, Collection()...)
	})
	return mono
}
