package shell

import (
	"cmp"
	"slices"

	"tradecraft/internal/desktop/kit"
)

// MenuID names a menu that files add rows to.
type MenuID string

// The menus with registered rows. The first five are right-click menus in the kit's context look; the main
// menu and Manage layouts have the other.
const (
	MenuChart         MenuID = "chart"         // the chart pane's, and the crosshair's plus button's by a row's id
	MenuPriceScale    MenuID = "priceScale"    // the price scale's, of the price pane and of an indicator's pane
	MenuDrawing       MenuID = "drawing"       // a drawing's
	MenuLegendStudy   MenuID = "legendStudy"   // a study's More in the legend
	MenuWatchlistRow  MenuID = "watchlistRow"  // a watchlist row's right-click menu
	MenuWatchlistList MenuID = "watchlistList" // the watchlist's list menu, under its name
	MenuMain          MenuID = "main"
	MenuLayouts       MenuID = "layouts"      // Manage layouts
	MenuPositionTool  MenuID = "positionTool" // more rows of a Long or Short position's menu, after the drawing's
)

// menuCtx is what a menu was opened on: the chart, and what of it the menu has.
type menuCtx struct {
	Slot       *slot
	Pane       int     // the chart's pane the menu was opened in, 0 the price pane
	Price      float64 // the price under the pointer, and as the axis writes it
	PriceLabel string
	Symbol     string   // the chart's, or a watchlist row's
	Drawing    string   // the drawing's id
	Study      string   // the study's uid
	Rows       []string // the watchlist's selected symbols; List is the list they are in
	List       string
}

// menuRow is a registered row of a menu.
type menuRow struct {
	ID string
	// Order is the row's place in the menu's measured order (measurements 10, 6.2), among the orders the
	// menu's own rows have in their file. Rows of one Group sit between the same lines.
	Order, Group int
	// Row is the row as the menu shows it now; false leaves it out. Act is what a pick of it does, and
	// SubAct a pick of row sub of its submenu.
	Row    func(s *Shell, c menuCtx) (kit.MenuItem, bool)
	Act    func(s *Shell, c menuCtx)
	SubAct func(s *Shell, c menuCtx, sub int)
}

// menuRows is the registered rows by menu.
var menuRows = map[MenuID]*registry[menuRow]{}

// addMenuRow registers a row of menu m, from an init function. A row with the id of one of the menu's own
// rows takes that row's place, order and group: the alert and order rows that the chart's menu has
// disabled until their pull request (ids "alert", "limit", "stop", "order", "objecttree").
func addMenuRow(m MenuID, r menuRow) { menuRowsOf(m).add(r.ID, r.Order, r, 1) }

func menuRowsOf(m MenuID) *registry[menuRow] {
	reg := menuRows[m]
	if reg == nil {
		reg = &registry[menuRow]{what: "row of the " + string(m) + " menu"}
		menuRows[m] = reg
	}
	return reg
}

// menuBuild is a menu's own rows as its file makes them, to which weave adds the registered ones.
type menuBuild struct {
	rows []builtRow
}

type builtRow struct {
	id           string
	order, group int
	item         kit.MenuItem
	act          func()
	subs         []func()
	own          int // the index among the menu's own rows, -1 for a registered one
}

// add puts one of the menu's own rows in the build, and returns its index for wovenMenu.at.
func (b *menuBuild) add(id string, order, group int, item kit.MenuItem, act func()) int {
	b.rows = append(b.rows, builtRow{id: id, order: order, group: group, item: item, act: act, own: len(b.rows)})
	return len(b.rows) - 1
}

// sub gives the row added last what a pick in its submenu does.
func (b *menuBuild) sub(acts []func()) { b.rows[len(b.rows)-1].subs = acts }

// wovenMenu is a menu's rows with the registered ones among them.
type wovenMenu struct {
	items []kit.MenuItem
	acts  []func()         // by the item's index; nil for a line and for a row without one
	subs  map[int][]func() // a submenu's, by the item's index
	at    []int            // where each of the menu's own rows is, by menuBuild.add's index; -1 when it was replaced
}

// pick does what row i of the menu was picked for.
func (w *wovenMenu) pick(i int) {
	if i >= 0 && i < len(w.acts) && w.acts[i] != nil {
		w.acts[i]()
	}
}

// pickSub does what row j of row i's submenu was picked for.
func (w *wovenMenu) pickSub(i, j int) {
	if fs := w.subs[i]; j >= 0 && j < len(fs) && fs[j] != nil {
		fs[j]()
	}
}

// weave makes the menu of b's rows and the registered rows of menu m that show for c: in their orders,
// with a line between two rows of different groups. A registered row with the id of one of b's rows
// replaces it where it is. replaceOnly takes only those: the plus button's menu, which has the chart menu's
// alert and order rows and no others.
func (s *Shell) weave(m MenuID, c menuCtx, b *menuBuild, replaceOnly bool) wovenMenu {
	rows := slices.Clone(b.rows)
	if reg := menuRows[m]; reg != nil {
		for i := range reg.rows {
			r := &reg.rows[i].v
			at := slices.IndexFunc(rows, func(x builtRow) bool { return x.id == r.ID })
			if at < 0 && replaceOnly || r.Row == nil {
				continue
			}
			item, ok := r.Row(s, c)
			if !ok {
				continue
			}
			row := builtRow{id: r.ID, order: r.Order, group: r.Group, item: item, own: -1}
			if r.Act != nil {
				row.act = func() { r.Act(s, c) }
			}
			if r.SubAct != nil {
				row.subs = make([]func(), len(item.Sub))
				for j := range row.subs {
					row.subs[j] = func() { r.SubAct(s, c, j) }
				}
			}
			if at >= 0 {
				row.order, row.group = rows[at].order, rows[at].group
				rows[at] = row
			} else {
				rows = append(rows, row)
			}
		}
	}
	slices.SortStableFunc(rows, func(x, y builtRow) int { return cmp.Compare(x.order, y.order) })
	w := wovenMenu{at: make([]int, len(b.rows))}
	for i := range w.at {
		w.at[i] = -1
	}
	for i, r := range rows {
		if i > 0 && rows[i-1].group != r.group {
			w.items, w.acts = append(w.items, kit.MenuItem{}), append(w.acts, nil)
		}
		if r.own >= 0 {
			w.at[r.own] = len(w.items)
		}
		if r.subs != nil {
			if w.subs == nil {
				w.subs = map[int][]func(){}
			}
			w.subs[len(w.items)] = r.subs
		}
		w.items, w.acts = append(w.items, r.item), append(w.acts, r.act)
	}
	return w
}

// addAll puts a menu's own rows in the build as its file lists them: items with a line between the groups,
// acts by the item's index, and ids for the rows that aren't lines, in their order. The rows get the orders
// 10, 20 and so on, and each line starts the next group. It is for a menu whose rows are always the same.
func (b *menuBuild) addAll(ids []string, items []kit.MenuItem, acts []func(), subs map[int][]func()) {
	group, n := 1, 0
	for i := range items {
		if items[i].Label == "" && items[i].Icon == nil && items[i].Header == "" {
			group++
			continue
		}
		var act func()
		if i < len(acts) {
			act = acts[i]
		}
		id := ""
		if n < len(ids) {
			id = ids[n]
		}
		n++
		b.add(id, n*10, group, items[i], act)
		if fs := subs[i]; fs != nil {
			b.sub(fs)
		}
	}
}

// chartCtx is what a menu on the chart the shell works on was opened on.
func (s *Shell) chartCtx() menuCtx { return menuCtx{Slot: s.slot, Symbol: s.shown.Symbol} }
