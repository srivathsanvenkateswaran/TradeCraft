package shell

import (
	"image"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/indicators"
	"tradecraft/internal/desktop/kit"
)

// Where an alert is made from. Each opens the Create alert dialog filled in, and writes nothing:
//
//   - the header's Alert button and ⌥A, on the active chart's last price (measurements 2, 12);
//   - the chart menu's and the plus button's "Add alert on X at P…", which stage 2 has disabled (10);
//   - a drawing's menu and the selected drawing's toolbar, "Add alert…", on a drawing that takes one;
//   - an indicator's More, "Add alert on <study>…", and a compare's More (P: TradingView's weren't opened);
//   - the watchlist row's menu, "Add alert on X…", once the watchlist's pull request opens that menu, and
//     the list menu's "Add alert on the list…" (34.1).
//
// None of them shows in a shell without alerts (Config.Alerts nil).

// The names, TradingView's.
const (
	alertLabel      = "Alert"
	alertTip        = "Create alert"
	addAlertLabel   = "Add alert…"
	tbAddAlert      = "Add alert"
	addAlertOnList  = "Add alert on the list…"
	menuCompareMore = MenuID("legendCompare") // a compare's More in the legend
)

// compareMoreWidth is the width of the menu under a compare's More button (P: the menu wasn't opened).
const compareMoreWidth unit.Dp = 260

// alertKeys is Add alert's shortcut (measurements 12).
var alertKeys = kit.Shortcut{Mods: key.ModAlt, Key: "A"}

// alertEntries is what the shell keeps for the entry points.
type alertEntries struct {
	button kit.Area // the header's
}

func init() {
	addPageAlt("A") // a page takes ⌥A from the browser
	addShellInit("alertentries", func(s *Shell) {
		if !s.hasAlerts() {
			return
		}
		s.addHeaderItem(headerItem{
			ID: "alert", Group: afterIndicators, Order: 10, Separated: true,
			Width:  s.alertButtonWidth,
			Layout: s.layoutAlertButton,
		})
		// The one separator of the group is before Alert (measurements 2): Replay, which has it in a shell
		// without alerts, gives it up.
		for _, it := range s.header.items {
			if it.ID == "replay" {
				it.Separated = false
			}
		}
		s.addBinding(binding{Name: "A", Mods: key.ModAlt, Web: true, Do: s.addAlertOnChart})
	})
	hasAlerts := func(row func(s *Shell, c menuCtx) (kit.MenuItem, bool)) func(*Shell, menuCtx) (kit.MenuItem, bool) {
		return func(s *Shell, c menuCtx) (kit.MenuItem, bool) {
			if !s.hasAlerts() {
				return kit.MenuItem{}, false
			}
			return row(s, c)
		}
	}
	// The chart menu's row, and the plus button's: stage 2's, enabled. In a shell without alerts the row
	// stays as stage 2 has it.
	addMenuRow(MenuChart, menuRow{ID: "alert",
		Row: hasAlerts(func(s *Shell, c menuCtx) (kit.MenuItem, bool) {
			return kit.MenuItem{Label: "Add alert on " + ticker(c.Symbol) + " at " + c.PriceLabel + "…", Keys: alertKeys}, true
		}),
		Act: func(s *Shell, c menuCtx) {
			s.openAlertOn(c.Slot, func(sl *slot) alertSeed { return s.seedFromChart(sl, c.Price) })
		},
	})
	addMenuRow(MenuDrawing, menuRow{ID: "alert", Order: 35, Group: 25,
		Row: hasAlerts(func(s *Shell, c menuCtx) (kit.MenuItem, bool) {
			return kit.MenuItem{Label: addAlertLabel}, c.Slot != nil && s.drawingTakesAlert(c.Slot, c.Drawing)
		}),
		Act: func(s *Shell, c menuCtx) {
			s.openAlertOn(c.Slot, func(sl *slot) alertSeed { return s.seedFromDrawing(sl, c.Drawing) })
		},
	})
	addMenuRow(MenuLegendStudy, menuRow{ID: "alert", Order: 20, Group: 2,
		Row: hasAlerts(func(s *Shell, c menuCtx) (kit.MenuItem, bool) {
			if c.Slot == nil || s.seedFromStudy(c.Slot, c.Study).Study == "" {
				return kit.MenuItem{}, false
			}
			return kit.MenuItem{Label: "Add alert on " + s.studyShortName(c.Slot, c.Study) + "…"}, true
		}),
		Act: func(s *Shell, c menuCtx) {
			s.openAlertOn(c.Slot, func(sl *slot) alertSeed { return s.seedFromStudy(sl, c.Study) })
		},
	})
	addMenuRow(menuCompareMore, menuRow{ID: "alert", Order: 10, Group: 1,
		Row: hasAlerts(func(s *Shell, c menuCtx) (kit.MenuItem, bool) {
			return kit.MenuItem{Label: "Add alert on " + ticker(c.Symbol) + "…"}, true
		}),
		Act: func(s *Shell, c menuCtx) {
			s.openAlertOn(c.Slot, func(sl *slot) alertSeed { return s.seedFromCompare(sl, c.Symbol) })
		},
	})
	addMenuRow(MenuWatchlistRow, menuRow{ID: "alert", Order: 45, Group: 2,
		Row: hasAlerts(func(s *Shell, c menuCtx) (kit.MenuItem, bool) {
			return kit.MenuItem{Label: "Add alert on " + ticker(c.Symbol) + "…"}, c.Symbol != "" && !strings.HasPrefix(c.Symbol, "###")
		}),
		Act: func(s *Shell, c menuCtx) { s.openAlertDialog(s.seedFromSymbol(c.Symbol)) },
	})
	addMenuRow(MenuWatchlistList, menuRow{ID: "alert", Order: 45, Group: 2,
		Row: hasAlerts(func(s *Shell, c menuCtx) (kit.MenuItem, bool) {
			return kit.MenuItem{Label: addAlertOnList}, c.List != ""
		}),
		Act: func(s *Shell, c menuCtx) { s.openAlertDialog(s.seedFromWatchlist(c.List)) },
	})
}

