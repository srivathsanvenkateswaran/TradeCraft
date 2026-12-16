package shell

import (
	"errors"
	"image"
	"sync"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/text"

	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// fakeFirstRun is the screen's hooks: the folder the dialog gives and what the import answers, and what
// they were asked.
type fakeFirstRun struct {
	mu       sync.Mutex
	picked   string
	pickErr  error
	result   FirstRunImport
	err      error
	imported []string
	woke     chan struct{}
	fresh    int
}

func (f *fakeFirstRun) hooks() FirstRunHooks {
	return FirstRunHooks{
		Pick: func() (string, error) { return f.picked, f.pickErr },
		Import: func(dir string) (FirstRunImport, error) {
			f.mu.Lock()
			f.imported = append(f.imported, dir)
			f.mu.Unlock()
			return f.result, f.err
		},
		Wake: func() {
			select {
			case f.woke <- struct{}{}:
			default:
			}
		},
		Fresh: func() { f.fresh++ },
	}
}

// firstRunWindow is the screen in a window of its size, and what its Layout said last.
type firstRunWindow struct {
	w    *kittest.Window
	f    *FirstRun
	done bool
}

func openFirstRun(t *testing.T, f *fakeFirstRun, tokens theme.Tokens, scale float32) *firstRunWindow {
	t.Helper()
	f.woke = make(chan struct{}, 10)
	th := kit.NewTheme(tokens, text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection())))
	fw := &firstRunWindow{f: NewFirstRun(th, f.hooks())}
	fw.w = kittest.New(t, image.Pt(FirstRunWidth, FirstRunHeight).Mul(int(scale)), scale, func(gtx layout.Context) {
		if fw.f.Layout(gtx) {
			fw.done = true
		}
	})
	fw.w.Frame()
	return fw
}

// settle lays out frames until the import's goroutine has answered.
func (fw *firstRunWindow) settle(t *testing.T, f *fakeFirstRun) {
	t.Helper()
	select {
	case <-f.woke:
	case <-time.After(5 * time.Second):
		t.Fatal("the import never answered")
	}
	fw.w.Frame()
	fw.w.Frame()
}

func TestFirstRunOffersImportOrStartFresh(t *testing.T) {
	fw := openFirstRun(t, &fakeFirstRun{}, theme.Dark, 1)
	if _, ok := fw.w.Find("Welcome to TradeCraft"); !ok {
		t.Error("no welcome")
	}
	button(t, fw.w, "Import from an earlier TradeCraft folder…")
	button(t, fw.w, "Start fresh")
	if fw.done {
		t.Error("the screen is done before an answer")
	}
}

func TestStartFreshWritesNothing(t *testing.T) {
	// The screen goes and nothing is imported: state.json is written by the first change, as before.
	f := &fakeFirstRun{}
	fw := openFirstRun(t, f, theme.Dark, 1)
	press(t, fw.w, "Start fresh")
	fw.w.Frame()
	if !fw.done || fw.f.Imported() {
		t.Errorf("after Start fresh: done %v, imported %v", fw.done, fw.f.Imported())
	}
	if len(f.imported) != 0 {
		t.Errorf("Start fresh imported %v", f.imported)
	}
	// It tidies what an import that stopped part way left (importhome.RemoveTemp), once.
	fw.w.Frame()
	if f.fresh != 1 {
		t.Errorf("Start fresh called its hook %d times", f.fresh)
	}
}

func TestFirstRunImportsThePickedFolder(t *testing.T) {
	f := &fakeFirstRun{picked: "/Users/me/TradeCraft", result: FirstRunImport{From: "/Users/me/TradeCraft"}}
	fw := openFirstRun(t, f, theme.Dark, 1)
	press(t, fw.w, "Import from an earlier TradeCraft folder…")
	fw.settle(t, f)
	if len(f.imported) != 1 || f.imported[0] != "/Users/me/TradeCraft" {
		t.Errorf("imported %v", f.imported)
	}
	if !fw.done || !fw.f.Imported() {
		t.Errorf("after an import with every key: done %v, imported %v", fw.done, fw.f.Imported())
	}
}

