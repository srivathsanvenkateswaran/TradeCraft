package shell

import (
	"image/color"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/series"
)

// The data item of the legend's status pill (measurements 32.1; overview H8): after the symbol's title, a
// word that says the chart's bars aren't live, "10 min delayed" as TradingView has it and our words for the
// other kinds (pages.FreshPill), with our tooltip that names the source, the reason and the key that would
// fix it. A click opens Settings › Data at that key's provider. TradingView has a "Get real-time" button in
// the item and opens a card; TradeCraft has neither.
//
// Each chart shows its own bars' freshness: the slot keeps what the load said beside the bars (applyLoad,
// applyReload), so it is there after a reload, under older pages and in a tab that was hidden. A compare's
// row has no mark: the chart's compare rows take none (SetLegendExtras is the symbol's row's).

// freshMark is the data item's id among the legend's extras, and its owner's name.
const freshMark = "fresh"

// pillColour is an item's colours, light and dark: its word and icon, and the colour its fill is a tint of.
type pillColour struct{ word, tint [2]color.NRGBA }

// The data items' colours. A delay's light values and the indicative data's light and dark ones are measured
// (32.1); a delay's dark ones weren't ("Not seen"), and are the pre-market item's, which has the delay's
// colours in the light theme (P). End of day, a delay nobody measured and a stand-in take the delay's, and a
// broker's own prices the indicative data's (P).
var (
	freshDelayed = pillColour{
		word: [2]color.NRGBA{theme.Hex("#e65100"), theme.Hex("#ff9100")},
		tint: [2]color.NRGBA{theme.Hex("#ff9800"), theme.Hex("#ff9800")},
	}
	freshIndicative = pillColour{
		word: [2]color.NRGBA{theme.Hex("#ad1457"), theme.Hex("#ff4081")},
		tint: [2]color.NRGBA{theme.Hex("#e91e63"), theme.Hex("#ff4081")},
	}
)

// freshBadge is the data item a chart's legend has: marks, made from of in the theme dark says.
type freshBadge struct {
	of    series.Freshness
	dark  bool
	marks []chart.LegendMark
}

func init() {
	onLegendExtra(freshMark, func(s *Shell) { s.openDataSettings(s.fresh.Fix) })
}

// themeIndex is 1 in the dark theme and 0 in the light one, for a pair of colours.
func (s *Shell) themeIndex() int {
	if s.th.Name == theme.Dark.Name {
		return 1
	}
	return 0
}

// showFreshBadge gives the chart the shell works on the data item of its bars' freshness, or none.
func (s *Shell) showFreshBadge() {
	b := &s.badge
	dark := s.themeIndex() == 1
	if b.of == s.fresh && b.dark == dark {
		return
	}
	b.of, b.dark, b.marks = s.fresh, dark, nil
	if word := pages.FreshPill(s.fresh); word != "" {
		col := freshDelayed
		if k := s.fresh.Kind; k == series.Indicative || k == series.NotExchange {
			col = freshIndicative
		}
		i := s.themeIndex()
		b.marks = []chart.LegendMark{{ID: freshMark, Text: word, Tip: tipOf(word, pages.FreshTip(s.fresh)), Color: col.word[i], Tint: col.tint[i]}}
	}
	s.chart.SetLegendExtras(freshMark, b.marks, nil)
}