// studyShortName is the name the legend has for the study with the uid, without its inputs.
func (s *Shell) studyShortName(sl *slot, uid string) string {
	for _, st := range sl.chart.Studies() {
		if st.ID == uid {
			return st.Name
		}
	}
	// Not computed yet: its definition's name, as the legend will have it.
	if ind, ok := studyOf(sl, uid); ok && ind.ID != nil {
		if def, ok := s.indicatorDef(*ind.ID); ok {
			return indicators.ShortName(def)
		}
		return *ind.ID
	}
	return uid
}

// seedFromSymbol is a price alert on a symbol by itself, a watchlist row's: at its last price when the
// shell knows one, on the active chart's interval.
func (s *Shell) seedFromSymbol(sym string) alertSeed {
	sd := seedBase(s.cur())
	sd.Symbol = sym
	if p, ok := s.prices[sym]; ok {
		sd.Price = p
	}
	return sd
}

// openAlertOn opens the dialog for sl's chart with the seed that seed makes of it. A chart that is gone,
// and a seed of something that takes no alert, open nothing.
func (s *Shell) openAlertOn(sl *slot, seed func(sl *slot) alertSeed) {
	if sl == nil || !s.hasSlot(sl) {
		return
	}
	open := func() { s.openAlertDialog(seed(sl)) }
	if !s.onSlot(sl, open) {
		open()
	}
}

// addAlertOnChart is the header's button and ⌥A: an alert on the active chart's symbol at its last price.
func (s *Shell) addAlertOnChart() {
	if !s.hasAlerts() || s.alertsOf().dialog.open {
		return
	}
	s.openAlertOn(s.cur(), func(sl *slot) alertSeed { return s.seedFromChart(sl, s.lastClose()) })
}

// openCompareMore opens the menu of a compare's More button, under the button: the rows files registered
// for it. With none it opens nothing.
func (s *Shell) openCompareMore(sym string) {
	_, r, ok := s.chart.LegendHover()
	at := image.Pt(r.Min.X, r.Max.Y)
	if !ok {
		at = image.Pt(0, 0)
	}
	var b menuBuild
	c := s.chartCtx()
	c.Symbol = sym
	w := s.weave(menuCompareMore, c, &b, false)
	if len(w.items) == 0 {
		return
	}
	s.openWoven(legendMoreMenu, compareMoreWidth, w, at)
}

// alertButtonWidth is the header button's width: with its label, or the icon's square when narrow.
func (s *Shell) alertButtonWidth(gtx layout.Context, narrow bool) int {
	dp := gtx.Dp
	if narrow {
		return dp(undoButtonWidth)
	}
	return dp(indsLeft) + dp(indsIcon) + dp(indsGap) + s.th.Measure(gtx, alertLabel, kit.Roomy).X + dp(indsRight)
}

// layoutAlertButton draws the header's Alert button: our icon and TradingView's label, as the Replay button
// beside it.
func (s *Shell) layoutAlertButton(gtx layout.Context, r image.Rectangle, narrow bool) {
	a, th, dp := &s.alertsOf().entry.button, s.th, gtx.Dp
	for a.Clicked(gtx) {
		s.addAlertOnChart()
		gtx.Execute(op.InvalidateCmd{})
	}
	a.Label, a.Tip = alertLabel, kit.Tip{Name: alertTip, Keys: s.keysOf(alertKeys)}
	box := image.Rectangle{Max: r.Size()}
	barFill(gtx, th, box, a, false, headerColoursOf(th.Name))
	x := dp(indsLeft)
	if narrow {
		x = (box.Dx() - dp(indsIcon)) / 2
	}
	t := op.Offset(image.Pt(x, (box.Dy()-dp(indsIcon))/2)).Push(gtx.Ops)
	icons.Alert.Draw(gtx, indsIcon, th.Text)
	t.Pop()
	if !narrow {
		lx := dp(indsLeft) + dp(indsIcon) + dp(indsGap)
		size := th.Measure(gtx, alertLabel, kit.Roomy)
		t := op.Offset(image.Pt(lx, (box.Dy()-size.Y)/2)).Push(gtx.Ops)
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: size}
		th.Label(lgtx, alertLabel, kit.Roomy, th.Text)
		t.Pop()
	}
	a.Layout(gtx, th, box.Size(), barRadius)
}
