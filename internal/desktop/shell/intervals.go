package shell

import (
	"encoding/json"
	"image"
	"math"
	"slices"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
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

// The menus' lengths in dp, measured on tradingview.com's interval menu and main menu (measurements file,
// sections 2.3, 2.4 and 4.2).
const (
	popupInset     = 6   // from a card's edge to its rows
	popupRadius    = 6   // of a card, and of a row's fill
	popupLine      = 13  // a line between rows: 1 in the middle of 13
	tfMenuWidth    = 196 // the interval menu's card
	tfMenuGap      = 4   // under its button, as the kit's menus
	tfRowHeight    = 32
	tfRowPad       = 8  // from a row's edge to its text, and to a section's title
	tfHeaderHeight = 24 // a section's title
	starButton     = 24 // the star's box, 6 from the row's right edge; its corners are 4
	starRight      = 6
	starIcon       = 18
	scrollMark     = 4 // the mark that shows how far a menu too high for the window is scrolled, as the kit's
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

// tfMenu is the interval menu: a card under the header's button with a row for each interval, in
// sections. A click on a row shows the chart on that interval and closes the menu. The star at a row's
// right, which shows under the pointer or when the interval is starred, gives it a button in the header
// or takes it away, and leaves the menu open.
type tfMenu struct {
	popup kit.Popup
	rows  []*tfRow

	scroll, most int  // how far the rows are moved up, and how far they can be, in px
	area         bool // the tag of the handler that scrolls
	over         bool // the pointer is over the card
}

// tfRow is a row of the interval menu.
type tfRow struct {
	tf        string
	row, star kit.Area
	starred   bool // as of the last layout
	starShown bool
}

// row is the menu's row for tf, or nil.
func (m *tfMenu) row(tf string) *tfRow {
	for _, r := range m.rows {
		if r.tf == tf {
			return r
		}
	}
	return nil
}

// toggleTfMenu opens the interval menu under its button, or closes it.
func (s *Shell) toggleTfMenu() {
	m := &s.tfMenu
	if s.host.IsOpen(&m.popup) {
		s.host.Close(&m.popup)
		return
	}
	if m.rows == nil {
		for _, sec := range tfSections {
			for _, tf := range sec.tfs {
				r := &tfRow{tf: tf}
				r.row.Label = tfName(tf)
				m.rows = append(m.rows, r)
			}
		}
	}
	m.scroll, m.over = 0, false
	m.popup = kit.Popup{From: &s.header.more.Button, Place: kit.Below, Gap: tfMenuGap, Content: s.layoutTfMenu}
	s.host.Open(&m.popup)
}

// tfMenuEvents does what the clicks and the wheel on the interval menu ask for. It runs before the header
// is drawn, so that the frame shows what a click changed.
func (s *Shell) tfMenuEvents(gtx layout.Context) {
	m := &s.tfMenu
	if !s.host.IsOpen(&m.popup) {
		return
	}
	for _, r := range m.rows {
		for r.star.Clicked(gtx) {
			s.setFavourite(r.tf, !slices.Contains(s.favourites(), r.tf))
		}
		if r.row.Clicked(gtx) {
			s.host.Close(&m.popup)
			s.setTf(r.tf)
			return
		}
	}
	if m.most == 0 {
		return
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &m.area, Kinds: pointer.Scroll | pointer.Enter | pointer.Leave | pointer.Cancel,
			ScrollY: pointer.ScrollRange{Min: -m.scroll, Max: m.most - m.scroll},
		})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			switch e.Kind {
			case pointer.Scroll:
				m.scroll = max(0, min(m.scroll+int(math.Round(float64(e.Scroll.Y))), m.most))
			case pointer.Enter:
				m.over = true
			case pointer.Leave, pointer.Cancel:
				m.over = false
			}
		}
	}
}

