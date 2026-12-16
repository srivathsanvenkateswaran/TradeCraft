package shell

import (
	"gioui.org/io/key"
	"gioui.org/layout"

	"tradecraft/internal/desktop/kit"
)

// dataWindowKeys opens the data window: ⌥D (measurements 12, 32.15).
var dataWindowKeys = kit.Shortcut{Mods: key.ModAlt, Key: "D"}

// dataWindow is the data window's state.
type dataWindow struct{}

// layoutDataWindow draws the data window for the chart the shell works on.
func (s *Shell) layoutDataWindow(gtx layout.Context) {}
