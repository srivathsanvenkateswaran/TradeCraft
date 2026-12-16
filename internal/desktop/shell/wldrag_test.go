package shell

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"tradecraft/internal/state"
)

// fourLists is a state with a list of four symbols, A to D, and the chart on another one.
const fourLists = `{"panes":[{"symbol":"US:SPY","tf":"1D"}],"watchlists":{"Main":["US:A","US:B","US:C","US:D"],"Swing":["US:NVDA","US:E"]},"activeWatchlist":"Main"}`

// fourMain is fourLists' Main.
var fourMain = []string{"US:A", "US:B", "US:C", "US:D"}

// pointerAt sends a pointer event at p, in px of the window: with the primary button down when down.
func (ts *testShell) pointerAt(kind pointer.Kind, p f32.Point, down bool) {
	var b pointer.Buttons
	if down {
		b = pointer.ButtonPrimary
	}
	ts.w.Send(pointer.Event{Kind: kind, Source: pointer.Mouse, Buttons: b, Position: p})
}

// startDrag presses on the middle of the row of ticker and moves the pointer to the point to, in steps of
// a px, with the button down. It returns the press's point.
func (ts *testShell) startDrag(t *testing.T, ticker string, to f32.Point) f32.Point {
	t.Helper()
	from := f32.Pt(centre(ts.rowOf(t, ticker)))
	ts.pointerAt(pointer.Move, from, false)
	ts.pointerAt(pointer.Press, from, true)
	ts.moveTo(from, to)
	return from
}

// moveTo moves the pointer from to to with the button down, in steps of at most 4 px.
func (ts *testShell) moveTo(from, to f32.Point) {
	d := to.Sub(from)
	steps := int(max(abs32(d.X), abs32(d.Y))/4) + 1
	for i := 1; i <= steps; i++ {
		ts.pointerAt(pointer.Move, from.Add(d.Mul(float32(i)/float32(steps))), true)
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// upper and lower are points over the upper and the lower half of r, at its middle across.
func upper(r image.Rectangle) f32.Point {
	return f32.Pt(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y)+float32(r.Dy())/4)
}

func lower(r image.Rectangle) f32.Point {
	return f32.Pt(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y)+float32(r.Dy())*3/4)
}

func TestDragReordersWithinAList(t *testing.T) {
	for _, scale := range []int{1, 2} {
		ts := watchShell(t, fourLists, scale)
		to := upper(ts.rowOf(t, "A"))
		ts.startDrag(t, "D", to)
		if !ts.watchlist.drag.dragging {
			t.Fatalf("%d×: no drag after the pointer moved a row's height", scale)
		}
		// The dragged row has the fill of a selected row, and the window the arrow over the rows.
		if got := ts.watchlist.table.Selected; got != 3 {
			t.Errorf("%d×: the selected row is %d while D is dragged, want 3", scale, got)
		}
		if c := ts.w.Cursor(); c != pointer.CursorDefault {
			t.Errorf("%d×: the cursor over the rows is %v during a drag, want the arrow", scale, c)
		}
		ts.pointerAt(pointer.Release, to, false)
		if got, want := ts.listOf("Main"), []string{"US:D", "US:A", "US:B", "US:C"}; !slices.Equal(got, want) {
			t.Errorf("%d×: after dragging D onto A's upper half the list is %q, want %q", scale, got, want)
		}
		if got, want := ts.tickers(), []string{"D", "A", "B", "C"}; !slices.Equal(got, want) {
			t.Errorf("%d×: the rows are %q, want %q", scale, got, want)
		}
		if sym := ts.symbolOf(); sym != "US:SPY" {
			t.Errorf("%d×: the drop opened %s on the chart", scale, sym)
		}
		if ts.watchlist.drag.dragging || ts.watchlist.table.Selected != -1 {
			t.Errorf("%d×: the drag goes on after the release", scale)
		}

		// Onto the lower half of the last row: last.
		to = lower(ts.rowOf(t, "C"))
		ts.startDrag(t, "A", to)
		ts.pointerAt(pointer.Release, to, false)
		if got, want := ts.listOf("Main"), []string{"US:D", "US:B", "US:C", "US:A"}; !slices.Equal(got, want) {
			t.Errorf("%d×: after dragging A onto C's lower half the list is %q, want %q", scale, got, want)
		}
		// Back onto its own row: nothing changes, and the release isn't a click.
		r := ts.rowOf(t, "B")
		ts.startDrag(t, "B", lower(ts.rowOf(t, "C")))
		ts.moveTo(lower(ts.rowOf(t, "C")), f32.Pt(centre(r)))
		ts.pointerAt(pointer.Release, f32.Pt(centre(r)), false)
		if got, want := ts.listOf("Main"), []string{"US:D", "US:B", "US:C", "US:A"}; !slices.Equal(got, want) {
			t.Errorf("%d×: a drag back onto its own row made the list %q", scale, got)
		}
		if sym := ts.symbolOf(); sym != "US:SPY" {
			t.Errorf("%d×: a drag that ended on its own row opened %s", scale, sym)
		}
	}
}

