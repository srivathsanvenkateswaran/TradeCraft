package main

import (
	"context"
	"image"
	"strings"
	"testing"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/httpx"
)

// The proxy in desktop.json is in place from the launch, before the server's alert checker and the shell's
// first load reach out.
func TestTheSavedProxyIsAppliedAtLaunch(t *testing.T) {
	proxy := newRecordingProxy(t)
	home := tempHome(t)
	writePrefs(t, home.DataDir, `{"desktop":{"proxy":"`+proxy.URL+`"}}`)
	d, err := launch(home, 0, slowData{}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { applyProxy("") })
	defer d.close()
	httpx.Get(context.Background(), "http://data.example.test/saved", nil)
	if seen := proxy.requests(); len(seen) != 1 || seen[0] != "GET http://data.example.test/saved" {
		t.Errorf("the proxy saw %v", seen)
	}
}

// One that isn't a URL, as a hand edit may leave, is left out and the window says so.
func TestASavedProxyThatIsNoURLIsLeftOut(t *testing.T) {
	home := tempHome(t)
	writePrefs(t, home.DataDir, `{"desktop":{"proxy":"ftp://nope"}}`)
	d, err := launch(home, 0, slowData{}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	w := kittest.New(t, image.Pt(1280, 800), 1, func(gtx layout.Context) { d.shell.Layout(gtx) })
	w.Frame()
	w.Frame()
	var said bool
	for _, x := range w.Texts() {
		if strings.Contains(x.Text, "The proxy in desktop.json isn't used") {
			said = true
		}
	}
	if !said {
		t.Error("the window didn't say that the saved proxy isn't used")
	}
}
