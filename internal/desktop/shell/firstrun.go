package shell

import (
	"image"
	"image/color"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kit"
)

// The first run of an installed copy: a small window of its own, before the app opens its folder, that offers
// to import an earlier TradeCraft folder (internal/importhome) or to start fresh. The desktop shows it only
// for an installed home without a state.json (cmd/tradecraft-desktop). TradingView Desktop has no such
// screen: its sizes, words and look are TradeCraft's own (P).

// The window and its parts, in dp (P).
const (
	FirstRunWidth, FirstRunHeight = 480, 360

	firstRunPad    = 32 // around everything
	firstRunLogo   = 64
	firstRunGapS   = 8
	firstRunGapM   = 16
	firstRunGapL   = 24
	firstRunButton = 8 // between the buttons
)

// The screen's words.
const (
	firstRunTitle    = "Welcome to TradeCraft"
	firstRunText     = "Bring the layouts, watchlists, alerts, custom indicators and keys of an earlier TradeCraft folder into this one, or start with nothing. The earlier folder isn't changed."
	firstRunImport   = "Import from an earlier TradeCraft folder…"
	firstRunFresh    = "Start fresh"
	firstRunBusy     = "Importing…"
	firstRunDone     = "Imported"
	firstRunKeysText = "These keys couldn't be read from the earlier folder. Enter them again in Settings › Data:"
	firstRunNoKeys   = "The earlier folder's keys couldn't be read, so none of them came along. Enter them again in Settings › Data."
	firstRunKeptText = "This TradeCraft has its own key for these already, so the earlier folder's wasn't brought:"
)

// FirstRunHooks is what the screen asks the desktop for. Pick and Import wait, and are called on a goroutine
// of the screen's own.
type FirstRunHooks struct {
	// Pick shows the system's dialog for a folder and gives the one chosen, or an error when none was.
	Pick func() (string, error)
	// Import brings the folder in. Its error is said on the screen as it is.
	Import func(folder string) (FirstRunImport, error)
	// Wake asks the window for a frame, from any goroutine.
	Wake func()
	// Fresh is called once when Start fresh is pressed, before the screen is done: it tidies what an import
	// that stopped part way left. Nil does nothing.
	Fresh func()
}

// FirstRunImport is what an import did: where from, the names of the providers whose keys are to be entered
// again, the names of those whose key this TradeCraft had already and kept (so the earlier folder's wasn't
// brought), and whether the earlier folder's keys couldn't be read at all.
type FirstRunImport struct {
	From        string
	KeysToEnter []string
	KeysKept    []string
	KeysUnread  bool
}

// FirstRun is the screen. Lay it out in every frame of its window until Layout says it is done.
type FirstRun struct {
	th    *kit.Theme
	hooks FirstRunHooks

	importB, fresh, cont kit.Button

	mu       sync.Mutex
	busy     bool
	answered bool // the goroutine has an answer that the next frame takes
	result   FirstRunImport
	err      error
	picked   bool          // a folder was chosen
	copying  chan struct{} // closed when the import under way ends; nil before one starts
	closing  bool          // the window or the app is going: no import starts from here on

	problem  string
	imported bool
	keysPage bool     // the keys to enter again are shown, with Continue
	toEnter  []string // the providers on it
	kept     []string // the providers whose own key this TradeCraft kept
	noKeys   bool     // none of the earlier folder's keys could be read
	done     bool
}

// NewFirstRun makes the screen.
func NewFirstRun(th *kit.Theme, h FirstRunHooks) *FirstRun {
	f := &FirstRun{th: th, hooks: h}
	f.importB = kit.Button{Kind: kit.Primary, Label: firstRunImport}
	f.fresh = kit.Button{Label: firstRunFresh}
	f.cont = kit.Button{Kind: kit.Primary, Label: "Continue"}
	return f
}

// Imported is whether the earlier folder was brought in: the app then opens what was copied.
func (f *FirstRun) Imported() bool { return f.imported }

// WaitCopy waits for an import that is copying, and has no import start after it: the window was closed or the
// app is quitting, and the process may end once it returns without leaving half a folder. From any goroutine.
func (f *FirstRun) WaitCopy() {
	f.mu.Lock()
	f.closing = true
	ch := f.copying
	f.mu.Unlock()
	if ch != nil {
		<-ch
	}
}

// Wait is WaitCopy for the window's goroutine once the window has gone, and says whether the earlier folder was
// imported: the app then opens it, as after the screen's own answer.
func (f *FirstRun) Wait() bool {
	f.WaitCopy()
	f.take()
	return f.imported
}

// firstRunSentence is an error as the screen says it: starting with a capital, ending with a full stop.
func firstRunSentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	r, n := utf8.DecodeRuneInString(s)
	s = string(unicode.ToUpper(r)) + s[n:]
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}