// rowsDown is r moved down by n rows.
func (ts *testShell) rowsDown(r image.Rectangle, n int) image.Rectangle {
	return r.Add(image.Pt(0, n*int(wlRowHeight*ts.scale())))
}

// dragAndDrop drags the row of ticker to p and lets go there, and returns the drop the last frame before
// the release marked.
func (ts *testShell) dragAndDrop(t *testing.T, ticker string, p f32.Point) wlDrop {
	t.Helper()
	ts.startDrag(t, ticker, p)
	drop := ts.watchlist.drag.drop
	ts.pointerAt(pointer.Release, p, false)
	return drop
}

// In All lists a list's heading is a heading of tradingview.com's sections: its upper half is the end of
// the list above, its lower half the top of its own list.
func TestDragToAnotherList(t *testing.T) {
	ts := watchShell(t, fourLists, 1)
	ts.pickList(t, wlAllLists)
	// MAIN (row 0), A B C D (1 to 4), SWING (5), NVDA E (6, 7).
	swing := ts.rowOf(t, "SWING")
	if drop := ts.dragAndDrop(t, "B", lower(swing)); drop != (wlDrop{ok: true, list: "Swing", before: "US:NVDA", mark: 6}) {
		t.Errorf("over SWING's lower half the drop is %+v, want the top of Swing", drop)
	}
	if got, want := ts.listOf("Main"), []string{"US:A", "US:C", "US:D"}; !slices.Equal(got, want) {
		t.Errorf("Main is %q after B went to Swing, want %q", got, want)
	}
	if got, want := ts.listOf("Swing"), []string{"US:B", "US:NVDA", "US:E"}; !slices.Equal(got, want) {
		t.Errorf("Swing is %q after B was dropped on its heading's lower half, want it first: %q", got, want)
	}
	// MAIN, A C D (1 to 3), SWING (4), B NVDA E.
	swing = ts.rowOf(t, "SWING")
	if drop := ts.dragAndDrop(t, "E", upper(swing)); drop != (wlDrop{ok: true, list: "Main", mark: 4}) {
		t.Errorf("over SWING's upper half the drop is %+v, want the end of Main, marked on the heading's top", drop)
	}
	if got, want := ts.listOf("Main"), []string{"US:A", "US:C", "US:D", "US:E"}; !slices.Equal(got, want) {
		t.Errorf("Main is %q after E was dropped on SWING's upper half, want it last: %q", got, want)
	}
	// The first heading has no list above: both its halves are the top of its own list.
	main := ts.rowOf(t, "MAIN")
	for k, p := range []f32.Point{upper(main), lower(main)} {
		// The second time NVDA is Main's first row already.
		before := []string{"US:A", "US:NVDA"}[k]
		if drop := ts.dragAndDrop(t, "NVDA", p); drop != (wlDrop{ok: true, list: "Main", before: before, mark: 1}) {
			t.Errorf("over MAIN the drop is %+v, want the top of Main", drop)
		}
		if got := ts.listOf("Main"); len(got) == 0 || got[0] != "US:NVDA" {
			t.Errorf("Main is %q after NVDA was dropped on MAIN, want it first", got)
		}
	}

	// A symbol the list has already isn't there twice. Over that symbol's own row there, nothing is marked.
	ts2 := watchShell(t, `{"panes":[{"symbol":"US:SPY","tf":"1D"}],"watchlists":{"Main":["US:A","US:NVDA"],"Swing":["US:NVDA","US:E"]},"activeWatchlist":"Main","watchlistShowAll":true}`, 1)
	swing = ts2.rowOf(t, "SWING")
	if drop := ts2.dragAndDrop(t, "NVDA", f32.Pt(centre(ts2.rowsDown(swing, 1)))); drop.ok { // the first NVDA is Main's
		t.Errorf("over Swing's NVDA the drop is %+v, want none", drop)
	}
	if got := ts2.listOf("Main"); !slices.Equal(got, []string{"US:A", "US:NVDA"}) {
		t.Errorf("a drop on the same symbol's row changed Main: %q", got)
	}
	if drop := ts2.dragAndDrop(t, "NVDA", lower(swing)); drop != (wlDrop{ok: true, list: "Swing", before: "US:E", mark: 4}) {
		t.Errorf("over SWING's lower half the drop is %+v, want the top of Swing, before E", drop)
	}
	if got, want := ts2.listOf("Main"), []string{"US:A"}; !slices.Equal(got, want) {
		t.Errorf("Main is %q, want %q", got, want)
	}
	if got, want := ts2.listOf("Swing"), []string{"US:NVDA", "US:E"}; !slices.Equal(got, want) {
		t.Errorf("Swing is %q, want NVDA once, where it was: %q", got, want)
	}

	// Onto a row of the other list; onto the line of an empty list and its heading; onto the upper half of
	// the heading after an empty list.
	ts3 := watchShell(t, `{"panes":[{"symbol":"US:SPY","tf":"1D"}],"watchlists":{"Main":["US:A","US:B","US:C"],"Swing":["US:E"],"Empty":[]},"activeWatchlist":"Main","watchlistShowAll":true}`, 1)
	ts3.dragAndDrop(t, "A", upper(ts3.rowOf(t, "E")))
	if got, want := ts3.listOf("Swing"), []string{"US:A", "US:E"}; !slices.Equal(got, want) {
		t.Errorf("Swing is %q after A was dropped on E's upper half, want %q", got, want)
	}
	// MAIN, B C, SWING, A E, EMPTY (6), its line (7).
	line := ts3.rowOf(t, wlEmptySection)
	for _, p := range []f32.Point{upper(line), lower(line)} {
		if drop := ts3.dragAndDrop(t, "B", p); drop != (wlDrop{ok: true, list: "Empty", mark: 7}) {
			t.Errorf("over the empty list's line the drop is %+v, want that list", drop)
		}
		if got := ts3.listOf("Empty"); !slices.Equal(got, []string{"US:B"}) {
			t.Errorf("after B was dropped on the empty list's line it has %q", got)
		}
		ts3.dragAndDrop(t, "B", upper(ts3.rowOf(t, "C"))) // back to Main
	}
	if drop := ts3.dragAndDrop(t, "C", lower(ts3.rowOf(t, "EMPTY"))); drop != (wlDrop{ok: true, list: "Empty", mark: 7}) {
		t.Errorf("over the empty list's heading the drop is %+v, want that list", drop)
	}
	if got := ts3.listOf("Empty"); !slices.Equal(got, []string{"US:C"}) {
		t.Errorf("after C was dropped on EMPTY's lower half it has %q", got)
	}
}

