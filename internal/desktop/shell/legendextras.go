package shell

import "gioui.org/layout"

// What the shell puts in the legend's first row through the chart's SetLegendExtras: the data's freshness
// (freshbadge.go) and the market's state (marketstatus.go) as items of TradingView's status pill after the
// title. Each owner sets its own marks, and says here what a click on one does.

// legendExtraActs is what a click on the legend's mark or button with the id does, on the chart the shell
// works on.
var legendExtraActs = map[string]func(s *Shell){}

// onLegendExtra has act run for a click on the legend's mark or button with the id. It is called from an
// init function. LegendExtraEvents hands each click out once, so the shell reads them in one place.
func onLegendExtra(id string, act func(s *Shell)) {
	if legendExtraActs[id] != nil {
		registryConflicts = append(registryConflicts, "legend extra "+id+" is registered twice")
		return
	}
	legendExtraActs[id] = act
}

// legendExtraEvents does what the clicks on the chart's marks and buttons ask.
func (s *Shell) legendExtraEvents() {
	for _, id := range s.chart.LegendExtraEvents() {
		if act := legendExtraActs[id]; act != nil {
			act(s)
		}
	}
}

// showLegendExtras gives the chart the shell works on its marks for this frame. A mark is set again only
// when it differs from the one the chart has: every SetLegendExtras has the legend drawn anew.
func (s *Shell) showLegendExtras(gtx layout.Context) {
	s.showFreshBadge()
	s.showMarketStatus(gtx)
}

// tipOf is a mark's tooltip for the chart, which keeps one text: the name, and the sentence under it after
// a line break (legendTooltip parts them).
func tipOf(name, sentence string) string {
	if sentence == "" || sentence == name {
		return name
	}
	return name + "\n" + sentence
}
