package kit

import (
	"fmt"
	"image"
	"testing"
	"time"
)

// A toast with a title, a note and a close button shows all three, and a press on its × takes it away. One
// that stays is there until then, whatever the time.
func TestAToastWithATitleStaysUntilClosed(t *testing.T) {
	h := &Host{}
	w := hostWindow(t, 1, h, nil)
	h.ToastWith(ToastOptions{ID: "a", Title: "BTC at 100", Text: "BTCUSDT Crossing 100", Note: "12:00:05", Kind: Alert, Close: true, Stay: true})
	w.Frame()
	title, ok1 := w.Find("BTC at 100")
	text, ok2 := w.Find("BTCUSDT Crossing 100")
	note, ok3 := w.Find("12:00:05")
	if !ok1 || !ok2 || !ok3 || title.Min.Y >= text.Min.Y || text.Min.Y >= note.Min.Y {
		t.Fatalf("the toast shows the title at %v, the text at %v and the note at %v", title, text, note)
	}
	w.Advance(time.Hour)
	if _, ok := w.Find("BTC at 100"); !ok {
		t.Fatal("a toast that stays went by itself")
	}
	// A press on the card is reported, with its id, and leaves it.
	w.Click(float32(text.Min.X+2), float32(text.Min.Y+2))
	w.Frame()
	if id, ok := h.ToastClicked(); !ok || id != "a" {
		t.Errorf("a press on the card reported %q, %v", id, ok)
	}
	if _, ok := h.ToastClicked(); ok {
		t.Error("one press was reported twice")
	}
	x, ok := w.FindButton("Close")
	if !ok {
		t.Fatal("the toast has no close button")
	}
	w.Click(float32(x.Min.X+x.Dx()/2), float32(x.Min.Y+x.Dy()/2))
	w.Frame()
	w.Frame()
	if _, ok := w.Find("BTC at 100"); ok {
		t.Error("the toast is there after its × was pressed")
	}
	if _, ok := h.ToastClicked(); ok {
		t.Error("the press on the × was reported as one on the card")
	}
}

// Of a group at most Most show: the newest. The others go, and a line counts them until the group is empty.
func TestToastsOfAGroupShowAtMost(t *testing.T) {
	h := &Host{}
	w := hostWindow(t, 1, h, nil)
	w.Resize(image.Pt(400, 600)) // room for six toasts and the count
	more := func(n int) string { return fmt.Sprintf("+%d more", n) }
	for i := 0; i < 50; i++ {
		h.ToastWith(ToastOptions{Text: fmt.Sprintf("alert %d", i), Kind: Alert, Group: "alerts", Most: 5, More: more, For: 10 * time.Second})
	}
	h.Toast("Added RSI", Info) // not of the group
	w.Frame()
	shown := 0
	for i := 0; i < 50; i++ {
		if _, ok := w.Find(fmt.Sprintf("alert %d", i)); ok {
			shown++
			if i < 45 {
				t.Errorf("alert %d shows, an older one of fifty", i)
			}
		}
	}
	if _, ok := w.Find("+45 more"); shown != 5 || !ok {
		t.Fatalf("%d of the group show, and the count: %v", shown, ok)
	}
	if _, ok := w.Find("Added RSI"); !ok {
		t.Error("a toast of no group doesn't show beside them")
	}
	w.Advance(10 * time.Second)
	if _, ok := w.Find("+45 more"); ok {
		t.Error("the count is there after the group's toasts went")
	}
	// The next of the group starts a new count.
	h.ToastWith(ToastOptions{Text: "later", Group: "alerts", Most: 5, More: more})
	w.Frame()
	if _, ok := w.Find("+45 more"); ok {
		t.Error("an old count came back")
	}
}

// A toast with an action has a button under its text: a press on it is reported with the toast's id, apart
// from a press on the card, and takes the toast away.
func TestAToastsButtonIsReported(t *testing.T) {
	h := &Host{}
	w := hostWindow(t, 1, h, nil)
	h.ToastWith(ToastOptions{ID: "update", Text: "TradeCraft 0.2.0 is available.", Action: "Download", Close: true, Stay: true})
	w.Frame()
	text, ok := w.Find("TradeCraft 0.2.0 is available.")
	if !ok {
		t.Fatal("the toast's text isn't shown")
	}
	b, ok := w.FindButton("Download")
	if !ok || b.Min.Y < text.Max.Y {
		t.Fatalf("the button is at %v (%v), the text at %v", b, ok, text)
	}
	if _, ok := w.FindButton("Close"); !ok {
		t.Error("the toast has no close button")
	}
	w.Click(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2))
	w.Frame()
	w.Frame()
	if id, ok := h.ToastAction(); !ok || id != "update" {
		t.Errorf("the button's press reported %q, %v", id, ok)
	}
	if _, ok := h.ToastAction(); ok {
		t.Error("one press was reported twice")
	}
	if id, ok := h.ToastClicked(); ok {
		t.Errorf("the button's press was reported as one on the card: %q", id)
	}
	if _, ok := w.Find("TradeCraft 0.2.0 is available."); ok {
		t.Error("the toast stayed after its button was pressed")
	}
}