func TestAShortPressIsAClick(t *testing.T) {
	for _, scale := range []int{1, 2} {
		ts := watchShell(t, fourLists, scale)
		from := f32.Pt(centre(ts.rowOf(t, "B")))
		ts.pointerAt(pointer.Move, from, false)
		ts.pointerAt(pointer.Press, from, true)
		// As far as tradingview.com lets the pointer go before a drag: 1 dp.
		to := from.Add(f32.Pt(0, float32(scale)))
		ts.pointerAt(pointer.Move, to, true)
		if ts.watchlist.drag.dragging {
			t.Errorf("%d×: a move of 1 dp started a drag", scale)
		}
		ts.pointerAt(pointer.Release, to, false)
		if sym := ts.symbolOf(); sym != "US:B" {
			t.Errorf("%d×: a press and release on B's row showed %q, want US:B", scale, sym)
		}
		if got := ts.listOf("Main"); !slices.Equal(got, fourMain) {
			t.Errorf("%d×: a click changed the list: %q", scale, got)
		}
		// A move of 2 dp is a drag.
		from = f32.Pt(centre(ts.rowOf(t, "C")))
		ts.pointerAt(pointer.Move, from, false)
		ts.pointerAt(pointer.Press, from, true)
		ts.pointerAt(pointer.Move, from.Add(f32.Pt(-2*float32(scale), 0)), true)
		if !ts.watchlist.drag.dragging {
			t.Errorf("%d×: a move of 2 dp didn't start a drag", scale)
		}
		ts.pointerAt(pointer.Release, from.Add(f32.Pt(-2*float32(scale), 0)), false)
		if sym := ts.symbolOf(); sym != "US:B" {
			t.Errorf("%d×: the release of a drag on C's row showed %q", scale, sym)
		}
	}
}

