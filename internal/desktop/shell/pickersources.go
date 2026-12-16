package shell

import (
	"strings"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
)

// pickerSource is a collection in the left column of the Indicators dialog, under its group's title
// ("PERSONAL", "BUILT-IN": tradingview.com's, measurements 8.5 and 32.13). My scripts and Technicals
// register themselves and keep their own lists; a source that a later file registers gives its items,
// which the list shows while the source is selected and searches with the rest, and is told the one that
// was clicked.
type pickerSource struct {
	ID, Name, Group string
	Order           int
	Icon            *icons.Icon // in the column, made for a box of 28 dp; nil for none
	Shown           func(s *Shell) bool
	Items           func(s *Shell) []pickerItem
	Add             func(s *Shell, it pickerItem)

	// cat is the built-in collection of a source that registers itself here.
	cat     pickerCat
	builtin bool
}

// pickerItem is a row of a registered source. Heading is a heading among the source's rows, shown while
// nothing is searched for: a statement over its figures.
type pickerItem struct {
	ID, Name string
	Heading  bool
}

// pickerSources is the sources, in their order: the groups are in the order of their first source.
var pickerSources = registry[pickerSource]{what: "Indicators dialog source"}

// addPickerSource registers a source, from an init function.
func addPickerSource(p pickerSource) { pickerSources.add(p.ID, p.Order, p, 1) }

func init() {
	addPickerSource(pickerSource{ID: "scripts", Name: pickerCatNames[catScripts], Group: "PERSONAL", Order: 10, Icon: pickerCatIcons[catScripts], cat: catScripts, builtin: true})
	addPickerSource(pickerSource{ID: "technicals", Name: pickerCatNames[catTechnicals], Group: "BUILT-IN", Order: 20, Icon: pickerCatIcons[catTechnicals], cat: catTechnicals, builtin: true})
}

// shownSources is the sources this shell lists.
func (s *Shell) shownSources() []*pickerSource {
	out := s.picker.sources[:0]
	for i := range pickerSources.rows {
		if p := &pickerSources.rows[i].v; p.Shown == nil || p.Shown(s) {
			out = append(out, p)
		}
	}
	s.picker.sources = out
	return out
}

// sourceArea is the column's button of source p.
func (p *picker) sourceArea(src *pickerSource) *kit.Area {
	if src.builtin {
		return &p.side[src.cat]
	}
	if p.extra == nil {
		p.extra = map[string]*kit.Area{}
	}
	a := p.extra[src.ID]
	if a == nil {
		a = &kit.Area{}
		a.Label = src.Name
		p.extra[src.ID] = a
	}
	return a
}

// sourceRows is the rows of the registered sources for the list: the selected one's items without a text,
// and with one every source's items that have it in their name, under the source's name.
func (s *Shell) sourceRows(query string) []pickerRow {
	p := &s.picker
	var rows []pickerRow
	for _, src := range s.shownSources() {
		if src.builtin || src.Items == nil || query == "" && src.ID != p.source {
			continue
		}
		var found []pickerRow
		for _, it := range src.Items(s) {
			if it.Heading {
				if query == "" {
					found = append(found, pickerRow{heading: strings.ToUpper(it.Name)})
				}
				continue
			}
			row := pickerRow{src: src.ID}
			row.def.ID, row.def.Name = it.ID, it.Name
			if query != "" {
				if !strings.Contains(strings.ToLower(it.Name), query) {
					continue
				}
				row.from, row.to = matchIn(it.Name, query)
			}
			found = append(found, row)
		}
		if len(found) > 0 {
			rows = append(append(rows, pickerRow{heading: strings.ToUpper(src.Name)}), found...)
		}
	}
	return rows
}

// pickerSourcesChanged has the Indicators dialog list a registered source's items again: the source calls
// it when what Items returns has changed.
func (s *Shell) pickerSourcesChanged() {
	s.picker.srcVersion++
	s.cfg.Wake()
}
