package main

import (
	"bytes"
	"image"
	"log"
	"os"
	"strings"
	"testing"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit/kittest"
)

// A saved proxy that can't be used is named in the log and in the toast without its user and password, also
// when it isn't a URL at all.
func TestASavedProxyIsNeverLoggedWithItsPassword(t *testing.T) {
	for _, raw := range []string{"socks5://me:secret@host.example:99999", "ftp://me:secret@host.example", "me:secret@host.example:1080", "secret@@@"} {
		var logged bytes.Buffer
		log.SetOutput(&logged)
		home := tempHome(t)
		writePrefs(t, home.DataDir, `{"desktop":{"proxy":"`+raw+`"}}`)
		d, err := launch(home, 0, slowData{}, func() {})
		log.SetOutput(os.Stderr)
		if err != nil {
			t.Fatal(err)
		}
		w := kittest.New(t, image.Pt(1280, 800), 1, func(gtx layout.Context) { d.shell.Layout(gtx) })
		w.Frame()
		w.Frame()
		out := logged.String()
		for _, x := range w.Texts() {
			out += "\n" + x.Text
		}
		d.close()
		if strings.Contains(out, "secret") || strings.Contains(out, "me:") {
			t.Errorf("%q: the log or the window shows the credentials:\n%s", raw, out)
		}
		if !strings.Contains(logged.String(), "isn't used") {
			t.Errorf("%q: nothing was logged: %q", raw, logged.String())
		}
	}
}