func TestEscCancelsADrag(t *testing.T) {
	ts := watchShell(t, fourLists, 1)
	to := upper(ts.rowOf(t, "A"))
	ts.startDrag(t, "C", to)
	if !ts.watchlist.drag.dragging || !ts.watchlist.drag.drop.ok {
		t.Fatal("no drag, or no place to drop")
	}
	ts.w.Press(key.NameEscape, 0)
	if ts.watchlist.drag.dragging || ts.watchlist.table.Selected != -1 {
		t.Error("the drag goes on after Esc")
	}
	// Moving on with the button down starts no other drag, and the release drops nothing and is no click.
	ts.moveTo(to, upper(ts.rowOf(t, "B")))
	if ts.watchlist.drag.dragging {
		t.Error("a move after Esc started another drag")
	}
	ts.pointerAt(pointer.Release, upper(ts.rowOf(t, "B")), false)
	if got := ts.listOf("Main"); !slices.Equal(got, fourMain) {
		t.Errorf("a drag ended with Esc changed the list: %q", got)
	}
	if sym := ts.symbolOf(); sym != "US:SPY" {
		t.Errorf("the release after Esc opened %s", sym)
	}

	// A release outside the rows drops nothing either: over the chart.
	over := f32.Pt(float32(ts.regions.chart.Min.X+100), float32(ts.regions.chart.Min.Y+100))
	ts.startDrag(t, "C", upper(ts.rowOf(t, "A")))
	ts.moveTo(upper(ts.rowOf(t, "A")), over)
	if d := ts.watchlist.drag; !d.dragging || d.over || !d.drop.ok {
		t.Errorf("over the chart the drag is %+v, want it going on with the mark where it was", d)
	}
	ts.pointerAt(pointer.Release, over, false)
	if got := ts.listOf("Main"); !slices.Equal(got, fourMain) {
		t.Errorf("a release over the chart changed the list: %q", got)
	}
}