// start asks for a folder and imports it, on a goroutine.
func (f *FirstRun) start() {
	f.busy, f.problem = true, ""
	go func() {
		var res FirstRunImport
		dir, err := f.hooks.Pick()
		picked := err == nil && dir != ""
		var copying chan struct{}
		if picked {
			f.mu.Lock()
			if f.closing { // closed while the folder's dialog showed: nothing is imported
				f.mu.Unlock()
				return
			}
			copying = make(chan struct{})
			f.copying = copying
			f.mu.Unlock()
			res, err = f.hooks.Import(dir)
		}
		f.mu.Lock()
		f.answered, f.result, f.err, f.picked = true, res, err, picked
		f.mu.Unlock()
		if copying != nil {
			close(copying)
		}
		if f.hooks.Wake != nil {
			f.hooks.Wake()
		}
	}()
}

// take is the goroutine's answer, in a frame.
func (f *FirstRun) take() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.answered {
		return
	}
	f.answered, f.busy = false, false
	switch {
	case !f.picked: // the dialog was closed: nothing to say
	case f.err != nil:
		f.problem = firstRunSentence(f.err.Error())
	case len(f.result.KeysToEnter) > 0 || len(f.result.KeysKept) > 0 || f.result.KeysUnread:
		f.imported, f.keysPage, f.noKeys = true, true, f.result.KeysUnread
		f.toEnter, f.kept = f.result.KeysToEnter, f.result.KeysKept
	default:
		f.imported, f.done = true, true
	}
}

// Layout draws the screen over the whole of gtx and says whether it is done: started fresh, or imported.
func (f *FirstRun) Layout(gtx layout.Context) bool {
	f.take()
	if f.keysPage {
		if f.cont.Clicked(gtx) {
			f.done = true
		}
	} else if !f.busy {
		if f.fresh.Clicked(gtx) && !f.done {
			f.done = true
			if f.hooks.Fresh != nil {
				f.hooks.Fresh()
			}
		}
		if f.importB.Clicked(gtx) && !f.done {
			f.start()
		}
	}
	th := f.th
	size := gtx.Constraints.Max
	kit.Fill(gtx, image.Rectangle{Max: size}, 0, th.Bg)
	pad := gtx.Dp(firstRunPad)
	width := max(0, size.X-2*pad)
	y := pad
	place := func(centre bool, gap unit.Dp, w layout.Widget) {
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(width, 1<<20)}
		m := op.Record(gtx.Ops)
		d := w(lgtx)
		c := m.Stop()
		x := pad
		if centre {
			x = pad + (width-d.Size.X)/2
		}
		at := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		c.Add(gtx.Ops)
		at.Pop()
		y += d.Size.Y + gtx.Dp(gap)
	}
	text := func(st kit.TextStyle, col color.NRGBA, s string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return th.Wrapped(gtx, s, st, col) }
	}
	full := func(b *kit.Button) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return b.Layout(gtx, th)
		}
	}
	place(true, firstRunGapM, func(gtx layout.Context) layout.Dimensions {
		n := gtx.Dp(firstRunLogo)
		Logo(gtx, image.Point{}, n)
		return layout.Dimensions{Size: image.Pt(n, n)}
	})
	if f.keysPage {
		place(true, firstRunGapS, text(kit.Title, th.Text, firstRunDone))
		if f.noKeys {
			place(false, firstRunGapL, text(kit.Body, th.Muted, firstRunNoKeys))
		}
		if len(f.toEnter) > 0 {
			place(false, firstRunGapS, text(kit.Body, th.Muted, firstRunKeysText))
			place(false, firstRunGapL, text(kit.Body, th.Text, strings.Join(f.toEnter, ", ")))
		}
		if len(f.kept) > 0 {
			place(false, firstRunGapS, text(kit.Body, th.Muted, firstRunKeptText))
			place(false, firstRunGapL, text(kit.Body, th.Text, strings.Join(f.kept, ", ")))
		}
		place(false, 0, full(&f.cont))
		return f.done
	}
	place(true, firstRunGapS, text(kit.Title, th.Text, firstRunTitle))
	place(false, firstRunGapL, text(kit.Body, th.Muted, firstRunText))
	f.importB.Disabled, f.fresh.Disabled = f.busy, f.busy
	place(false, firstRunButton, full(&f.importB))
	place(false, firstRunGapM, full(&f.fresh))
	switch {
	case f.busy:
		place(false, 0, text(kit.Body, th.Muted, firstRunBusy))
	case f.problem != "":
		place(false, 0, text(kit.Body, th.Down, f.problem))
	}
	return f.done
}
