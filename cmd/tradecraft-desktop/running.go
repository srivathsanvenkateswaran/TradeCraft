package main

import (
	"fmt"
	"image"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/instance"
	"tradecraft/internal/server"
)

// The "already running" window, in dp. TradingView has no such window; its padding and the gap between its
// buttons are the kit's dialog's.
const (
	runningW, runningH = 420, 180
	runningPad         = 20
	runningGap         = 8
)

// runningText is what the window says about a folder that a headless server writes.
const runningText = "TradeCraft is already running as a server on this data folder."

// runRunning shows the window for a data folder that another process writes and that has no window to bring
// forward: a headless tradecraft server (headless), or a process that didn't answer. It never starts a second
// writer. It ends the process with status 1, as the server does when it finds the folder taken.
func runRunning(held *instance.Held, headless bool) {
	fmt.Fprintln(os.Stderr, held)
	go func() {
		w := new(app.Window)
		size := []app.Option{
			app.Title("TradeCraft"),
			app.Size(unit.Dp(runningW), unit.Dp(runningH)),
			app.MinSize(unit.Dp(runningW), unit.Dp(runningH)),
			app.MaxSize(unit.Dp(runningW), unit.Dp(runningH)),
		}
		w.Option(size...)
		v := newRunning(held, headless, server.OpenBrowser)
		var ops op.Ops
		for {
			switch e := w.Event().(type) {
			case app.DestroyEvent:
				os.Exit(1)
			case app.FrameEvent:
				gtx := app.NewContext(&ops, e)
				if v.Layout(gtx) {
					w.Perform(system.ActionClose)
				}
				e.Frame(gtx.Ops)
			}
		}
	}()
	app.Main()
}

// running is the window's content.
type running struct {
	th      *kit.Theme
	text    string
	url     string // the page of the folder's writer, "" when it isn't known
	openURL func(string)

	open, quit kit.Button
}

// newRunning is the window for held. headless is whether the writer said it has no window (single.ErrHeadless).
// openURL opens a page in the browser.
func newRunning(held *instance.Held, headless bool, openURL func(string)) *running {
	shaper := text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection()))
	r := &running{th: kit.NewTheme(theme.Dark, shaper), openURL: openURL}
	r.open = kit.Button{Kind: kit.Primary, Size: kit.Compact, Label: "Open in browser"}
	r.quit = kit.Button{Kind: kit.Plain, Size: kit.Compact, Label: "Quit"}
	if headless {
		r.text, r.url = runningText, held.Info.AppURL()
	} else {
		// A process that hasn't said where it is or didn't answer, or a TradeCraft from before the lock:
		// Held's own words, which name the URL when there is one.
		r.text = sentence(held.Error())
		switch {
		case held.Known && held.Locked:
			r.url = held.Info.AppURL()
		case held.Known: // a TradeCraft from before the lock may have no /app
			r.url = held.Info.PageURL()
		}
	}
	return r
}

// Layout draws the window and says whether it is done: Quit, or Open in browser, which opens the page first.
func (r *running) Layout(gtx layout.Context) (done bool) {
	if r.url != "" && r.open.Clicked(gtx) {
		r.openURL(r.url)
		done = true
	}
	if r.quit.Clicked(gtx) {
		done = true
	}
	size := gtx.Constraints.Max
	kit.Fill(gtx, image.Rectangle{Max: size}, 0, r.th.Bg)
	pad, gap := gtx.Dp(runningPad), gtx.Dp(runningGap)
	inner := image.Rect(pad, pad, size.X-pad, size.Y-pad)
	if inner.Dx() <= 0 || inner.Dy() <= 0 {
		return done
	}

	at := func(p image.Point, w func(gtx layout.Context) layout.Dimensions) layout.Dimensions {
		defer op.Offset(p).Push(gtx.Ops).Pop()
		g := gtx
		g.Constraints = layout.Constraints{Max: inner.Size()}
		return w(g)
	}
	msg := at(inner.Min, func(gtx layout.Context) layout.Dimensions {
		return r.th.Wrapped(gtx, r.text, kit.Title, r.th.Text)
	})
	if r.url != "" {
		at(inner.Min.Add(image.Pt(0, msg.Size.Y+gap)), func(gtx layout.Context) layout.Dimensions {
			return r.th.Label(gtx, r.url, kit.Body, r.th.Muted)
		})
	}

	// The buttons at the bottom right, Quit and then the main one, as a dialog's Cancel and Ok.
	buttons := []*kit.Button{&r.quit}
	if r.url != "" {
		buttons = append(buttons, &r.open)
	}
	widths := make([]int, len(buttons))
	height := 0
	for i, b := range buttons {
		// Measured into a macro that is thrown away, to place the row from the right.
		m := op.Record(gtx.Ops)
		d := at(image.Point{}, func(gtx layout.Context) layout.Dimensions { return b.Layout(gtx, r.th) })
		m.Stop()
		widths[i], height = d.Size.X, max(height, d.Size.Y)
	}
	x := inner.Max.X
	for _, wd := range widths {
		x -= wd
	}
	x -= gap * (len(buttons) - 1)
	for i, b := range buttons {
		at(image.Pt(x, inner.Max.Y-height), func(gtx layout.Context) layout.Dimensions { return b.Layout(gtx, r.th) })
		x += widths[i] + gap
	}
	return done
}

// sentence is s with a capital letter and a full stop.
func sentence(s string) string {
	s = strings.TrimSpace(s)
	if c, n := utf8.DecodeRuneInString(s); n > 0 {
		s = string(unicode.ToUpper(c)) + s[n:]
	}
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}