func TestAKeyToEnterAgainIsListed(t *testing.T) {
	f := &fakeFirstRun{picked: "/Users/me/TradeCraft", result: FirstRunImport{From: "/Users/me/TradeCraft", KeysToEnter: []string{"Tiingo", "Finnhub"}}}
	fw := openFirstRun(t, f, theme.Dark, 1)
	press(t, fw.w, "Import from an earlier TradeCraft folder…")
	fw.settle(t, f)
	if fw.done {
		t.Fatal("the screen went before it listed the keys to enter again")
	}
	for _, s := range []string{"Tiingo, Finnhub", firstRunKeysText} {
		if _, ok := fw.w.Find(s); !ok {
			t.Errorf("the screen doesn't show %q", s)
		}
	}
	press(t, fw.w, "Continue")
	fw.w.Frame()
	if !fw.done || !fw.f.Imported() {
		t.Errorf("after Continue: done %v, imported %v", fw.done, fw.f.Imported())
	}
}

func TestARefusedFolderIsSaid(t *testing.T) {
	why := "that folder isn't a TradeCraft folder: pick the folder that holds TradeCraft's data folder, or the data folder itself"
	f := &fakeFirstRun{picked: "/tmp/x", err: errors.New(why)}
	fw := openFirstRun(t, f, theme.Dark, 1)
	press(t, fw.w, "Import from an earlier TradeCraft folder…")
	fw.settle(t, f)
	if fw.done {
		t.Fatal("a refused folder ended the screen")
	}
	if _, ok := fw.w.Find(firstRunSentence(why)); !ok {
		t.Errorf("the refusal isn't shown")
	}
	button(t, fw.w, "Start fresh")
	// No folder chosen in the dialog: nothing is said and nothing imported.
	f2 := &fakeFirstRun{pickErr: errors.New("cancelled")}
	fw = openFirstRun(t, f2, theme.Dark, 1)
	press(t, fw.w, "Import from an earlier TradeCraft folder…")
	fw.settle(t, f2)
	if fw.done || len(f2.imported) != 0 {
		t.Errorf("a cancelled dialog: done %v, imported %v", fw.done, f2.imported)
	}
}

// A provider whose key this TradeCraft had already keeps it: the screen says the earlier folder's wasn't brought,
// beside the keys to enter again, and all of it fits the window above Continue.
func TestAKeptKeyIsSaid(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		f := &fakeFirstRun{picked: "/Users/me/TradeCraft", result: FirstRunImport{From: "/Users/me/TradeCraft",
			KeysToEnter: []string{"Tiingo", "Finnhub"}, KeysKept: []string{"Polygon", "The proxy's password"}}}
		fw := openFirstRun(t, f, theme.Dark, scale)
		press(t, fw.w, "Import from an earlier TradeCraft folder…")
		fw.settle(t, f)
		if fw.done {
			t.Fatal("the screen went before it said which keys were kept")
		}
		for _, s := range []string{firstRunKeptText, "Polygon, The proxy's password", firstRunKeysText, "Tiingo, Finnhub"} {
			if _, ok := fw.w.Find(s); !ok {
				t.Errorf("scale %v: the screen doesn't show %q", scale, s)
			}
		}
		list, _ := fw.w.Find("Polygon, The proxy's password")
		cont := button(t, fw.w, "Continue")
		if cont.Max.Y > int(FirstRunHeight*scale) || cont.Min.Y < list.Max.Y {
			t.Errorf("scale %v: Continue at %v, the list at %v, in a window %v high", scale, cont, list, FirstRunHeight*scale)
		}
		press(t, fw.w, "Continue")
		fw.w.Frame()
		if !fw.done || !fw.f.Imported() {
			t.Errorf("after Continue: done %v, imported %v", fw.done, fw.f.Imported())
		}
	}
	// Only a kept key: the page still shows, without the line about keys to enter.
	f := &fakeFirstRun{picked: "/Users/me/TradeCraft", result: FirstRunImport{From: "/Users/me/TradeCraft", KeysKept: []string{"Polygon"}}}
	fw := openFirstRun(t, f, theme.Dark, 1)
	press(t, fw.w, "Import from an earlier TradeCraft folder…")
	fw.settle(t, f)
	if _, ok := fw.w.Find(firstRunKeptText); !ok || fw.done {
		t.Errorf("a kept key only: shown %v, done %v", ok, fw.done)
	}
	if _, ok := fw.w.Find(firstRunKeysText); ok {
		t.Error("the line about keys to enter shows with none to enter")
	}
}
