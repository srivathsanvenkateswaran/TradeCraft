//go:build js && wasm

// Command tradecraft-web is TradeCraft's page for a browser: the desktop app's shell, compiled for
// GOOS=js GOARCH=wasm and drawn by Gio into the page's canvas.
//
// Until stage 1c it is a stub that CI links, so that nothing native gets into the shell: its data, its
// state and its preferences are in stub.go, and every load fails with "The web version isn't connected
// yet." Stage 1c replaces them with the server's HTTP API, internal/state/remote and localStorage.
//
//	GOOS=js GOARCH=wasm go build -o app.wasm ./cmd/tradecraft-web
package main

import (
	"gioui.org/app"
	"gioui.org/op"

	"tradecraft/internal/desktop/shell"
)

func main() {
	go func() {
		w := new(app.Window)
		sh := newShell(w.Invalidate)
		w.Option(app.Title("TradeCraft"))
		var ops op.Ops
		for {
			switch e := w.Event().(type) {
			case app.DestroyEvent:
				sh.Close()
				return
			case app.FrameEvent:
				gtx := app.NewContext(&ops, e)
				sh.Layout(gtx)
				e.Frame(gtx.Ops)
			}
		}
	}()
	app.Main()
}

// newShell is the page's shell on the stubs. wake is the window's Invalidate.
func newShell(wake func()) *shell.Shell {
	return shell.New(shell.Config{
		State: newStubState(), Data: stubData{}, Prefs: noPrefs{},
		Web: true, Wake: wake,
	})
}
