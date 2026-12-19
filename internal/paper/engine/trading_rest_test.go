package engine_test

import (
	"errors"
	"strings"
	"testing"

	"tradecraft/internal/paper"
)

// The engine sets a position's exits at the price it holds, saves them, and fills nothing by it: a level the
// price has reached is refused, as is a drag of a working exit to one, which would have filled it.
func TestSetExitsAndARefusedMove(t *testing.T) {
	r := newRig(t)
	r.src.set("X", flat(t0, 100))
	if _, err := r.e.Place(paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Market, Qty: 2}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.e.SetExits("X", paper.Bracket{TakeProfit: ptr(90)}); !errors.Is(err, paper.ErrInvalid) || !strings.Contains(err.Error(), "take profit must be above") {
		t.Fatalf("a take profit under the price: %v", err)
	}
	a, err := r.e.SetExits("X", paper.Bracket{TakeProfit: ptr(110), StopLoss: ptr(95)})
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Orders) != 2 || len(a.History) != 1 || a.Positions["X"].Qty != 2 {
		t.Fatalf("after the exits: %d orders, %d fills, a position of %v", len(a.Orders), len(a.History), a.Positions["X"].Qty)
	}
	if s := r.saved(t); len(s.Orders) != 2 || len(s.Activity) == 0 || !strings.HasPrefix(s.Activity[2].Text, "Modify position for symbol X with SL 95 and TP 110") {
		t.Errorf("the file has %d orders and the log %+v", len(s.Orders), s.Activity)
	}
	var sl string
	for _, o := range a.Orders {
		if o.Type == paper.Stop {
			sl = o.ID
		}
	}
	// The stop dragged over the price: refused, the position and the order as they were.
	b, err := r.e.Modify(sl, paper.Order{Price: ptr(105)})
	if !errors.Is(err, paper.ErrInvalid) || !strings.Contains(err.Error(), "stop loss must be below") {
		t.Fatalf("a stop moved over the price: %v", err)
	}
	if b.Positions["X"].Qty != 2 || len(b.History) != 1 || len(b.Orders) != 2 {
		t.Errorf("the refused move left a position of %v, %d fills and %d orders", b.Positions["X"].Qty, len(b.History), len(b.Orders))
	}
	// Under the price it moves.
	if c, err := r.e.Modify(sl, paper.Order{Price: ptr(97)}); err != nil || len(c.History) != 1 {
		t.Errorf("a stop moved under the price: %v", err)
	}
	// Taken off again.
	if d, err := r.e.SetExits("X", paper.Bracket{}); err != nil || len(d.Orders) != 0 {
		t.Errorf("the exits taken off: %v, %d orders left", err, len(d.Orders))
	}
	if _, err := r.e.SetExits("Y", paper.Bracket{TakeProfit: ptr(1)}); err == nil {
		t.Error("exits of no position were taken")
	}
}

// A group moves in one change that is saved.
func TestMoveGroup(t *testing.T) {
	r := newRig(t)
	r.src.set("X", flat(t0, 100))
	a, err := r.e.Place(paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Limit, Price: ptr(90), Qty: 1,
		Bracket: paper.Bracket{TakeProfit: ptr(99), StopLoss: ptr(85)}})
	if err != nil {
		t.Fatal(err)
	}
	id := a.Orders[0].ID
	if _, err := r.e.MoveGroup(id, 80); err != nil {
		t.Fatal(err)
	}
	s := r.saved(t)
	tp, sl := s.BracketsOf(id)
	if *s.Orders[0].Price != 80 || *tp != 89 || *sl != 75 {
		t.Errorf("the group is at %v with %v and %v", *s.Orders[0].Price, *tp, *sl)
	}
	if _, err := r.e.MoveGroup("none", 80); !errors.Is(err, paper.ErrInvalid) {
		t.Errorf("a move of no order: %v", err)
	}
}

// A position's own stop isn't moved through the group's route, which has no check against the price: it would
// have filled at once.
func TestMoveGroupRefusesAPositionsExit(t *testing.T) {
	r := newRig(t)
	r.src.set("X", flat(t0, 100))
	if _, err := r.e.Place(paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Market, Qty: 1}); err != nil {
		t.Fatal(err)
	}
	a, err := r.e.SetExits("X", paper.Bracket{StopLoss: ptr(95)})
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.e.MoveGroup(a.Orders[0].ID, 105)
	if !errors.Is(err, paper.ErrInvalid) || b.Positions["X"].Qty != 1 || len(b.History) != 1 {
		t.Errorf("the stop moved as a group: %v, a position of %v, %d fills", err, b.Positions["X"].Qty, len(b.History))
	}
}
