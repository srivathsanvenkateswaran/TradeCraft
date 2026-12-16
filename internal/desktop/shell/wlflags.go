package shell

import (
	"image"
	"image/color"
	"slices"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/state"
)

// Flags, as TradingView's watchlist has them (overview, decision 25; measurements 6.2 and 6.4): a symbol can be
// flagged in one of seven colours, from its row's menu or with ⌥↵. A flag is the symbol's, not a list's: its row
// shows it in every list, and each colour with a flag is a list of its own in the list menu, after the lists,
// as TradingView's flagged lists gather from every list (P until TM2). The state keeps them as
// "watchlistFlags": by colour id, the symbols, in the order they were flagged. A colour id this build doesn't
// know is kept as it is.
//
// The colours and their order are tradingview.com's row of discs in a row's menu (measurements 48), the same
// in both themes. Their names and the mark at the row's left are ours (P): a visitor can't flag a row. A
// colour's id is the state's key, so the fourth disc, yellow since measurements 48, keeps the id "orange" it
// had as an orange one: a flag kept under it stays in its place, now yellow and called Yellow.

// wlFlagColour is one of the seven colours.
type wlFlagColour struct {
	id, name string
	col      color.NRGBA
}

// wlFlagColours are tradingview.com's seven, in its menu's order (measurements 48).
var wlFlagColours = []wlFlagColour{
	{"red", "Red", theme.Hex("#ff5252")},
	{"blue", "Blue", theme.Hex("#2979ff")},
	{"green", "Green", theme.Hex("#81c784")},
	{"orange", "Yellow", theme.Hex("#fbc02d")}, // stored as "orange", the colour's id before measurements 48
	{"purple", "Purple", theme.Hex("#ba68c8")},
	{"cyan", "Cyan", theme.Hex("#00e5ff")},
	{"pink", "Pink", theme.Hex("#f48fb1")},
}

// wlFlagMark is the mark's side at the row's left, in dp, 2 from the row's edge, before the symbol at 16 (P).
const (
	wlFlagMark = 12
	wlFlagLeft = 2
)

// wlFirstFlag is the colour ⌥↵ flags in before any was picked (P).
const wlFirstFlag = "red"

// wlChosenKey is a selected row: its list among the view's, -1 in a flagged list, and its symbol.
type wlChosenKey struct {
	list int
	sym  string
}

// wlFlagColourOf is the colour with the id, and whether there is one.
func wlFlagColourOf(id string) (wlFlagColour, bool) {
	i := slices.IndexFunc(wlFlagColours, func(c wlFlagColour) bool { return c.id == id })
	if i < 0 {
		return wlFlagColour{}, false
	}
	return wlFlagColours[i], true
}

// wlCloneFlags is a copy of the state's flags that shares nothing with them.
func wlCloneFlags(f map[string][]string) map[string][]string {
	if f == nil {
		return nil
	}
	out := make(map[string][]string, len(f))
	for k, v := range f {
		out[k] = slices.Clone(v)
	}
	return out
}

// wlFlagIndex is each flagged symbol's colour id, of the seven colours in their order.
func wlFlagIndex(f map[string][]string) map[string]string {
	idx := map[string]string{}
	for _, c := range wlFlagColours {
		for _, sym := range f[c.id] {
			if _, ok := idx[sym]; !ok {
				idx[sym] = c.id
			}
		}
	}
	return idx
}

// flagOf is sym's flag's colour id, "" for none.
func (s *Shell) flagOf(sym string) string { return s.watchlist.flagIdx[sym] }

