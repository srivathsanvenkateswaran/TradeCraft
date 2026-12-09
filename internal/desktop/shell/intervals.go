package shell

import (
	"encoding/json"
	"slices"
	"strings"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// favouritesKey is the key of settings that has the starred intervals: an array of interval strings.
// Today's browser version keeps it without reading it.
const favouritesKey = "favoriteTfs"

// tfSections is the interval menu: tradingview.com's sections and their order, with the intervals of its
// own list that TradeCraft loads. Its ticks and ranges aren't intervals here, and its three longer month
// intervals are left to the change-interval box.
var tfSections = []struct {
	title string
	tfs   []string
}{
	{"Seconds", []string{"1s", "5s", "10s", "15s", "30s", "45s"}},
	{"Minutes", []string{"1m", "3m", "5m", "15m", "30m", "45m"}},
	{"Hours", []string{"1h", "2h", "3h", "4h"}},
	{"Days", []string{"1D", "1W", "1M"}},
}

// The interval menu's card is tfMenuWidth dp wide at least and tfMenuGap under the header, as
// tradingview.com's (measurements file, section 2.3). Its rows, stars and titles are the kit's.
const (
	tfMenuWidth = 196
	tfMenuGap   = 2
)

// favouritesOf is the starred intervals of a state's settings, in the order of their length, and whether
// the settings have a list of them. What isn't an interval is left out, and one that is there twice
// counts once.
func favouritesOf(st *state.Settings) ([]string, bool) {
	if st == nil || st.Extra[favouritesKey] == nil {
		return nil, false
	}
	var raw []json.RawMessage
	if json.Unmarshal(st.Extra[favouritesKey], &raw) != nil || raw == nil {
		return nil, false
	}
	favs := []string{}
	for _, r := range raw {
		var tf string
		if json.Unmarshal(r, &tf) != nil {
			continue
		}
		if t, err := series.ParseTf(tf); err != nil || tf != strings.TrimSpace(tf) || tf != tfOf(t) || slices.Contains(favs, tf) {
			continue
		}
		favs = append(favs, tf)
	}
	sortTfs(favs)
	return favs, true
}

// favourites is the intervals that have a button in the header: the state's settings.favoriteTfs, or
// defaultFavourites while the state has none.
func (s *Shell) favourites() []string {
	if s.shown.HasFavourites {
		return s.shown.Favourites
	}
	return defaultFavourites
}

// setFavourite stars tf or takes its star away, and writes the whole list to the state, so that the
// defaults don't come back when the last star goes.
func (s *Shell) setFavourite(tf string, on bool) {
	favs := slices.DeleteFunc(slices.Clone(s.favourites()), func(f string) bool { return f == tf })
	if on {
		favs = append(favs, tf)
	}
	sortTfs(favs)
	if favs == nil {
		favs = []string{}
	}
	raw, err := json.Marshal(favs)
	if err != nil {
		return
	}
	s.update(func(st *state.State) {
		if st.Settings == nil {
			st.Settings = &state.Settings{}
		}
		if st.Settings.Extra == nil {
			st.Settings.Extra = map[string]json.RawMessage{}
		}
		st.Settings.Extra[favouritesKey] = raw
	})
}

// tfMenu is the interval menu: the kit's menu under the header's button, with a row for each interval in
// tradingview.com's sections. A pick shows the chart on that interval. The star at a row's right gives the
// interval a button in the header or takes it away, and leaves the menu open.
type tfMenu struct {
	menu kit.Menu
	tfs  []string // of the menu's items; "" for a section's title
}

// build makes the menu's items, once.
func (m *tfMenu) build() {
	if m.tfs != nil {
		return
	}
	for _, sec := range tfSections {
		m.menu.Items, m.tfs = append(m.menu.Items, kit.MenuItem{Header: sec.title}), append(m.tfs, "")
		for _, tf := range sec.tfs {
			m.menu.Items = append(m.menu.Items, kit.MenuItem{Label: tfName(tf), Trailing: kit.TrailingStar})
			m.tfs = append(m.tfs, tf)
		}
	}
	// Flush: in a window too low for it, it has the window's whole height, as tradingview.com's.
	m.menu.MinWidth, m.menu.Gap, m.menu.Flush = tfMenuWidth, tfMenuGap, true
}

// mark makes the row of the interval on screen the picked one and fills the stars of the starred ones.
func (m *tfMenu) mark(shown string, favs []string) {
	for i, tf := range m.tfs {
		if tf != "" {
			m.menu.Items[i].Picked, m.menu.Items[i].On = tf == shown, slices.Contains(favs, tf)
		}
	}
}

// toggleTfMenu opens the interval menu under its button, or closes it. The menu shows the row of the
// interval on screen, also in a window too low for all of its rows.
func (s *Shell) toggleTfMenu() {
	m := &s.tfMenu
	if m.menu.IsOpen(&s.host) {
		m.menu.Close(&s.host)
		return
	}
	m.build()
	m.mark(s.shown.TF, s.favourites())
	m.menu.Open(&s.host, &s.header.more.Button)
}

// tfMenuEvents does what the interval menu's picks and stars ask for. It runs before the header is drawn,
// so that the frame shows what they changed.
func (s *Shell) tfMenuEvents(gtx layout.Context) {
	m := &s.tfMenu
	if m.tfs == nil {
		return
	}
	for {
		i, ok := m.menu.Toggled(gtx)
		if !ok {
			break
		}
		if tf := m.tfs[i]; tf != "" {
			s.setFavourite(tf, !slices.Contains(s.favourites(), tf))
		}
	}
	if i, ok := m.menu.Picked(gtx); ok && m.tfs[i] != "" {
		s.pickTf(m.tfs[i])
	}
	// A browser tab may change the interval or the stars while the menu is open.
	m.mark(s.shown.TF, s.favourites())
}
