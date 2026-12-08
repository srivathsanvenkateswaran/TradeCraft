package shell

import (
	"image"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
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

func TestDragToAnotherList(t *testing.T) {
	ts := watchShell(t, fourLists, 1)
	ts.pickList(t, wlAllLists)
	head, ok := findIn(ts.w, ts.rowsRect(), "SWING")
	if !ok {
		t.Fatalf("All lists has no heading SWING: %q", ts.tickers())
	}
	to := f32.Pt(float32(head.Min.X+5), float32(head.Min.Y+head.Dy()/2))
	ts.startDrag(t, "B", to)
	ts.pointerAt(pointer.Release, to, false)
	if got, want := ts.listOf("Main"), []string{"US:A", "US:C", "US:D"}; !slices.Equal(got, want) {
		t.Errorf("Main is %q after B went to Swing, want %q", got, want)
	}
	if got, want := ts.listOf("Swing"), []string{"US:NVDA", "US:E", "US:B"}; !slices.Equal(got, want) {
		t.Errorf("Swing is %q after B was dropped on its heading, want it at the end: %q", got, want)
	}

	// A symbol the list has already isn't there twice: it moves to the end.
	ts2 := watchShell(t, `{"panes":[{"symbol":"US:SPY","tf":"1D"}],"watchlists":{"Main":["US:A","US:NVDA"],"Swing":["US:NVDA","US:E"]},"activeWatchlist":"Main","watchlistShowAll":true}`, 1)
	head, _ = findIn(ts2.w, ts2.rowsRect(), "SWING")
	to = f32.Pt(float32(head.Min.X+5), float32(head.Min.Y+head.Dy()/2))
	ts2.startDrag(t, "NVDA", to) // the first NVDA is Main's
	ts2.pointerAt(pointer.Release, to, false)
	if got, want := ts2.listOf("Main"), []string{"US:A"}; !slices.Equal(got, want) {
		t.Errorf("Main is %q, want %q", got, want)
	}
	if got, want := ts2.listOf("Swing"), []string{"US:E", "US:NVDA"}; !slices.Equal(got, want) {
		t.Errorf("Swing is %q, want NVDA once, at the end: %q", got, want)
	}

	// Onto a row of the other list, and onto the line of an empty list.
	ts3 := watchShell(t, `{"panes":[{"symbol":"US:SPY","tf":"1D"}],"watchlists":{"Main":["US:A","US:B"],"Swing":["US:E"],"Empty":[]},"activeWatchlist":"Main","watchlistShowAll":true}`, 1)
	to = upper(ts3.rowOf(t, "E"))
	ts3.startDrag(t, "A", to)
	ts3.pointerAt(pointer.Release, to, false)
	if got, want := ts3.listOf("Swing"), []string{"US:A", "US:E"}; !slices.Equal(got, want) {
		t.Errorf("Swing is %q after A was dropped on E's upper half, want %q", got, want)
	}
	line, ok := findIn(ts3.w, ts3.rowsRect(), wlEmptySection)
	if !ok {
		t.Fatal("the empty list has no line")
	}
	to = f32.Pt(float32(line.Min.X), float32(line.Min.Y+line.Dy()/2))
	ts3.startDrag(t, "B", to)
	ts3.pointerAt(pointer.Release, to, false)
	if got := ts3.listOf("Empty"); !slices.Equal(got, []string{"US:B"}) || len(ts3.listOf("Main")) != 0 {
		t.Errorf("after B was dropped on the empty list's line it has %q and Main %q", got, ts3.listOf("Main"))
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
