package shell

import (
	"cmp"
	"image"
	"slices"

	"gioui.org/layout"
)

// headerGroup is where in the header a registered button goes (measurements 2 and 31.1).
type headerGroup uint8

const (
	afterSymbol     headerGroup = iota // after the symbol button, before its separator: Compare
	afterIndicators                    // after the Indicators button: its chevron, then Alert and Replay
	rightGroup                         // at the right, before a separator and the Settings button: Layout setup, Save, Manage layouts
	afterSettings                      // between the Settings button and the sources' dot: the snapshot at 10, Trade at 20 (stage 4)
)

// headerItem is a button of the header that a file adds for itself (addHeaderItem), so that the pull requests
// after the grid add buttons without editing the same lines of header.go.
type headerItem struct {
	ID    string
	Group headerGroup
	Order int // within the group, smallest first
	// Separated is whether a separator goes before it, as before TradingView's Alert, after the Indicators'
	// chevron.
	Separated bool
	Shown     func() bool // nil is always
	// Width is the button's width in px: with its label, and without when narrow, which a header narrower
	// than its content asks for before it scrolls (measurements 2.2: buttons with a label lose it first).
	Width func(gtx layout.Context, narrow bool) int
	// Layout draws the button at the origin in a box of r's size; r is where it is in px of the window.
	Layout func(gtx layout.Context, r image.Rectangle, narrow bool)

	rect image.Rectangle // where it was drawn last, in px of the window; empty while not shown
}

// addHeaderItem adds a button to the header.
func (s *Shell) addHeaderItem(it headerItem) {
	h := &s.header
	h.items = append(h.items, &it)
	slices.SortStableFunc(h.items, func(a, b *headerItem) int {
		return cmp.Or(cmp.Compare(a.Group, b.Group), cmp.Compare(a.Order, b.Order))
	})
}

// headerItemRect is where the button id was drawn in the last frame, in px of the window.
func (s *Shell) headerItemRect(id string) image.Rectangle {
	for _, it := range s.header.items {
		if it.ID == id {
			return it.rect
		}
	}
	return image.Rectangle{}
}

// shownItems is the registered buttons of group g that are shown now, in their order.
func (h *header) shownItems(g headerGroup) []*headerItem {
	var out []*headerItem
	for _, it := range h.items {
		if it.Group == g && (it.Shown == nil || it.Shown()) {
			out = append(out, it)
		}
	}
	return out
}

// itemsWidth is how wide group g's shown buttons are with their separators: one before each Separated item,
// and one after the right group when it has any.
func (h *header) itemsWidth(gtx layout.Context, g headerGroup, narrow bool) int {
	w := 0
	items := h.shownItems(g)
	for _, it := range items {
		if it.Separated {
			w += gtx.Dp(separatorWidth)
		}
		w += it.Width(gtx, narrow)
	}
	if g == rightGroup && len(items) > 0 {
		w += gtx.Dp(separatorWidth)
	}
	return w
}

// layoutItems draws group g's shown buttons from x in the header's content, which is moved by off from the
// window's left, and returns the separators it drew before Separated items, in the content's px.
func (h *header) layoutItems(gtx layout.Context, g headerGroup, x, height, off int, narrow bool, at func(x, y int, draw func())) (seps []int) {
	for _, it := range h.items {
		if it.Group == g {
			it.rect = image.Rectangle{}
		}
	}
	for _, it := range h.shownItems(g) {
		if it.Separated {
			seps = append(seps, x)
			x += gtx.Dp(separatorWidth)
		}
		w := it.Width(gtx, narrow)
		it.rect = image.Rect(x+off, 0, x+off+w, height)
		r := it.rect
		at(x, 0, func() { it.Layout(gtx, r, narrow) })
		x += w
	}
	return seps
}
