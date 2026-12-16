package shell

import (
	"sync/atomic"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/state"
)

// hiddenTab is what the shell keeps of being a desktop tab that isn't shown (decision 16). hidden and missed
// are read on any goroutine; the rest is the window goroutine's.
type hiddenTab struct {
	hidden atomic.Bool
	missed atomic.Bool // a goroutine of the shell's asked for a frame while it was hidden
}

// SetHidden hides the shell's tab, or shows it again. Hidden, a replay that plays is paused, its charts' feeds stop, the watchlist and the
// title ask for no quotes, and nothing of it asks the window for a frame: a load that ends meanwhile waits.
// Each chart keeps its bars and its view. Shown again, it asks for one frame, in which every chart that had
// a feed starts one and loads its bars again under what it shows, without moving. It is for the window's
// goroutine, as Layout is. The browser page calls it while one of stage 4's pages shows in the chart's place.
func (s *Shell) SetHidden(hidden bool) {
	if s.tab.hidden.Load() == hidden {
		return
	}
	if !hidden {
		s.tab.hidden.Store(false)
		s.tab.missed.Store(false)
		s.tellPanels(false) // an open panel refreshes
		s.cfg.Wake()
		return
	}
	s.Blur()
	s.keepOpenText()
	s.linkCrossGone() // the crosshair this tab showed the others goes with it
	s.pauseReplay()   // a replay doesn't play on out of sight: it keeps its moment, and is written as paused
	s.forEachSlot(func(sl *slot) {
		if s.live.feed != nil {
			s.stopFeed()
			sl.resume = true
		}
		s.pauseCompareFeeds()
		s.chart.HideSyncedCrosshair()
		sl.cross = crossShown{}
	})
	s.tellPanels(true) // an open page or tab asks for no data and no frame from here on
	s.tab.hidden.Store(true)
}

// Hidden is whether SetHidden hid the shell's tab.
func (s *Shell) Hidden() bool { return s.tab.hidden.Load() }

// wakeUnlessHidden is the shell's Config.Wake: the window's own while the tab is shown, and a note for
// SetHidden while it isn't.
func (s *Shell) wakeUnlessHidden(wake func()) {
	if s.tab.hidden.Load() {
		s.tab.missed.Store(true)
		return
	}
	wake()
}

// resumeFeed starts the feed of the chart the shell works on again, and loads its bars again, when
// SetHidden stopped it: the bars it shows are as old as the tab was hidden long. A chart without bars, or with
// a load that waits its turn, is under way or hasn't been taken, gets its feed from that load: its bars may be
// another symbol's than the one it asks for now.
func (s *Shell) resumeFeed(gtx layout.Context) {
	if !s.resume {
		return
	}
	s.resume = false
	d := s.chart.Data()
	if d == nil || len(d.Bars) == 0 || s.loadComing() || s.loadErr != nil || s.live.feed != nil {
		return
	}
	s.startFeed(d)
	s.reload(gtx)
}

// LayoutID is the id of the layout the shell shows and edits, "" while the state has no layouts. A desktop
// tab remembers it. It is for the goroutine that lays the shell out.
func (s *Shell) LayoutID() string { return s.layoutID }

// Theme is the theme on screen, for what the desktop draws around the shell: the tab strip. It is for the
// goroutine that lays the shell out, and must not be changed.
func (s *Shell) Theme() *kit.Theme { return s.th }

// NewTabLayout makes the layout of a new desktop tab (⌘T): an Unnamed layout with one chart of the active
// chart's symbol and interval (decision 14), which becomes the state's open layout. It returns the
// layout's id. The shell itself stays on its own layout: a state without layouts first gets its charts as a
// layout, which the shell is bound to. One update. It is for the goroutine that lays the shell out.
func (s *Shell) NewTabLayout() string {
	sym, tf := s.cur().shown.Symbol, s.cur().shown.TF
	grid, active, now := "s", 0, s.cfg.Now()
	var id string
	s.update(func(st *state.State) {
		if !st.HasLayouts() {
			s.boundOrDropped(layouts.Ensure(st, now))
		}
		id = layouts.Create(st, state.Layout{Grid: &grid, Panes: []state.Pane{{Symbol: &sym, TF: &tf}}, Active: &active}, "", now)
	})
	return id
}

// EnsureLayout gives a state without layouts its charts as a layout, which the shell is bound to, and
// returns the id of the shell's layout. With layouts it writes nothing. The desktop calls it before a
// second tab is made beside this one (Duplicate tab), so that no two tabs wait for a layout to bind to. It
// is for the goroutine that lays the shell out.
func (s *Shell) EnsureLayout() string {
	if s.layoutID != "" {
		return s.layoutID
	}
	now := s.cfg.Now()
	s.update(func(st *state.State) {
		if !st.HasLayouts() {
			s.boundOrDropped(layouts.Ensure(st, now))
		}
	})
	if s.layoutID == "" {
		s.cfg.State.View(func(st *state.State) { s.layoutID = boundLayout(st, "") })
	}
	return s.layoutID
}

// ShowSymbol shows symbol on the shell's active chart, as a pick in symbol search does: what a page's
// symbol link asks of the last chart tab used. It is for the goroutine that lays the shell out.
func (s *Shell) ShowSymbol(symbol string) {
	if symbol != "" {
		s.within(s.cur(), func() { s.setSymbol(symbol) })
	}
}