// setFlag flags symbols in colour, one of the seven ids, or unflags them for "": a symbol has one flag, so it
// leaves the colour it had. It is one change of the state.
func (s *Shell) setFlag(symbols []string, colour string) {
	if len(symbols) == 0 {
		return
	}
	if colour != "" {
		if _, ok := wlFlagColourOf(colour); !ok {
			return
		}
		s.watchlist.lastFlag = colour
	}
	s.update(func(st *state.State) {
		flags := wlCloneFlags(st.WatchlistFlags)
		if flags == nil {
			flags = map[string][]string{}
		}
		changed := false
		for _, c := range wlFlagColours {
			list, ok := flags[c.id]
			if !ok {
				continue
			}
			kept := slices.DeleteFunc(slices.Clone(list), func(sym string) bool {
				return slices.Contains(symbols, sym) && c.id != colour
			})
			if len(kept) != len(list) {
				flags[c.id], changed = kept, true
			}
		}
		if colour != "" {
			for _, sym := range symbols {
				if !slices.Contains(flags[colour], sym) {
					flags[colour], changed = append(slices.Clip(flags[colour]), sym), true
				}
			}
		}
		if changed {
			st.WatchlistFlags = flags
		}
	})
}

// toggleFlags is Flag/Unflag and ⌥↵: the symbols are unflagged when every one of them has a flag, and flagged
// in the colour picked last otherwise.
func (s *Shell) toggleFlags(symbols []string) {
	if len(symbols) == 0 {
		return
	}
	all := !slices.ContainsFunc(symbols, func(sym string) bool { return s.flagOf(sym) == "" })
	if all {
		s.setFlag(symbols, "")
		return
	}
	s.setFlag(symbols, s.nextFlag())
}

// nextFlag is the colour a flag gets: the one picked last.
func (s *Shell) nextFlag() string {
	if s.watchlist.lastFlag == "" {
		return wlFirstFlag
	}
	return s.watchlist.lastFlag
}

// flagListName is a flagged list's name in the list menu and the head (P: TradingView's "Red list").
func flagListName(colour string) string {
	c, _ := wlFlagColourOf(colour)
	return c.name + " list"
}

// flaggedLists is the colours that have a flag, in their order.
func (s *Shell) flaggedLists() []wlFlagColour {
	var out []wlFlagColour
	for _, c := range wlFlagColours {
		if len(s.shown.Flags[c.id]) > 0 {
			out = append(out, c)
		}
	}
	return out
}

// showFlagged shows the flagged list of colour alone, or the lists again for "". It is the panel's, not
// saved (P).
func (s *Shell) showFlagged(colour string) {
	wl := &s.watchlist
	wl.flagShown, wl.stale = colour, true
	clear(wl.chosen)
}

// flaggedRows is the rows of the flagged list on screen, from the view's flags.
func (s *Shell) flaggedSymbols() []string {
	return slices.Clone(s.shown.Flags[s.watchlist.flagShown])
}

// chosenSymbols is the symbols the row menu and ⌥↵ act on: the selected rows in their order on screen, or
// the chart's symbol's row when none is selected.
func (s *Shell) chosenSymbols() []string {
	wl := &s.watchlist
	var out []string
	for _, r := range wl.rows {
		if wl.chosen[wlChosenKey{r.list, r.sym}] && !slices.Contains(out, r.sym) {
			out = append(out, r.sym)
		}
	}
	if len(out) == 0 && s.shown.Symbol != "" {
		out = []string{s.shown.Symbol}
	}
	return out
}

// layoutFlagMark draws a row's flag in its colour at the row's left, as tall as the row's content is high:
// the mark is our flag icon, filled (P).
func (s *Shell) layoutFlagMark(gtx layout.Context, colour string, height int) {
	c, ok := wlFlagColourOf(colour)
	if !ok {
		return
	}
	side := gtx.Dp(wlFlagMark)
	t := op.Offset(image.Pt(gtx.Dp(wlFlagLeft), (height-side)/2)).Push(gtx.Ops)
	icons.Flag.DrawFilled(gtx, wlFlagMark, c.col)
	area := clip.Rect{Max: image.Pt(side, side)}.Push(gtx.Ops)
	semantic.LabelOp(c.name + " flag").Add(gtx.Ops)
	area.Pop()
	t.Pop()
}

func init() {
	// ⌥↵ flags the selected rows, or the chart's symbol's, while the watchlist is on screen (6.2).
	addShellInit("watchlist-flags", func(s *Shell) {
		s.addBinding(binding{Name: key.NameReturn, Mods: key.ModAlt, Web: true, Do: func() {
			if s.watchShown() {
				s.toggleFlags(s.chosenSymbols())
			}
		}})
	})
}
