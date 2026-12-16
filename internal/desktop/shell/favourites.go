package shell

import (
	"image"
	"slices"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/state"
)

// Favourite indicators (stage 3's H8, left to stage 4): a star on each row of the Indicators dialog, and
// the starred ones in the Indicators chevron's menu above the templates, where a click adds one to the
// chart. They are settings.favIndicators, the ids in the order they were starred, a key today's browser
// version keeps without reading.
//
// TradingView's star is 22 × 22 at a row's left under the pointer (measurements 8.5 and 32.13, #808080,
// "Add to favorites"). A favourite's own look needs an account and wasn't seen: here it keeps its star, in
// the text's colour, with "Remove from favorites" (P).

const (
	favStar       = 22 // the star's box, in dp
	favStarLeft   = 26 // from the star's left to the row's name: TradingView's 464 and 490
	favAddName    = "Add to favorites"
	favRemoveName = "Remove from favorites"
	// favMost is how many favourites the chevron's menu shows (P).
	favMost = 8
)

// favStarColor is the star of a row that isn't a favourite, TradingView's in both themes.
var favStarColor = theme.Hex("#808080")

// favIndicators is the favourite indicators' ids, in their order.
func (s *Shell) favIndicators() (out []string) {
	s.cfg.State.View(func(st *state.State) {
		if st.Settings != nil {
			out = slices.Clone(st.Settings.FavIndicators)
		}
	})
	return out
}

// toggleFavourite makes indicator id a favourite, or takes it out, in one update.
func (s *Shell) toggleFavourite(id string) {
	s.update(func(st *state.State) {
		if st.Settings == nil {
			st.Settings = &state.Settings{}
		}
		fav := slices.Clone(st.Settings.FavIndicators)
		if k := slices.Index(fav, id); k >= 0 {
			fav = slices.Delete(fav, k, k+1)
		} else {
			fav = append(fav, id)
		}
		if fav == nil {
			fav = []string{}
		}
		st.Settings.FavIndicators = fav
	})
}

// layoutPickerStar draws the star of the Indicators dialog's row of indicator id, left of its name, when
// the pointer is on the row or the indicator is a favourite, and does its click. size is the row's.
func (s *Shell) layoutPickerStar(gtx layout.Context, id string, hovered bool, size image.Point) {
	p := &s.picker
	if p.stars == nil {
		p.stars = map[string]*kit.Area{}
	}
	a := p.stars[id]
	if a == nil {
		a = &kit.Area{}
		p.stars[id] = a
	}
	fav := slices.Contains(p.favs, id)
	if a.Clicked(gtx) {
		s.toggleFavourite(id)
		p.favs = s.favIndicators()
		fav = !fav
	}
	if !hovered && !fav {
		return
	}
	a.Label = favAddName
	col := favStarColor
	if fav {
		a.Label, col = favRemoveName, s.th.Text
	}
	side := gtx.Dp(favStar)
	defer op.Offset(image.Pt(-gtx.Dp(favStarLeft), (size.Y-side)/2)).Push(gtx.Ops).Pop()
	icon := op.Offset(image.Pt(gtx.Dp(2), gtx.Dp(2))).Push(gtx.Ops)
	icons.Star.Draw(gtx, favStar-4, col)
	icon.Pop()
	a.Layout(gtx, s.th, image.Pt(side, side), 4)
}
