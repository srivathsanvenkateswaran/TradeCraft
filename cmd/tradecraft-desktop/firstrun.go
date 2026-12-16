package main

import (
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/x/explorer"

	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/importhome"
	"tradecraft/internal/instance"
	"tradecraft/internal/keys"
	"tradecraft/internal/paths"
	"tradecraft/internal/providers"
)

// wantFirstRun is whether the first run's screen shows: for an installed home whose data folder has no
// state.json, and not when QT_DATA_DIR names the folder.
func wantFirstRun(h paths.Home) bool {
	if h.Kind != paths.Installed || h.DataDirFromEnv {
		return false
	}
	_, err := os.Stat(filepath.Join(h.DataDir, "state.json"))
	return errors.Is(err, os.ErrNotExist)
}

// firstRunHooks is the screen's hooks for home: pick shows the folder dialog, wake asks for a frame.
func firstRunHooks(home paths.Home, pick func() (string, error), wake func()) shell.FirstRunHooks {
	return shell.FirstRunHooks{
		Pick: pick,
		Wake: wake,
		Import: func(folder string) (shell.FirstRunImport, error) {
			root, err := importhome.Source(folder)
			if err != nil {
				return shell.FirstRunImport{}, err
			}
			// The new folder's keys, as the app opens them, waiting for a user whom the keychain asks.
			open := func(h paths.Home) (*keys.Keys, error) {
				return keys.Open(keys.Options{DataDir: h.DataDir, ID: instance.DirID(h.DataDir), Patient: true})
			}
			r, err := importhome.Import(root, home, time.Now(), open)
			if err != nil {
				return shell.FirstRunImport{}, err
			}
			return shell.FirstRunImport{From: r.From, KeysToEnter: keyNames(r.KeysToEnter), KeysKept: keyNames(r.KeysKept),
				KeysUnread: r.KeysUnread != nil}, nil
		},
		// What an import that stopped in the middle of a file left; its other files are the app's to read.
		Fresh: func() { importhome.RemoveTemp(home) },
	}
}

// keyNames is the providers' names as Settings › Data shows them.
func keyNames(ids []string) []string {
	var out []string
	for _, id := range ids {
		name := id
		switch p := providers.Lookup(id); {
		case id == proxyKey:
			name = "The proxy's password"
		case p != nil:
			if n := providers.Declared(p).Name; n != "" {
				name = n
			}
		}
		out = append(out, name)
	}
	return out
}

// firstRun is the first run's screen while it shows, for a quit to wait for its import (exitAfterImport).
var firstRun atomic.Pointer[shell.FirstRun]

// exitAfterImport ends the process once an import under way has ended, so that a quit during one doesn't leave
// half a folder behind. Not on the main thread: it waits.
func exitAfterImport(code int) {
	if f := firstRun.Load(); f != nil {
		f.WaitCopy()
	}
	os.Exit(code)
}

// runFirstRun shows the screen in a window of its own until it is answered, and says whether it was: false when
// the window was closed first, with no import that ended. It runs on a goroutine of its own, after app.Main has
// started.
func runFirstRun(home paths.Home, writer *instance.Writer) bool {
	w := new(app.Window)
	w.Option(app.Title("TradeCraft"),
		app.Size(unit.Dp(shell.FirstRunWidth), unit.Dp(shell.FirstRunHeight)),
		app.MinSize(unit.Dp(shell.FirstRunWidth), unit.Dp(shell.FirstRunHeight)),
		app.MaxSize(unit.Dp(shell.FirstRunWidth), unit.Dp(shell.FirstRunHeight)))
	ex := explorer.NewExplorer(w)
	// The dark theme, the app's first theme before a state has one.
	th := kit.NewTheme(theme.Dark, text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection())))
	screen := shell.NewFirstRun(th, firstRunHooks(home, ex.ChooseFolder, w.Invalidate))
	firstRun.Store(screen)
	defer firstRun.Store(nil)
	var ops op.Ops
	answered := false
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			// Closed while an import copies: the copy ends first, and an import that ended opens the app,
			// rather than leaving half a folder behind for "Start fresh" to open.
			return answered || screen.Wait()
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			if !answered && screen.Layout(gtx) {
				answered = true
				w.Perform(system.ActionClose)
			}
			e.Frame(gtx.Ops)
		default:
			ex.ListenEvents(e)
		}
	}
}
