package main

import (
	"errors"
	"image"
	"testing"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/instance"
)

// heldBy is what a launch finds on a folder that a headless server with the page writes, at url.
func heldBy(url string) *instance.Held {
	return &instance.Held{Info: instance.Info{URL: url, App: true}, Known: true, Locked: true}
}

// openRunning lays the window out at its size, 1×.
func openRunning(t *testing.T, held *instance.Held, headless bool) (w *kittest.Window, opened *[]string, done *bool) {
	t.Helper()
	opened, done = new([]string), new(bool)
	v := newRunning(held, headless, func(url string) { *opened = append(*opened, url) })
	w = kittest.New(t, image.Pt(runningW, runningH), 1, func(gtx layout.Context) {
		if v.Layout(gtx) {
			*done = true
		}
	})
	return w, opened, done
}

func click(t *testing.T, w *kittest.Window, button string) {
	t.Helper()
	r, ok := w.FindButton(button)
	if !ok {
		t.Fatalf("no %s button", button)
	}
	c := r.Min.Add(r.Max).Div(2)
	w.Click(float32(c.X), float32(c.Y))
}

func TestRunningWindowOpensTheServersPage(t *testing.T) {
	w, opened, done := openRunning(t, heldBy("http://127.0.0.1:3790"), true)
	for _, s := range []string{runningText, "http://localhost:3790/app"} {
		r, ok := w.Find(s)
		if !ok {
			t.Fatalf("%q isn't shown: %v", s, w.Texts())
		}
		if !r.In(image.Rect(0, 0, runningW, runningH)) {
			t.Errorf("%q is at %v, outside the window", s, r)
		}
	}
	quit, _ := w.FindButton("Quit")
	open, _ := w.FindButton("Open in browser")
	if quit.Max.X > open.Min.X || open.Max.X > runningW-runningPad+1 || open.Max.Y > runningH-runningPad+1 {
		t.Errorf("buttons Quit %v and Open in browser %v, want them in that order at the bottom right", quit, open)
	}
	if *done {
		t.Fatal("done before a click")
	}
	click(t, w, "Open in browser")
	if len(*opened) != 1 || (*opened)[0] != "http://localhost:3790/app" || !*done {
		t.Errorf("Open in browser opened %v and the window is done: %v", *opened, *done)
	}
}

// A writer from before the lock, or one built without the page's program, has no App in its record: the
// window opens its base, where / is the classic page, as /app may not be there.
func TestRunningWindowOpensTheBaseWithoutThePage(t *testing.T) {
	held := &instance.Held{Info: instance.Info{URL: "http://127.0.0.1:3790"}, Known: true}
	w, opened, _ := openRunning(t, held, false)
	click(t, w, "Open in browser")
	if len(*opened) != 1 || (*opened)[0] != "http://localhost:3790" {
		t.Errorf("Open in browser opened %v", *opened)
	}
}

func TestRunningWindowQuits(t *testing.T) {
	w, opened, done := openRunning(t, heldBy("http://127.0.0.1:3790"), true)
	click(t, w, "Quit")
	if !*done || len(*opened) != 0 {
		t.Errorf("Quit: done %v, opened %v", *done, *opened)
	}
}

// When the folder's writer can't be named, the window says what Acquire found and offers no page.
func TestRunningWindowWithoutARecord(t *testing.T) {
	dir := t.TempDir()
	holder, err := instance.Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Release()
	_, err = instance.TryAcquire(dir)
	var held *instance.Held
	if !errors.As(err, &held) || held.Known {
		t.Fatalf("TryAcquire: %v", err)
	}
	w, _, _ := openRunning(t, held, false)
	if _, ok := w.FindButton("Open in browser"); ok {
		t.Error("Open in browser without a URL")
	}
	if _, ok := w.FindButton("Quit"); !ok {
		t.Error("no Quit")
	}
	want := "Another TradeCraft process is using " + dir + "."
	if _, ok := w.Find(want); !ok {
		t.Errorf("%q isn't shown: %v", want, w.Texts())
	}
}

// A writer whose record is there but that didn't answer the raise isn't called a server: the window says what
// Acquire found, and the page can still be opened.
func TestRunningWindowWithAWriterThatDidntAnswer(t *testing.T) {
	held := heldBy("http://127.0.0.1:3790")
	w, opened, done := openRunning(t, held, false)
	if _, ok := w.Find(runningText); ok {
		t.Error("it says the writer is a server")
	}
	want := sentence(held.Error())
	if _, ok := w.Find(want); !ok {
		t.Errorf("%q isn't shown: %v", want, w.Texts())
	}
	click(t, w, "Open in browser")
	if len(*opened) != 1 || (*opened)[0] != "http://localhost:3790/app" || !*done {
		t.Errorf("Open in browser opened %v and the window is done: %v", *opened, *done)
	}
}