func TestDropMarks(t *testing.T) {
	for _, scale := range []int{1, 2} {
		ts := watchShell(t, fourLists, scale)
		cur := upper(ts.rowOf(t, "B"))
		ts.startDrag(t, "C", cur)
		check := func(where string, p f32.Point, ok bool, before string, mark int) {
			t.Helper()
			ts.moveTo(cur, p)
			cur = p
			d := ts.watchlist.drag.drop
			if d.ok != ok || ok && (d.list != "Main" || d.before != before || d.mark != mark) {
				t.Errorf("%d×: over %s the drop is %+v, want ok %v before %q on row %d", scale, where, d, ok, before, mark)
			}
		}
		check("A's upper half", upper(ts.rowOf(t, "A")), true, "US:A", 0)
		check("A's lower half", lower(ts.rowOf(t, "A")), true, "US:B", 1)
		check("B's upper half", upper(ts.rowOf(t, "B")), true, "US:B", 1)
		check("C itself", f32.Pt(centre(ts.rowOf(t, "C"))), false, "", 0)
		check("D's upper half", upper(ts.rowOf(t, "D")), true, "US:D", 3)
		check("D's lower half", lower(ts.rowOf(t, "D")), true, "", 4)

		// Outside the panel the mark stays where it was. The golden image shell-watchlist-all has its look.
		check("B's upper half", upper(ts.rowOf(t, "B")), true, "US:B", 1)
		check("the chart", f32.Pt(float32(ts.regions.chart.Min.X+50), cur.Y), true, "US:B", 1)
		if ts.watchlist.drag.over {
			t.Errorf("%d×: the pointer is over the rows over the chart", scale)
		}
		check("B's upper half", upper(ts.rowOf(t, "B")), true, "US:B", 1)
		ts.pointerAt(pointer.Release, cur, false)
		if got, want := ts.listOf("Main"), []string{"US:A", "US:C", "US:B", "US:D"}; !slices.Equal(got, want) {
			t.Errorf("%d×: the drop on the mark made %q, want %q", scale, got, want)
		}
	}
}

// A drop on sorted rows, as on tradingview.com: the lists on screen take the order they are shown in, the
// symbol goes where the mark is in that order, and the sorting ends.
func TestADropOnSortedRows(t *testing.T) {
	ts := watchShell(t, `{"panes":[{"symbol":"US:SPY","tf":"1D"}],"watchlists":{"Main":["US:A","US:B","US:C","US:D"],"Swing":["US:F","US:E"]},"activeWatchlist":"Main","watchlistShowAll":true}`, 1)
	ts.setQuotes(map[string]Quote{"US:A": quote(4, 0), "US:B": quote(2, 0), "US:C": quote(3, 0), "US:D": quote(1, 0), "US:E": quote(5, 0), "US:F": quote(6, 0)})
	press(t, ts.w, "Last")
	if got, want := ts.tickers(), []string{"MAIN", "D", "B", "C", "A", "SWING", "E", "F"}; !slices.Equal(got, want) {
		t.Fatalf("sorted by Last the rows are %q, want %q", got, want)
	}
	// A onto C's upper half: between B and C as they are shown.
	if drop := ts.dragAndDrop(t, "A", upper(ts.rowOf(t, "C"))); drop.before != "US:C" {
		t.Fatalf("the drop is %+v", drop)
	}
	if got, want := ts.listOf("Main"), []string{"US:D", "US:B", "US:A", "US:C"}; !slices.Equal(got, want) {
		t.Errorf("Main is %q after the drop on sorted rows, want the shown order with A moved: %q", got, want)
	}
	if got, want := ts.listOf("Swing"), []string{"US:E", "US:F"}; !slices.Equal(got, want) {
		t.Errorf("Swing is %q, want the order it was shown in: %q", got, want)
	}
	if ts.watchlist.sortBy != -1 {
		t.Error("the rows are still sorted after the drop")
	}
	if _, ok := ts.w.FindButton(ts.watchlist.reset.Tip.Name); ok {
		t.Error("the button that undoes the sorting is there after the drop")
	}
	if got, want := ts.tickers(), []string{"MAIN", "D", "B", "A", "C", "SWING", "E", "F"}; !slices.Equal(got, want) {
		t.Errorf("the rows are %q after the drop, want %q", got, want)
	}

	// A drop at the place a row has already still takes the shown order.
	ts2 := watchShell(t, fourLists, 1)
	ts2.setQuotes(map[string]Quote{"US:A": quote(4, 0), "US:B": quote(2, 0), "US:C": quote(3, 0), "US:D": quote(1, 0)})
	press(t, ts2.w, "Last")
	ts2.dragAndDrop(t, "B", lower(ts2.rowOf(t, "D")))
	if got, want := ts2.listOf("Main"), []string{"US:D", "US:B", "US:C", "US:A"}; !slices.Equal(got, want) || ts2.watchlist.sortBy != -1 {
		t.Errorf("Main is %q (sorted by %d) after B was dropped where it was, want %q unsorted", got, ts2.watchlist.sortBy, want)
	}
}

