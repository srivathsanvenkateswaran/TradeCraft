//go:build !js

package notify

import (
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

// fallback is a notifier that notes what it was asked.
type fallback struct{ got []string }

func (f *fallback) notify(title, body string) error {
	f.got = append(f.got, title+"|"+body)
	return nil
}

func TestNativeOnlyInABundle(t *testing.T) {
	fb := &fallback{}
	var posted []string
	n := &nativeMac{inBundle: func() bool { return false }, authorize: func() bool { t.Error("asked for authorisation outside a bundle"); return true },
		post: func(title, body string) error { posted = append(posted, title); return nil }, fallback: fb}
	d := &Desktop{os: n}
	if d.Native() {
		t.Error("Native outside a bundle")
	}
	d.Notify("BTC", "crossed")
	if len(posted) != 0 || len(fb.got) != 1 {
		t.Errorf("outside a bundle: posted %v, osascript %v", posted, fb.got)
	}
	// In a bundle: authorisation is asked at the first notification, not before, and only once.
	asked := 0
	fb = &fallback{}
	n = &nativeMac{inBundle: func() bool { return true }, authorize: func() bool { asked++; return true },
		post: func(title, body string) error { posted = append(posted, title); return nil }, fallback: fb}
	d = &Desktop{os: n}
	if !d.Native() || asked != 0 {
		t.Errorf("in a bundle before a notification: native %v, asked %d", d.Native(), asked)
	}
	d.Notify("BTC", "crossed")
	d.Notify("ETH", "crossed")
	n.pending.Wait()
	if asked != 1 || !slices.Equal(posted, []string{"BTC", "ETH"}) || len(fb.got) != 0 {
		t.Errorf("in a bundle: asked %d, posted %v, osascript %v", asked, posted, fb.got)
	}
}

func TestRefusedAuthorisationFallsBack(t *testing.T) {
	fb := &fallback{}
	asked := 0
	n := &nativeMac{inBundle: func() bool { return true }, authorize: func() bool { asked++; return false },
		post: func(string, string) error { t.Error("posted without authorisation"); return nil }, fallback: fb}
	d := &Desktop{os: n}
	d.Notify("a", "1")
	d.Notify("b", "2")
	n.pending.Wait()
	if asked != 1 || len(fb.got) != 2 || d.Native() {
		t.Errorf("refused: asked %d, osascript %v, native %v", asked, fb.got, d.Native())
	}
	// A post that fails moves the rest of the run to osascript as well.
	fb = &fallback{}
	posts := 0
	n = &nativeMac{inBundle: func() bool { return true }, authorize: func() bool { return true },
		post: func(string, string) error { posts++; return errors.New("not allowed") }, fallback: fb}
	d = &Desktop{os: n}
	d.Notify("a", "1")
	d.Notify("b", "2")
	n.pending.Wait()
	if posts != 1 || len(fb.got) != 2 || d.Native() {
		t.Errorf("a failed post: posts %d, osascript %v, native %v", posts, fb.got, d.Native())
	}
}

// The first notification in a bundle asks for authorisation, and the user may take minutes to answer: neither
// that Notify (a dialog's preview, on a window's frame goroutine) nor Native waits for it, and what was sent
// meanwhile is shown, in order, once the user has answered.
func TestTheQuestionNeverHoldsTheCaller(t *testing.T) {
	answer := make(chan bool)
	var mu sync.Mutex
	var posted []string
	n := &nativeMac{inBundle: func() bool { return true }, authorize: func() bool { return <-answer },
		post:     func(title, body string) error { mu.Lock(); posted = append(posted, title); mu.Unlock(); return nil },
		fallback: &fallback{}}
	d := &Desktop{os: n}
	returned := make(chan struct{})
	go func() {
		d.Notify("BTC", "crossed")
		d.Notify("ETH", "crossed")
		d.Native()
		close(returned)
	}()
	select {
	case <-returned:
	case <-time.After(5 * time.Second):
		t.Fatal("Notify or Native waited for the user's answer")
	}
	answer <- true
	n.pending.Wait()
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(posted, []string{"BTC", "ETH"}) {
		t.Errorf("posted %v once answered", posted)
	}
}

func TestToastsNeedTheShortcut(t *testing.T) {
	fb := &fallback{}
	var toasts []string
	toast := func(title, body string) error { toasts = append(toasts, title); return nil }
	d := &Desktop{os: &nativeWin{id: "io.github.x", shortcut: func() bool { return false }, toast: toast, fallback: fb}}
	d.Notify("a", "1")
	if d.Native() || len(toasts) != 0 || len(fb.got) != 1 {
		t.Errorf("without the shortcut: native %v, toasts %v", d.Native(), toasts)
	}
	d = &Desktop{os: &nativeWin{id: "io.github.x", shortcut: func() bool { return true }, toast: toast, fallback: fb}}
	d.Notify("a", "1")
	if !d.Native() || !slices.Equal(toasts, []string{"a"}) {
		t.Errorf("with the shortcut: native %v, toasts %v", d.Native(), toasts)
	}
	// A development build has no AUMID: no toast whatever the shortcut.
	d = &Desktop{os: &nativeWin{id: "", shortcut: func() bool { return true }, toast: toast, fallback: fb}}
	if d.Native() {
		t.Error("native without an app id")
	}
}

func TestToastsFindTheAllUsersShortcut(t *testing.T) {
	env := map[string]string{"APPDATA": `C:\Users\u\AppData\Roaming`, "ProgramData": `C:\ProgramData`}
	got := shortcutPaths(func(k string) string { return env[k] })
	want := []string{
		filepath.Join(env["APPDATA"], "Microsoft", "Windows", "Start Menu", "Programs", "TradeCraft.lnk"),
		filepath.Join(env["ProgramData"], "Microsoft", "Windows", "Start Menu", "Programs", "TradeCraft.lnk"),
	}
	if !slices.Equal(got, want) {
		t.Errorf("the shortcuts looked for are %q", got)
	}
	if got := shortcutPaths(func(string) string { return "" }); len(got) != 0 {
		t.Errorf("without the folders: %q", got)
	}
}