// layoutTfMenu is the interval menu's card, at most as high as the window leaves it: what doesn't fit is
// scrolled to with the wheel.
func (s *Shell) layoutTfMenu(gtx layout.Context) layout.Dimensions {
	m, th := &s.tfMenu, s.th
	dp := gtx.Dp
	inset, rowH, headH, lineH := dp(popupInset), dp(tfRowHeight), dp(tfHeaderHeight), dp(popupLine)
	total := len(m.rows)*rowH + len(tfSections)*headH + (len(tfSections)-1)*lineH
	size := image.Pt(min(dp(tfMenuWidth), gtx.Constraints.Max.X), min(total+2*inset, gtx.Constraints.Max.Y))
	view := size.Y - 2*inset
	m.most = max(0, total-view)
	m.scroll = max(0, min(m.scroll, m.most))

	card := image.Rectangle{Max: size}
	popupCard(gtx, th, card)
	px := max(1, dp(1))
	defer clip.Rect(card.Inset(px)).Push(gtx.Ops).Pop()
	if m.most > 0 && gtx.Enabled() {
		event.Op(gtx.Ops, &m.area)
	}
	rowW := size.X - 2*inset
	favs := s.favourites()
	y := inset - m.scroll
	next := 0
	for i, sec := range tfSections {
		if i > 0 {
			if y+lineH > 0 && y < size.Y {
				kit.Fill(gtx, image.Rect(inset, y+(lineH-px)/2, inset+rowW, y+(lineH-px)/2+px), 0, th.Border)
			}
			y += lineH
		}
		if y+headH > 0 && y < size.Y {
			t := op.Offset(image.Pt(inset+dp(tfRowPad), y+(headH-th.Measure(gtx, "", kit.Tiny).Y)/2)).Push(gtx.Ops)
			lgtx := gtx
			lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, rowW-2*dp(tfRowPad)), headH)}
			th.Label(lgtx, strings.ToUpper(sec.title), kit.Tiny, th.Muted)
			t.Pop()
		}
		y += headH
		for range sec.tfs {
			r := m.rows[next]
			next++
			r.starred = slices.Contains(favs, r.tf)
			r.row.On = r.tf == s.shown.TF
			if y+rowH > 0 && y < size.Y {
				t := op.Offset(image.Pt(inset, y)).Push(gtx.Ops)
				s.layoutTfRow(gtx, r, image.Pt(rowW, rowH))
				t.Pop()
			} else {
				r.starShown = false
			}
			y += rowH
		}
	}
	if m.most > 0 && m.over {
		w := dp(scrollMark)
		length := max(view*view/total, min(view, dp(20)))
		top := inset + int(int64(view-length)*int64(m.scroll)/int64(m.most))
		kit.Fill(gtx, image.Rect(size.X-px-w, top, size.X-px, top+length), w/2, th.Scroll)
	}
	return layout.Dimensions{Size: size}
}

// layoutTfRow draws a row of the interval menu at the origin.
func (s *Shell) layoutTfRow(gtx layout.Context, r *tfRow, size image.Point) {
	th := s.th
	dp := gtx.Dp
	cols := headerColoursOf(th.Name)
	hovered := r.row.Hovered() || r.star.Hovered()
	text, star, starHover := th.Text, th.Muted, cols.pillHover
	switch {
	case r.row.On: // the interval on screen: the picked row
		kit.Fill(gtx, image.Rectangle{Max: size}, dp(popupRadius), th.ToggleOnBg)
		text, star, starHover = th.ToggleOnText, th.ToggleOnText, theme.ForLinearBlend(cols.pickedStarHover, th.ToggleOnBg)
	case hovered:
		kit.Fill(gtx, image.Rectangle{Max: size}, dp(popupRadius), th.Hover)
	}
	if r.starred && !r.row.On {
		star = th.ToggleOnBg
	}
	line := th.Measure(gtx, "", kit.Roomy).Y
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-dp(tfRowPad)-dp(starRight)-dp(starButton)), size.Y)}
	t := op.Offset(image.Pt(dp(tfRowPad), (size.Y-line)/2)).Push(gtx.Ops)
	th.Label(lgtx, r.row.Label, kit.Roomy, text)
	t.Pop()
	r.row.Layout(gtx, th, size, popupRadius)

	// The star is beside the row's area, not in it: a click on it isn't a click on the row.
	r.starShown = r.starred || hovered
	if !r.starShown {
		return
	}
	box := dp(starButton)
	defer op.Offset(image.Pt(size.X-dp(starRight)-box, (size.Y-box)/2)).Push(gtx.Ops).Pop()
	if r.star.Hovered() {
		kit.Fill(gtx, image.Rectangle{Max: image.Pt(box, box)}, dp(4), starHover)
	}
	icon := dp(starIcon)
	t = op.Offset(image.Pt((box-icon)/2, (box-icon)/2)).Push(gtx.Ops)
	if r.starred {
		r.star.Tip = kit.Tip{Name: "Remove from favorites", Side: kit.Above}
		icons.Star.DrawFilled(gtx, starIcon, star)
	} else {
		r.star.Tip = kit.Tip{Name: "Add to favorites", Side: kit.Above}
		icons.Star.Draw(gtx, starIcon, star)
	}
	t.Pop()
	r.star.On = r.starred
	r.star.Layout(gtx, th, image.Pt(box, box), 4)
}

// popupCard draws a menu's card: its shadow, its fill and, in the dark theme, the line around it, as the
// kit's menus have them.
func popupCard(gtx layout.Context, th *kit.Theme, card image.Rectangle) {
	radius := gtx.Dp(popupRadius)
	kit.Shadow(gtx, th, card, radius)
	kit.Fill(gtx, card, radius, th.MenuBg)
	if th.Name == theme.Dark.Name {
		kit.Border(gtx, card, radius, th.Border)
	}
}
