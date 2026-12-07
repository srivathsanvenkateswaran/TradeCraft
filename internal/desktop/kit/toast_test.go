package kit

import (
	"image"
	"strings"
	"testing"
	"time"
)

func TestToastExpires(t *testing.T) {
	h := &Host{}
	w := hostWindow(t, 1, h, nil)
	asleep(t, w, "without a toast")
	h.Toast("Added RSI", Info)
	w.Frame()
	if _, ok := w.Find("Added RSI"); !ok {
		t.Fatal("no toast")
	}
	after(t, w, 3500*time.Millisecond, "with a toast")
	frames := w.Frames()
	w.Advance(3499 * time.Millisecond)
	if _, ok := w.Find("Added RSI"); !ok || w.Frames() != frames {
		t.Errorf("before its time is over: shown %v, %d frames", ok, w.Frames()-frames)
	}
	w.Advance(time.Millisecond)
	if _, ok := w.Find("Added RSI"); ok {
		t.Error("the toast is there after 3.5 s")
	}
	if got := w.Frames() - frames; got != 1 {
		t.Errorf("%d frames for a toast to go, want 1", got)
	}
	asleep(t, w, "after the toast has gone")
	if len(h.toasts) != 0 {
		t.Errorf("the host keeps %d toasts", len(h.toasts))
	}

	// Each goes at its own time.
	h.ToastFor("Couldn't save", Failure, 10*time.Second)
	w.Frame()
	w.Advance(2 * time.Second)
	h.Toast("Click the bar to anchor it to.", Info)
	w.Frame()
	after(t, w, 3500*time.Millisecond, "with two toasts")
	w.Advance(3500 * time.Millisecond)
	_, long := w.Find("Couldn't save")
	_, short := w.Find("Click the bar to anchor it to.")
	if !long || short {
		t.Errorf("after 5.5 s: the one for 10 s %v, the one for 3.5 s %v", long, short)
	}
	after(t, w, 4500*time.Millisecond, "with the longer toast left")
	w.Advance(4500 * time.Millisecond)
	if _, ok := w.Find("Couldn't save"); ok {
		t.Error("the toast for 10 s is there after 10 s")
	}
	asleep(t, w, "after both have gone")
}

func TestToastsStack(t *testing.T) {
	for _, scale := range []int{1, 2} {
		h := &Host{}
		w := hostWindow(t, float32(scale), h, nil)
		h.Toast("One", Info)
		h.Toast("Two", Failure)
		w.Frame()
		w.Advance(time.Second)
		h.Toast("Three", Alert)
		w.Frame()
		if len(h.toasts) != 3 {
			t.Fatalf("%d toasts", len(h.toasts))
		}
		one, two, three := h.toasts[0].rect, h.toasts[1].rect, h.toasts[2].rect
		if three.Max != image.Pt(400-14*scale, 300-14*scale) {
			t.Errorf("at %d× the newest is at %v, want 14 dp from the corner", scale, three)
		}
		if two.Max.Y != three.Min.Y-8*scale || one.Max.Y != two.Min.Y-8*scale || one.Max.X != three.Max.X || two.Max.X != three.Max.X {
			t.Errorf("at %d× the toasts are at %v, %v and %v, want 8 dp apart with their right edges in line", scale, one, two, three)
		}
		// 10 dp above and below a line of 13 sp, and the lines around it.
		if want := 2*scale + 20*scale + 18*scale; three.Dy() != want {
			t.Errorf("at %d× a toast is %d px high, want %d", scale, three.Dy(), want)
		}
		text, ok := w.Find("Three")
		if !ok || text.Min != three.Min.Add(image.Pt(15*scale, 11*scale)) || text.Max.X != three.Max.X-13*scale {
			t.Errorf("at %d× the text is at %v in the toast at %v", scale, text, three)
		}
		// The older ones go first, and the others move down.
		w.Advance(2600 * time.Millisecond)
		if len(h.toasts) != 1 || h.toasts[0].rect != three {
			t.Errorf("at %d×, after the first two have gone: %+v", scale, h.toasts)
		}
	}
}

// A long text is on several lines, in a toast of 360 dp at most.
func TestLongToastWraps(t *testing.T) {
	h := &Host{}
	w := hostWindow(t, 1, h, nil)
	long := "Couldn't save: " + strings.Repeat("the folder is read-only and ", 4) + "nothing was written."
	h.Toast(long, Failure)
	w.Frame()
	r := h.toasts[0].rect
	if r.Dx() > 360 || r.Dx() < 300 || r.Dy() < 2+20+3*18 || r.Min.Y < 0 {
		t.Errorf("a long toast is at %v", r)
	}
	// In a narrow window it keeps its distance from both sides.
	w.Resize(image.Pt(200, 300))
	if r := h.toasts[0].rect; r.Min.X < 14 || r.Max.X != 200-14 {
		t.Errorf("in a window of 200 px the toast is at %v", r)
	}
	// Toasts that have no room wait for the ones below them to go.
	for range 12 {
		h.Toast(long, Info)
	}
	w.Frame()
	for i, toast := range h.toasts {
		if toast.rect.Min.Y < 0 {
			t.Errorf("toast %d is at %v, above the window", i, toast.rect)
		}
	}
	if !h.toasts[0].rect.Empty() || h.toasts[len(h.toasts)-1].rect.Empty() {
		t.Error("with too many toasts, the oldest is drawn or the newest isn't")
	}
}

// Toasts let the pointer through to what is under them.
func TestToastsTakeNoPresses(t *testing.T) {
	h := &Host{}
	var clicks int
	b := &Button{Label: "Apply"}
	w := row(t, 1, h, nil, b)
	h.Toast("A toast over the whole window "+strings.Repeat("and more ", 30), Info)
	w.Frame()
	if !image.Pt(60, 20).In(h.toasts[0].rect) {
		t.Fatalf("the toast at %v isn't over the button", h.toasts[0].rect)
	}
	w.Click(60, 20)
	for range b.clicks {
		clicks++
	}
	if clicks != 1 {
		t.Errorf("%d clicks reached the button under a toast", clicks)
	}
}

// A toast that has no room over the newer ones waits, and so do the older ones, also a short one that
// would fit: they never show out of order.
func TestToastsThatDontFitWaitInOrder(t *testing.T) {
	h := &Host{}
	w := hostWindow(t, 1, h, nil)
	h.Toast("Oldest", Info)
	h.Toast(strings.Repeat("A long one that fills most of the window. ", 30), Failure)
	h.Toast("Newest", Info)
	w.Frame()
	if len(h.toasts) != 3 || h.toasts[2].rect.Empty() {
		t.Fatalf("the toasts: %d, the newest at %v", len(h.toasts), h.toasts[2].rect)
	}
	if !h.toasts[1].rect.Empty() || !h.toasts[0].rect.Empty() {
		t.Errorf("the long one is at %v and the oldest at %v, want neither shown", h.toasts[1].rect, h.toasts[0].rect)
	}
	if _, ok := w.Find("Oldest"); ok {
		t.Error("the oldest toast is drawn above a newer one that has no room")
	}
}