// Under the last row the mark stays where it was and a release drops nothing, as on tradingview.com.
func TestAReleaseUnderTheLastRow(t *testing.T) {
	ts := watchShell(t, fourLists, 1)
	d := ts.rowOf(t, "D")
	under := f32.Pt(float32(d.Min.X+50), float32(d.Max.Y+40))
	ts.startDrag(t, "A", lower(d))
	ts.moveTo(lower(d), under)
	if drop := ts.watchlist.drag.drop; drop != (wlDrop{ok: true, list: "Main", mark: 4}) || ts.watchlist.drag.over {
		t.Errorf("under the last row the drop is %+v (over %v), want the last one, marked, and not over the rows", drop, ts.watchlist.drag.over)
	}
	ts.pointerAt(pointer.Release, under, false)
	if got := ts.listOf("Main"); !slices.Equal(got, fourMain) {
		t.Errorf("a release under the last row changed the list: %q", got)
	}
}

// Near the rows' top or bottom edge a drag scrolls them, as on tradingview.com: within 10 dp, from 200 ms
// on, 60 dp a second for each dp into that band.
func TestDragScrollsNearTheEdges(t *testing.T) {
	var syms []string
	for i := range 60 {
		syms = append(syms, fmt.Sprintf("%q", fmt.Sprintf("US:S%02d", i)))
	}
	ts := watchShell(t, `{"panes":[{"symbol":"US:SPY","tf":"1D"}],"watchlists":{"Main":[`+strings.Join(syms, ",")+`]},"activeWatchlist":"Main"}`, 1)
	rows := ts.rowsRect()
	bottom := f32.Pt(float32(rows.Min.X+100), float32(rows.Max.Y-4)) // 6 dp into the band
	ts.startDrag(t, "S02", upper(ts.rowOf(t, "S05")))
	ts.moveTo(upper(ts.rowOf(t, "S05")), bottom)
	start := ts.w.Now()
	if ts.watchlist.table.Offset() != 0 {
		t.Fatal("the rows scrolled at once")
	}
	if at, ok := ts.w.Wakeup(); !ok || at.Sub(start) != wlScrollDelay {
		t.Errorf("the next frame is asked for at %v (%v), want %v on", at.Sub(start), ok, wlScrollDelay)
	}
	ts.w.Advance(wlScrollDelay - time.Millisecond)
	if ts.watchlist.table.Offset() != 0 {
		t.Error("the rows scrolled before 200 ms")
	}
	ts.w.Advance(time.Millisecond + time.Second)
	// 6 dp into the band: 360 dp in the second, give or take a frame.
	if got := ts.watchlist.table.Offset(); got < 350 || got > 370 {
		t.Errorf("in the second after the delay the rows scrolled %d px, want about 360", got)
	}
	// Away from the edge the scroll stops, and so do the frames.
	ts.moveTo(bottom, f32.Pt(bottom.X, float32(rows.Min.Y+200)))
	stopped := ts.watchlist.table.Offset()
	ts.w.Advance(time.Second)
	if got := ts.watchlist.table.Offset(); got != stopped {
		t.Errorf("the rows went on scrolling away from the edge: %d to %d", stopped, got)
	}
	// (The chart's countdown asks for one a second: the bars are open.)
	if at, ok := ts.w.Wakeup(); ok && at.Sub(ts.w.Now()) <= 2*wlScrollFrame {
		t.Error("a frame of the scroll is asked for away from the edge")
	}
	// Up at the top edge, until the rows can't go further; then no frames.
	top := f32.Pt(bottom.X, float32(rows.Min.Y+1))
	ts.moveTo(f32.Pt(bottom.X, float32(rows.Min.Y+200)), top)
	ts.w.Advance(5 * time.Second)
	if got := ts.watchlist.table.Offset(); got != 0 {
		t.Errorf("at the top edge the rows stopped at %d", got)
	}
	if at, ok := ts.w.Wakeup(); ok && at.Sub(ts.w.Now()) <= 2*wlScrollFrame {
		t.Error("a frame of the scroll is asked for when the rows can't scroll further")
	}
	// The drop follows what scrolled under the pointer.
	if drop := ts.watchlist.drag.drop; drop.before != "US:S00" {
		t.Errorf("at the top the drop is %+v, want before the first row", drop)
	}
	ts.pointerAt(pointer.Release, top, false)
}

