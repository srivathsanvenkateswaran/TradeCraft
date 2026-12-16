package shell

import (
	"image"
	"slices"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/watch"
	"tradecraft/internal/state"
)

// Sections of a list, as TradingView's watchlist has them (overview, decision 25; measurements 6.4): an entry
// "###NAME" among a list's symbols heads the symbols after it, up to the next one. The heading has a chevron
// at 16 and the name at 42 in 11/16 capitals, and stays at the list's top while its rows scroll under it. A
// click on it collapses its rows and another shows them again; that isn't saved (P: section 6.4 couldn't see
// whether TradingView keeps it). An empty section's heading stays. A row dragged onto a section's rows goes
// among them, and onto its heading's lower half to its top (6.5).
//
// The heading is 36 high over rows of 30, as tradingview.com's (6.4) and TradingView Desktop's (47.4) is: a line
// of 1, 6 of room, then 30 with the chevron and the name in their middle, the last pixel of which is the next
// row's line. All lists' headings are as high.
//
// Sorted by a column, a list shows no sections, its symbols sorted together (P). Wherever symbols are read
// — the quotes, the hub's subscriptions, alerts — a section's entry is skipped (state.Symbols).

// The heading's lengths in dp (6.4).
const (
	wlSectionChevron = 16 // the chevron's box starts here
	wlSectionName    = 42 // and the name here
	wlSectionIcon    = 18 // the chevron's box
	wlSectionHeight  = 36 // the heading in the list (47.4)
	wlSectionInner   = 30 // the part the chevron and the name are in the middle of, which ends 1 under the heading
)

// wlCollapseKey is a section: its list's name and its entry.
type wlCollapseKey struct{ list, entry string }

// addListSecs puts the rows of the view's list i and its sections on screen: the rows before its first
// section, then each section's, unless the rows are sorted.
func (s *Shell) addListSecs(i int, l watchList) {
	wl := &s.watchlist
	sorted := wl.sortBy >= 0
	grouped := !sorted && slices.ContainsFunc(l.Symbols, watch.IsSection)
	syms := state.Symbols(l.Symbols)
	cur := wlSec{list: i, name: l.Name, from: len(wl.rows), title: strings.ToUpper(l.Name), count: strconv.Itoa(len(syms)), grouped: grouped}
	done := func(next string) {
		cur.n, cur.next = len(wl.rows)-cur.from, next
		if sorted {
			slices.SortStableFunc(wl.rows[cur.from:], wl.compare)
		}
		wl.secs = append(wl.secs, cur)
	}
	for _, e := range l.Symbols {
		if watch.IsSection(e) {
			if grouped {
				done(e)
				cur = wlSec{list: i, name: l.Name, from: len(wl.rows), section: e, title: strings.ToUpper(watch.SectionName(e)), grouped: true}
			}
			continue
		}
		wl.rows = append(wl.rows, wlRow{list: i, sym: e, ticker: ticker(e), q: s.rowQuote(e)})
		if !wl.seen[e] { // in All lists a symbol may be in two lists
			wl.seen[e] = true
			wl.syms = append(wl.syms, e)
		}
	}
	done("")
}

// toggleSection collapses the section k on screen, or shows its rows again.
func (s *Shell) toggleSection(k int) {
	wl := &s.watchlist
	if k < 0 || k >= len(wl.secs) || wl.secs[k].section == "" {
		return
	}
	if wl.collapsed == nil {
		wl.collapsed = map[wlCollapseKey]bool{}
	}
	key := wlCollapseKey{wl.secs[k].name, wl.secs[k].section}
	if wl.collapsed[key] {
		delete(wl.collapsed, key)
	} else {
		wl.collapsed[key] = true
	}
	wl.stale = true
}

// addSection puts a section called name into the list called list after its entry after, or at its end for
// "", in one change.
func (s *Shell) addSection(list, name, after string) {
	s.update(func(st *state.State) {
		lists := watch.Lists(st)
		if _, ok := watch.AddSection(lists, list, name, after); ok {
			st.Watchlists = lists
		}
	})
}

// openSection asks for a section's name, to add it to list after the entry after.
func (d *nameDialog) openSection(s *Shell, list, after string) {
	d.kind, d.list, d.after, d.focus, d.unchecked = nameSection, list, after, true, true
	d.dialog.Title, d.ok.Label = "Add section", "Add"
	d.field.SetText("")
	d.dialog.Open(&s.host, &s.watchlist.name.Button)
}

// layoutSectionHead draws a section's heading in the constraints' Max: its chevron, down while its rows show
// and right while they are collapsed, and its name in capitals. A click on it collapses it.
func (s *Shell) layoutSectionHead(gtx layout.Context, h *wlHead) layout.Dimensions {
	wl, th := &s.watchlist, s.th
	dp := gtx.Dp
	size := gtx.Constraints.Max
	sc := wl.secs[h.sec]
	collapsed := wl.collapsed[wlCollapseKey{sc.name, sc.section}]
	fill := th.Bg
	if h.area.Hovered() {
		fill = th.Hover
	}
	paint.FillShape(gtx.Ops, fill, clip.Rect{Max: size}.Op())
	line := max(1, dp(1))
	paint.FillShape(gtx.Ops, th.Hover, clip.Rect{Max: image.Pt(size.X, line)}.Op())
	icon := icons.ChevronDown
	if collapsed {
		icon = icons.ChevronRight
	}
	// The chevron and the name are in the middle of the heading's last 30, which ends on the next row's line.
	inner := dp(wlSectionInner)
	base := size.Y + line - inner
	t := op.Offset(image.Pt(dp(wlSectionChevron), base+(inner-dp(wlSectionIcon))/2)).Push(gtx.Ops)
	icon.Draw(gtx, wlSectionIcon, th.Muted)
	t.Pop()
	textH := th.Measure(gtx, "", kit.Tiny).Y
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-dp(wlSectionName)-dp(wlCellPad)), size.Y)}
	t = op.Offset(image.Pt(dp(wlSectionName), base+(inner-textH)/2)).Push(gtx.Ops)
	th.Label(lgtx, sc.title, kit.Tiny, th.Muted)
	t.Pop()
	name := watch.SectionName(sc.section)
	h.area.Label = "Collapse " + name
	if collapsed {
		h.area.Label = "Expand " + name
	}
	h.area.Layout(gtx, th, size, 0)
	return layout.Dimensions{Size: size}
}
