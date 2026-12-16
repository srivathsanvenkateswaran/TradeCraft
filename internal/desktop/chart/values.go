package chart

import "image/color"

// SeriesValue is a value the legend shows at a bar: a price of the series, its change, a compare's value, the
// volume or a study's output, with the pane it is in (a Study.Pane, a compare's own pane's number for one in a
// pane of its own) and the colour the legend writes it in.
type SeriesValue struct {
	Pane        int
	Name, Value string
	Color       color.NRGBA
}

// ValuesAt is every series', compare's and study's value at bar time t, in the legend's order and format: the
// texts the legend shows with the crosshair on that bar. The series' prices are named Open, High, Low and Close
// (the types that draw only the close have Close alone), then Change, and Vol where the status line has the
// volume; a compare's value has its name and its change Change; the volume's row Vol; a study's output its
// series' Label, or the study's Name without one. A hidden, failed or pending study has no values, as its row
// has none.
//
// The bar is the display bar that opened at or before t, and there is none before the first bar or, in a replay,
// after the cut: the values end where the studies' do. It is nil until the chart has laid out its bars.
func (c *Chart) ValuesAt(t int64) []SeriesValue {
	if !c.lastOK || c.data == nil || c.afterCut(t) {
		return nil
	}
	bar := c.barOf(t)
	if bar < 0 || bar >= len(c.disp.bars) {
		return nil
	}
	f := c.last
	f.hover = bar // a compare's value is the bar's own, as with the crosshair on it
	var out []SeriesValue
	main := c.legendRows(&f, bar)

	// The status line's prices: a letter, then its value; the change and the volume after them.
	letters := map[string]string{"O": "Open", "H": "High", "L": "Low", "C": "Close", "Vol": "Vol"}
	name := ""
	for _, p := range main[1].parts {
		if !p.perBar {
			name = letters[p.text]
			continue
		}
		n := name
		switch {
		case p.role == priceChange:
			n = "Change"
		case n == "":
			n = "Close"
		}
		out = append(out, SeriesValue{Pane: 0, Name: n, Value: p.text, Color: p.col})
		name = ""
	}

	rows := func(pane int) {
		for k := range c.compares {
			if c.comparePane(k) != pane {
				continue
			}
			parts := c.compareParts(nil, k, bar, true)
			first := true
			for _, p := range parts {
				if !p.perBar {
					continue
				}
				n := "Change"
				if first {
					n, first = compareName(c.compares[k].Symbol), false
				}
				out = append(out, SeriesValue{Pane: pane, Name: n, Value: p.text, Color: p.col})
			}
		}
		if pane == 0 && len(main) > 2 && c.ShowVolume {
			for _, p := range main[2].parts {
				if p.perBar {
					out = append(out, SeriesValue{Pane: 0, Name: "Vol", Value: p.text, Color: p.col})
				}
			}
		}
		for k := range c.studies {
			s := &c.studies[k]
			if s.Pane != pane || !c.hasRow(s) {
				continue
			}
			n := 0
			for _, p := range c.studyParts(nil, s, bar, f.studyDecimals(pane)) {
				if !p.perBar {
					continue
				}
				name := s.Name
				if n < len(s.Series) && s.Series[n].Label != "" {
					name = s.Series[n].Label
				}
				out = append(out, SeriesValue{Pane: pane, Name: name, Value: p.text, Color: p.col})
				n++
			}
		}
	}
	rows(0)
	for k := range f.panes {
		rows(f.panes[k].pane)
	}
	return out
}