// When the dragged row goes from the screen during the drag, the drag ends as with Esc: the release drops
// nothing and opens no symbol.
func TestTheDraggedRowGoesAway(t *testing.T) {
	for _, tc := range []struct {
		name, drag string // and the row dragged, to D's lower half
		change     func(st *state.State)
		want       []string
	}{
		{"a browser tab takes it out of the list", "C", func(st *state.State) {
			l, _ := st.Watchlists.Get("Main")
			st.Watchlists.Set("Main", slices.DeleteFunc(slices.Clone(l), func(s string) bool { return s == "US:C" }))
		}, []string{"US:A", "US:B", "US:D"}},
		{"a browser tab shows another list", "A", func(st *state.State) {
			swing := "Swing"
			st.ActiveWatchlist = &swing
		}, fourMain},
	} {
		ts := watchShell(t, fourLists, 1)
		to := lower(ts.rowOf(t, "D"))
		from := ts.startDrag(t, tc.drag, to)
		ts.store.Update("browser", tc.change)
		ts.w.Frame()
		if ts.watchlist.drag.dragging || ts.watchlist.table.Selected != -1 {
			t.Errorf("%s: the drag goes on", tc.name)
		}
		// The release is where the press was, on the row that is there now: the pressed row's handler
		// takes it as a click unless the drag swallows it.
		ts.moveTo(to, from)
		ts.pointerAt(pointer.Release, from, false)
		if sym := ts.symbolOf(); sym != "US:SPY" {
			t.Errorf("%s: the release opened %s", tc.name, sym)
		}
		if got := ts.listOf("Main"); !slices.Equal(got, tc.want) {
			t.Errorf("%s: Main is %q, want %q", tc.name, got, tc.want)
		}
	}
}

// longLists is a state with Main of three symbols and Swing of 40, All lists on, and the chart elsewhere.
func longLists() string {
	var syms []string
	for i := range 40 {
		syms = append(syms, fmt.Sprintf("%q", fmt.Sprintf("US:S%02d", i)))
	}
	return `{"panes":[{"symbol":"US:SPY","tf":"1D"}],"watchlists":{"Main":["US:A","US:B","US:C"],"Swing":[` + strings.Join(syms, ",") + `]},"activeWatchlist":"Main","watchlistShowAll":true}`
}

