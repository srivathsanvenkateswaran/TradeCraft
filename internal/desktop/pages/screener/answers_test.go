package screener

import (
	"errors"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/pointer"

	"tradecraft/internal/market"
)

// What the page does with answers that come while the person clicks, that leave columns out, that fail, and
// that come a chunk at a time (the review of stage 4's PR 14).

// A row's click made in the frame in which a refresh brings the rows in another order opens the row that
// was clicked.
func TestARowClickInTheFrameOfARefreshOpensTheRowClicked(t *testing.T) {
	h := scrOpen(t, "/screener/", scrUS(), Options{}, image.Pt(1280, 800))
	h.frames(3)
	r, ok := h.inTable("AAPL")
	if !ok {
		t.Fatal("no AAPL")
	}
	x, y := float32(r.Max.X+300), float32(r.Min.Y+4)
	h.fake.mu.Lock()
	rows := slices.Clone(h.fake.rows[mktUS])
	h.fake.mu.Unlock()
	slices.Reverse(rows)
	gen := h.p.gen
	q := h.p.scr.query(0, scrChunk)
	pg, _ := h.fake.Screen(nil, q)
	pg.Rows = rows
	h.p.post(func() { h.p.answer(gen, 0, q, pg, nil) })
	h.w.Send(h.w.PointerEvent(pointer.Press, x, y, pointer.ButtonPrimary), h.w.PointerEvent(pointer.Release, x, y, 0))
	h.frames(2)
	if !slices.Equal(h.opened, []string{"US:AAPL"}) {
		t.Errorf("a click on AAPL's row opened %v", h.opened)
	}
}

// One answer from a source without market caps (Massive's, when Nasdaq didn't answer) neither drops the
// person's filter on market cap nor the column for good: the filter is always asked for, and the column is
// asked for again at the next refresh.
func TestAPartialAnswerKeepsTheFiltersAndComesBack(t *testing.T) {
	fake := scrUS()
	partial := true
	fake.answer = func(q market.ScreenQuery) (market.ScreenPage, error) {
		rows := scrFewRows()
		cols := q.Columns
		if partial {
			cols = slices.DeleteFunc(slices.Clone(cols), func(c string) bool { return c == "market_cap" || c == "sector" })
		} else {
			for _, f := range q.Filters {
				if f.Column == "market_cap" {
					rows = slices.DeleteFunc(rows, func(r market.ScreenRow) bool { return r.Values["market_cap"] < f.Value })
				}
			}
		}
		p := market.ScreenPage{Total: len(rows), Rows: rows}
		for _, c := range cols {
			p.Columns = append(p.Columns, scrColumnOf(c))
		}
		return p, nil
	}
	h := scrOpen(t, "/screener/", fake, Options{}, image.Pt(1280, 800))
	h.frames(3)
	partial = false
	s := defaultScreen(mktUS)
	s.Name = "Giants"
	s.addFilter(market.ScreenFilter{Column: "market_cap", Op: ">=", Value: 1e12})
	h.p.show(s)
	h.frames(2)
	if q := fake.last(t); !slices.ContainsFunc(q.Filters, func(f market.ScreenFilter) bool { return f.Column == "market_cap" }) {
		t.Errorf("the screen's filter on market cap wasn't asked for: %+v", q.Filters)
	}
	if _, xom := h.inTable("XOM"); xom {
		t.Error("the screen Giants (market cap ≥ 1T) lists XOM, of 460B")
	}
	h.now = h.now.Add(2 * time.Minute)
	h.frames(4)
	if q := fake.last(t); !slices.Contains(q.Columns, "market_cap") {
		t.Errorf("market_cap isn't asked for again after one answer without it: %v", q.Columns)
	}
}

// A refresh that fails leaves the rows that came at 14:32, and the line says they are as of 14:32; it is
// asked again a minute later, not at once.
func TestAFailedRefreshDoesntMoveAsOf(t *testing.T) {
	fake := scrUS()
	h := scrOpen(t, "/screener/", fake, Options{}, image.Pt(1280, 800))
	h.frames(3)
	fake.mu.Lock()
	fake.err = errors.New("Nasdaq is resting")
	fake.mu.Unlock()
	h.now = h.now.Add(5 * time.Minute)
	h.frames(3)
	if line := h.p.freshLine(); !strings.HasSuffix(line, "as of 14:32") {
		t.Errorf("rows of 14:32 are said to be %q", line)
	}
	n := len(fake.asked())
	h.now = h.now.Add(30 * time.Second)
	h.frames(3)
	if len(fake.asked()) != n {
		t.Errorf("a failed refresh was asked again %d times within the minute", len(fake.asked())-n)
	}
	h.now = h.now.Add(31 * time.Second)
	h.frames(3)
	if len(fake.asked()) == n {
		t.Error("a failed refresh wasn't asked again a minute later")
	}
}

// A minute's refresh of the rows in view doesn't keep rows of other chunks from before it: a symbol that
// moved from a chunk above the view into it isn't listed twice.
func TestARefreshDoesntRepeatASymbolAcrossChunks(t *testing.T) {
	fake := &scrFake{rows: map[string][]market.ScreenRow{mktUS: scrManyRows(300)}}
	h := scrOpen(t, "/screener/", fake, Options{}, image.Pt(1280, 800))
	h.frames(3)
	h.w.Scroll(600, float32(h.p.tableRect.Min.Y+200), 0, 41*170)
	h.frames(3)
	if !h.p.got[0] || !h.p.got[1] {
		t.Fatalf("the chunks here are %v", h.p.got)
	}
	// S0050 moves down to row 150, in the second chunk, as a sort by a value that changed moves it.
	fake.mu.Lock()
	rows := fake.rows[mktUS]
	moved := rows[50]
	rows = slices.Delete(rows, 50, 51)
	fake.rows[mktUS] = slices.Insert(rows, 150, moved)
	fake.mu.Unlock()
	h.now = h.now.Add(2 * time.Minute)
	h.frames(3)
	seen := map[string]int{}
	for i, r := range h.p.rows {
		if r.Symbol == "" {
			continue
		}
		if at, ok := seen[r.Symbol]; ok {
			t.Errorf("%s is row %d and row %d", r.Symbol, at, i)
		}
		seen[r.Symbol] = i
	}
}
