package shell

import (
	"image"
	"strings"
	"sync/atomic"
	"testing"

	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/state"
)

// savedTheme is settings.theme as the state has it, "" for none.
func savedTheme(ts *testShell) string {
	var saved string
	ts.store.View(func(st *state.State) {
		if st.Settings != nil && st.Settings.Theme != nil {
			saved = *st.Settings.Theme
		}
	})
	return saved
}

// changes counts what the state reports from now on.
func changes(t *testing.T, ts *testShell) *atomic.Int32 {
	var n atomic.Int32
	cancel := ts.store.Subscribe(func(state.Change) { n.Add(1) })
	t.Cleanup(cancel)
	return &n
}

func TestShowThemeDoesntWrite(t *testing.T) {
	ts := headerShell(t, `{"settings":{"theme":"dark"}}`)
	n := changes(t, ts)
	ts.ShowTheme("light")
	ts.w.Frame()
	if ts.th.Tokens.Name != "light" || ts.chart.Theme.Bg != theme.Light.Bg {
		t.Errorf("the kit's theme is %q, the chart's background %v", ts.th.Tokens.Name, ts.chart.Theme.Bg)
	}
	if got := n.Load(); got != 0 {
		t.Errorf("the state was changed %d times", got)
	}
	if got := savedTheme(ts); got != "dark" {
		t.Errorf("settings.theme is %q, wanted the dark it had", got)
	}
	if ts.shown.Theme != "light" {
		t.Errorf("the view's theme is %q", ts.shown.Theme)
	}
}

func TestShowThemeEmptyGoesBack(t *testing.T) {
	ts := headerShell(t, `{"settings":{"theme":"dark"}}`)
	ts.ShowTheme("light")
	ts.w.Frame()
	ts.ShowTheme("")
	ts.w.Frame()
	if ts.th.Tokens.Name != "dark" {
		t.Errorf("after ShowTheme(\"\") the theme is %q, wanted the state's dark", ts.th.Tokens.Name)
	}
	// The state's theme changing while a theme is shown waits behind it, and shows when it is dropped.
	ts.ShowTheme("dark")
	ts.w.Frame()
	ts.setTheme("light")
	ts.w.Frame()
	if ts.th.Tokens.Name != "dark" {
		t.Errorf("the state's light showed through the shown dark: %q", ts.th.Tokens.Name)
	}
	ts.ShowTheme("")
	ts.w.Frame()
	if ts.th.Tokens.Name != "light" {
		t.Errorf("after ShowTheme(\"\") the theme is %q, wanted the state's light", ts.th.Tokens.Name)
	}
	// A name that isn't a theme is no change.
	ts.ShowTheme("sepia")
	ts.w.Frame()
	if ts.th.Tokens.Name != "light" {
		t.Errorf("an unknown theme changed it to %q", ts.th.Tokens.Name)
	}
}

func TestShowThemeFromAnotherGoroutineAsksForAFrame(t *testing.T) {
	ts := headerShell(t, "")
	drainWakes(ts)
	done := make(chan struct{})
	go func() { ts.ShowTheme("light"); close(done) }()
	<-done
	select {
	case <-ts.data.woke:
	default:
		t.Error("ShowTheme asked for no frame")
	}
}

// The system's appearance changing while a menu is open, or a dialog: what is open stays open, in the new
// theme, and nothing is written.
func TestASystemChangeKeepsWhatIsOpen(t *testing.T) {
	ts := headerShell(t, `{"settings":{"theme":"dark"}}`)
	press(t, ts.w, "Main menu")
	button(t, ts.w, "Help")
	n := changes(t, ts)
	ts.ShowTheme("light")
	ts.w.Frame()
	ts.w.Frame()
	if !ts.mainMenu.menu.IsOpen(&ts.host) {
		t.Error("the main menu closed")
	}
	if ts.th.Tokens.Name != "light" || ts.th.Host != &ts.host {
		t.Errorf("the theme is %q, with the window's host %v", ts.th.Tokens.Name, ts.th.Host == &ts.host)
	}
	if ts.mainMenu.menu.Items[ts.mainMenu.dark].On {
		t.Error("the menu's Dark theme switch is on in the light theme")
	}
	if n.Load() != 0 {
		t.Error("the state was written")
	}
	// And a dialog.
	press(t, ts.w, "Main menu") // closes the menu
	ts.openChartSettings()
	ts.w.Frame()
	if !ts.chartSettings.dialog.IsOpen(&ts.host) {
		t.Fatal("the settings dialog didn't open")
	}
	ts.ShowTheme("dark")
	ts.w.Frame()
	if !ts.chartSettings.dialog.IsOpen(&ts.host) || ts.th.Tokens.Name != "dark" {
		t.Errorf("the dialog is open %v in the %q theme", ts.chartSettings.dialog.IsOpen(&ts.host), ts.th.Tokens.Name)
	}
}

func TestDesktopPrefsRoundTrip(t *testing.T) {
	mem := &memPrefs{b: []byte(`{"sideW":300,"desktop":{"theme":"system","proxy":"http://h:8080","later":{"a":1}},"zzz":true}`)}
	ts := openTestShell(t, "", mem, image.Pt(1280, 800), 1)
	got := ts.DesktopPrefs()
	if got.Theme != "system" || got.Proxy != "http://h:8080" || string(got.Extra["later"]) != `{"a":1}` {
		t.Fatalf("read %+v", got)
	}
	ts.SetDesktopPrefs(func(p *DesktopPrefs) { p.Theme, p.Proxy = "", "socks5://h:1080" })
	ts.Close() // saves
	b, _ := mem.saved()
	s := string(b)
	for _, want := range []string{`"proxy":"socks5://h:1080"`, `"later":{"a":1}`, `"sideW":300`, `"zzz":true`} {
		if !strings.Contains(s, want) {
			t.Errorf("the saved prefs %s lack %s", s, want)
		}
	}
	if strings.Contains(s, `"theme"`) {
		t.Errorf("an empty theme was written: %s", s)
	}
	// Nothing set, nothing written.
	mem2 := &memPrefs{}
	ts2 := openTestShell(t, "", mem2, image.Pt(1280, 800), 1)
	ts2.SetDesktopPrefs(func(p *DesktopPrefs) { p.Theme = "system" })
	ts2.SetDesktopPrefs(func(p *DesktopPrefs) { p.Theme = "" })
	ts2.Close()
	if b, _ := mem2.saved(); strings.Contains(string(b), "desktop") {
		t.Errorf("an empty desktop object was written: %s", b)
	}
}