// A drag of the scrollbar's thumb is the thumb's: no row is pressed, and the list isn't changed.
func TestDraggingTheScrollbarMovesNoRow(t *testing.T) {
	for _, sorted := range []bool{false, true} {
		ts := watchShell(t, longLists(), 1)
		if sorted {
			press(t, ts.w, "Symbol")
		}
		rows := ts.rowsRect()
		// In the strip, on the thumb at the top, and on the row of A, under MAIN.
		thumb := f32.Pt(float32(rows.Max.X-3), float32(rows.Min.Y+int(1.5*wlRowHeight*ts.scale())))
		ts.pointerAt(pointer.Move, thumb, false)
		ts.pointerAt(pointer.Press, thumb, true)
		ts.moveTo(thumb, thumb.Add(f32.Pt(0, 150)))
		if d := ts.watchlist.drag; d.pressed || d.dragging {
			t.Errorf("sorted %v: dragging the thumb pressed the row under it: %+v", sorted, d)
		}
		ts.pointerAt(pointer.Release, thumb.Add(f32.Pt(0, 150)), false)
		if ts.watchlist.table.Offset() == 0 {
			t.Errorf("sorted %v: the thumb's drag didn't scroll the list", sorted)
		}
		if got := ts.listOf("Main"); !slices.Equal(got, []string{"US:A", "US:B", "US:C"}) {
			t.Errorf("sorted %v: Main is %q after a drag of the thumb", sorted, got)
		}
		if got := ts.listOf("Swing"); len(got) != 40 || got[0] != "US:S00" || got[39] != "US:S39" {
			t.Errorf("sorted %v: Swing is %q after a drag of the thumb", sorted, got)
		}
	}
}

// The heading that stays at the top over the rows under it is that heading: a press on it starts no
// drag, and a drop on it follows Ruling 1b-Z's halves, marked on its edges.
func TestTheStuckHeadingIsAHeading(t *testing.T) {
	ts := watchShell(t, longLists(), 1)
	rows := ts.rowsRect()
	row := int(wlRowHeight * ts.scale())
	head := int(wlSectionHeight * ts.scale()) // a heading is 36 over rows of 30
	// Scroll so that SWING's place is above the top: its heading stays there, over S02's row.
	ts.w.Move(float32(rows.Min.X+100), float32(rows.Min.Y+100))
	ts.watchlist.table.ScrollBy(float32(7 * row))
	ts.w.Frame()
	if k, r := ts.watchlist.table.Stuck(); k != 1 || r.Min.Y != 0 || r.Dy() != head {
		t.Fatalf("the heading that stays is section %d at %v, want SWING's at the top", k, r)
	}
	top := f32.Pt(float32(rows.Min.X+100), float32(rows.Min.Y+head/2+2)) // its lower half
	// A press on it starts nothing.
	ts.pointerAt(pointer.Move, top, false)
	ts.pointerAt(pointer.Press, top, true)
	ts.moveTo(top, top.Add(f32.Pt(0, 60)))
	if d := ts.watchlist.drag; d.pressed || d.dragging {
		t.Errorf("a press on the heading that stays started a drag of the row under it: %+v", d)
	}
	ts.pointerAt(pointer.Release, top.Add(f32.Pt(0, 60)), false)

	// A drop on its lower half goes to the top of Swing, marked on its bottom edge.
	from := f32.Pt(centre(ts.rowOf(t, "S10")))
	ts.pointerAt(pointer.Move, from, false)
	ts.pointerAt(pointer.Press, from, true)
	ts.moveTo(from, top)
	if d := ts.watchlist.drag.drop; d.list != "Swing" || d.before != "US:S00" || !d.pinned || d.pinY != head {
		t.Errorf("over the stuck heading's lower half the drop is %+v, want the top of Swing marked at %d", d, head)
	}
	// Its upper half is the end of Main, marked on its top edge.
	up := top.Sub(f32.Pt(0, float32(head/2)))
	ts.moveTo(top, up)
	if d := ts.watchlist.drag.drop; d.list != "Main" || d.before != "" || !d.pinned || d.pinY != 0 {
		t.Errorf("over the stuck heading's upper half the drop is %+v, want the end of Main marked at 0", d)
	}
	ts.pointerAt(pointer.Release, up, false)
	if got, want := ts.listOf("Main"), []string{"US:A", "US:B", "US:C", "US:S10"}; !slices.Equal(got, want) {
		t.Errorf("Main is %q after the drop on the stuck heading's upper half, want %q", got, want)
	}
}
