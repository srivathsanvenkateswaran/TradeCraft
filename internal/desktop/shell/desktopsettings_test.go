package shell

import (
	"encoding/json"
	"errors"
	"image"
	"slices"
	"strings"
	"sync"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/theme"
)

// fakeDesktop is Config.Desktop's hooks that keep what they were asked.
type fakeDesktop struct {
	mu        sync.Mutex
	follows   []bool
	login     bool
	loginErr  error
	setLogins []bool
	setErr    error
	proxies   []string
	proxyErr  error
	updates   []bool // what the Check for updates switch told
	opened    int    // OpenLoginItems's calls
}

func (f *fakeDesktop) hooks() *DesktopHooks {
	return &DesktopHooks{
		FollowSystem: func(on bool) { f.mu.Lock(); f.follows = append(f.follows, on); f.mu.Unlock() },
		LoginItem: func() (bool, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return f.login, f.loginErr
		},
		SetLoginItem: func(on bool) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.setLogins = append(f.setLogins, on)
			if f.setErr == nil {
				f.login = on
			}
			return f.setErr
		},
		SetProxy: func(raw string) (string, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.proxyErr != nil && raw != "" {
				return "", f.proxyErr
			}
			f.proxies = append(f.proxies, raw)
			return raw, nil
		},
		CheckUpdates:   func(on bool) { f.mu.Lock(); f.updates = append(f.updates, on); f.mu.Unlock() },
		OpenLoginItems: func() error { f.mu.Lock(); f.opened++; f.mu.Unlock(); return nil },
	}
}

// desktopShell is a shell on goos with the fake's hooks.
func desktopShell(t *testing.T, goos string, f *fakeDesktop, prefs *memPrefs) *testShell {
	t.Helper()
	if prefs == nil {
		prefs = &memPrefs{}
	}
	ts := openTestShellWith(t, "", prefs, image.Pt(1280, 800), 1, func(_ *fakeData, cfg *Config) {
		cfg.GOOS = goos
		cfg.Desktop = f.hooks()
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	return ts
}

func (ts *testShell) saw(substr string) bool {
	for _, x := range ts.w.Texts() {
		if strings.Contains(x.Text, substr) {
			return true
		}
	}
	return false
}

func TestColorThemeSystemIsChecked(t *testing.T) {
	// The macOS menu bar: System above Dark and Light, checked while followed, with the other two unchecked.
	f := &fakeDesktop{}
	ts := desktopShell(t, "darwin", f, nil)
	if ts.Checked(CmdThemeSystem) || !ts.Checked(CmdThemeDark) || ts.Checked(CmdThemeLight) {
		t.Errorf("not following: system %v, dark %v, light %v", ts.Checked(CmdThemeSystem), ts.Checked(CmdThemeDark), ts.Checked(CmdThemeLight))
	}
	n := changes(t, ts)
	ts.Do(CmdThemeSystem)
	ts.w.Frame()
	ts.ShowTheme("dark") // what the desktop's follower does with the system's appearance
	ts.w.Frame()
	if !ts.Checked(CmdThemeSystem) || ts.Checked(CmdThemeDark) || ts.Checked(CmdThemeLight) {
		t.Errorf("following a dark system: system %v, dark %v, light %v", ts.Checked(CmdThemeSystem), ts.Checked(CmdThemeDark), ts.Checked(CmdThemeLight))
	}
	if !slices.Equal(f.follows, []bool{true}) {
		t.Errorf("FollowSystem was called with %v", f.follows)
	}
	if got := ts.DesktopPrefs().Theme; got != "system" {
		t.Errorf("the preference is %q", got)
	}
	if n.Load() != 0 {
		t.Error("following wrote the state")
	}
	// Choosing System again changes nothing and doesn't start a second watch.
	ts.Do(CmdThemeSystem)
	ts.w.Frame()
	if !slices.Equal(f.follows, []bool{true}) {
		t.Errorf("a second System called FollowSystem again: %v", f.follows)
	}

	// Windows and Linux: the main menu's Color theme row, with the same three.
	f = &fakeDesktop{}
	mem := &memPrefs{b: []byte(`{"desktop":{"theme":"system"}}`)}
	ts = desktopShell(t, "windows", f, mem)
	press(t, ts.w, "Main menu")
	if _, ok := ts.w.FindButton("Dark theme"); ok {
		t.Error("the main menu still has the Dark theme switch")
	}
	press(t, ts.w, "Color theme")
	for _, name := range []string{"System", "Dark", "Light"} {
		button(t, ts.w, name)
	}
	checked := func() []bool {
		var c []bool
		for _, it := range ts.mainMenu.menu.Items[ts.mainMenu.dark].Sub {
			c = append(c, it.Checked)
		}
		return c
	}
	if got := checked(); !slices.Equal(got, []bool{true, false, false}) {
		t.Errorf("the rows are checked %v while following", got)
	}
}

func TestPickingDarkStopsFollowing(t *testing.T) {
	f := &fakeDesktop{}
	mem := &memPrefs{b: []byte(`{"desktop":{"theme":"system"}}`)}
	ts := desktopShell(t, "darwin", f, mem)
	ts.ShowTheme("light") // following a light system
	ts.w.Frame()
	if ts.th.Tokens.Name != "light" {
		t.Fatalf("the shown theme is %q", ts.th.Tokens.Name)
	}
	ts.Do(CmdThemeDark)
	ts.w.Frame()
	ts.w.Frame()
	if !slices.Equal(f.follows, []bool{false}) {
		t.Errorf("FollowSystem was called with %v", f.follows)
	}
	if got := ts.DesktopPrefs().Theme; got != "" {
		t.Errorf("the preference is still %q", got)
	}
	if got := savedTheme(ts); got != "dark" {
		t.Errorf("settings.theme is %q, wanted dark, written as before", got)
	}
	if ts.th.Tokens.Name != "dark" || !ts.Checked(CmdThemeDark) || ts.Checked(CmdThemeSystem) {
		t.Errorf("the theme is %q, dark checked %v, system checked %v", ts.th.Tokens.Name, ts.Checked(CmdThemeDark), ts.Checked(CmdThemeSystem))
	}

	// The main menu's own picks do the same: a submenu row on Windows, the switch on a Mac.
	f = &fakeDesktop{}
	mem = &memPrefs{b: []byte(`{"desktop":{"theme":"system"}}`)}
	ts = desktopShell(t, "windows", f, mem)
	press(t, ts.w, "Main menu")
	press(t, ts.w, "Color theme")
	press(t, ts.w, "Light")
	ts.w.Frame()
	if !slices.Equal(f.follows, []bool{false}) || savedTheme(ts) != "light" || ts.DesktopPrefs().Theme != "" {
		t.Errorf("Light in the submenu: follows %v, settings.theme %q, preference %q", f.follows, savedTheme(ts), ts.DesktopPrefs().Theme)
	}

	f = &fakeDesktop{}
	mem = &memPrefs{b: []byte(`{"desktop":{"theme":"system"}}`)}
	ts = desktopShell(t, "darwin", f, mem)
	press(t, ts.w, "Main menu")
	press(t, ts.w, "Dark theme") // the window shows dark, so the switch turns it light
	ts.w.Frame()
	if !slices.Equal(f.follows, []bool{false}) || savedTheme(ts) != "light" {
		t.Errorf("the switch: follows %v, settings.theme %q", f.follows, savedTheme(ts))
	}
}

func TestTheLoginRowShowsTheEntry(t *testing.T) {
	f := &fakeDesktop{login: true}
	ts := desktopShell(t, "darwin", f, nil)
	press(t, ts.w, "Main menu")
	button(t, ts.w, "Launch at login")
	if !ts.mainMenu.menu.Items[ts.mainMenu.login].On {
		t.Fatal("the entry is there and the switch is off")
	}
	press(t, ts.w, "Launch at login")
	ts.w.Frame()
	if !slices.Equal(f.setLogins, []bool{false}) {
		t.Errorf("SetLoginItem was called with %v", f.setLogins)
	}
	if ts.mainMenu.menu.Items[ts.mainMenu.login].On {
		t.Error("the switch is still on after it was turned off")
	}
	// The menu stays open, as the theme's switch does, and turning it on calls the hook once more.
	press(t, ts.w, "Launch at login")
	ts.w.Frame()
	if !slices.Equal(f.setLogins, []bool{false, true}) || !ts.mainMenu.menu.Items[ts.mainMenu.login].On {
		t.Errorf("calls %v, switch %v", f.setLogins, ts.mainMenu.menu.Items[ts.mainMenu.login].On)
	}
	// An entry that went while the menu was closed reads as off when it opens again.
	press(t, ts.w, "Main menu")
	f.mu.Lock()
	f.login = false
	f.mu.Unlock()
	press(t, ts.w, "Main menu")
	if ts.mainMenu.menu.Items[ts.mainMenu.login].On {
		t.Error("an entry that is gone reads as on")
	}
}

func TestALoginErrorIsAToast(t *testing.T) {
	f := &fakeDesktop{setErr: errors.New("permission denied")}
	ts := desktopShell(t, "darwin", f, nil)
	press(t, ts.w, "Main menu")
	press(t, ts.w, "Launch at login")
	ts.w.Frame()
	if !ts.saw("Launch at login couldn't be changed: permission denied") {
		t.Errorf("no toast; the texts are %v", ts.w.Texts())
	}
	if ts.mainMenu.menu.Items[ts.mainMenu.login].On {
		t.Error("the switch shows a change that the system refused")
	}
}

// A Mac's login item that waits for the user's approval launches nothing: the switch is off and says it
// waits, and turning it on offers to open Login Items.
func TestALoginItemWaitingForApproval(t *testing.T) {
	f := &fakeDesktop{loginErr: ErrLoginNeedsApproval, setErr: ErrLoginNeedsApproval}
	ts := desktopShell(t, "darwin", f, nil)
	press(t, ts.w, "Main menu")
	ts.w.Frame()
	if ts.mainMenu.menu.Items[ts.mainMenu.login].On {
		t.Error("a login item that waits for approval reads as on")
	}
	if !ts.saw(loginApprovalDetail) {
		t.Errorf("the row doesn't say it waits; the texts are %v", ts.w.Texts())
	}
	press(t, ts.w, "Launch at login")
	ts.w.Frame()
	if !ts.saw(loginApprovalToast) || ts.saw("couldn't be changed") {
		t.Errorf("the toast; the texts are %v", ts.w.Texts())
	}
	if ts.mainMenu.menu.Items[ts.mainMenu.login].On {
		t.Error("the switch turned on while the item waits")
	}
	press(t, ts.w, loginItemsAction)
	ts.w.Frame()
	ts.w.Frame()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.opened != 1 {
		t.Errorf("Open Login Items opened the pane %d times", f.opened)
	}
}

func TestProxyDialogRefusesABadURL(t *testing.T) {
	f := &fakeDesktop{proxyErr: errors.New("The proxy must be a URL such as http://host:8080")}
	mem := &memPrefs{}
	ts := desktopShell(t, "darwin", f, mem)
	press(t, ts.w, "Main menu")
	press(t, ts.w, "Proxy…")
	ts.w.Frame()
	ts.w.Type("ftp://nope")
	press(t, ts.w, "Ok")
	ts.w.Frame()
	if len(f.proxies) != 0 {
		t.Errorf("SetProxy applied %v", f.proxies)
	}
	if !ts.saw("The proxy must be a URL such as http://host:8080") {
		t.Errorf("the field's error isn't shown: %v", ts.w.Texts())
	}
	if !ts.desk.proxy.dialog.IsOpen(&ts.host) {
		t.Error("the dialog closed on a URL that was refused")
	}
	if ts.DesktopPrefs().Proxy != "" {
		t.Errorf("the preference is %q", ts.DesktopPrefs().Proxy)
	}
	// Typing again takes the error away, and Cancel leaves nothing behind.
	card := ts.desk.proxy.dialog.Rect()
	ts.w.Click(float32(card.Min.X+card.Dx()/2), float32(card.Min.Y+20+28+20+17)) // into the field, under the title
	ts.w.Type("x")
	ts.w.Frame()
	if ts.saw("The proxy must be") {
		t.Error("the error stays while the field is edited")
	}
	press(t, ts.w, "Cancel")
	ts.w.Frame()
	if ts.desk.proxy.dialog.IsOpen(&ts.host) || len(f.proxies) != 0 || ts.DesktopPrefs().Proxy != "" {
		t.Errorf("after Cancel: open %v, applied %v, preference %q", ts.desk.proxy.dialog.IsOpen(&ts.host), f.proxies, ts.DesktopPrefs().Proxy)
	}
}

func TestProxyDialogApplies(t *testing.T) {
	f := &fakeDesktop{}
	mem := &memPrefs{}
	ts := desktopShell(t, "darwin", f, mem)
	press(t, ts.w, "Main menu")
	press(t, ts.w, "Proxy…")
	ts.w.Frame()
	ts.w.Type("http://proxy.example:8080")
	press(t, ts.w, "Ok")
	ts.w.Frame()
	if !slices.Equal(f.proxies, []string{"http://proxy.example:8080"}) {
		t.Errorf("SetProxy was called with %v", f.proxies)
	}
	if ts.desk.proxy.dialog.IsOpen(&ts.host) {
		t.Error("the dialog is still open")
	}
	ts.Close() // saves the preferences
	b, _ := mem.saved()
	var got struct{ Desktop struct{ Proxy string } }
	if err := json.Unmarshal(b, &got); err != nil || got.Desktop.Proxy != "http://proxy.example:8080" {
		t.Errorf("the saved preferences are %s (%v)", b, err)
	}

	// Opened again, the field has what was saved, and an empty field clears it. Enter presses Ok.
	f2 := &fakeDesktop{}
	ts = desktopShell(t, "darwin", f2, &memPrefs{b: b})
	press(t, ts.w, "Main menu")
	press(t, ts.w, "Proxy…")
	ts.w.Frame()
	if got := ts.desk.proxy.field.Text(); got != "http://proxy.example:8080" {
		t.Errorf("the field opens with %q", got)
	}
	ts.w.Press(key.NameDeleteBackward, 0) // the text is selected: one key clears it
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if !slices.Equal(f2.proxies, []string{""}) || ts.DesktopPrefs().Proxy != "" {
		t.Errorf("clearing: SetProxy %v, preference %q", f2.proxies, ts.DesktopPrefs().Proxy)
	}
}

func TestThePageShowsNone(t *testing.T) {
	ts := headerShell(t, "") // Config.Desktop is nil, as in the page
	press(t, ts.w, "Main menu")
	for _, name := range []string{"Launch at login", "Proxy…", "Color theme"} {
		if _, ok := ts.w.FindButton(name); ok {
			t.Errorf("the page's main menu has %q", name)
		}
	}
	button(t, ts.w, "Dark theme")
	if ts.mainMenu.login != -1 || ts.mainMenu.proxy != -1 || ts.mainMenu.sub {
		t.Errorf("rows login %d, proxy %d, submenu %v", ts.mainMenu.login, ts.mainMenu.proxy, ts.mainMenu.sub)
	}
	// Even on a system that isn't a Mac, and with the menu bar's System asked for: nothing happens.
	ts.Do(CmdThemeSystem)
	ts.w.Frame()
	if ts.Checked(CmdThemeSystem) || !ts.Checked(CmdThemeDark) {
		t.Error("the page followed a system")
	}
	if ts.shown.Theme != theme.Dark.Name {
		t.Errorf("the theme is %q", ts.shown.Theme)
	}
	// Dark and Light from the menu bar are as before.
	ts.Do(CmdThemeLight)
	ts.w.Frame()
	if savedTheme(ts) != "light" {
		t.Errorf("settings.theme is %q", savedTheme(ts))
	}
}

// The dialog opens with the proxy as it is saved, without its password, and says that one is kept. What Ok
// saves is what the hook gives back, which has no password.
func TestTheDialogShowsNoPassword(t *testing.T) {
	f := &fakeDesktop{}
	mem := &memPrefs{}
	ts := desktopShell(t, "darwin", f, mem)
	ts.cfg.Desktop.SetProxy = func(raw string) (string, error) {
		f.proxies = append(f.proxies, raw)
		return "socks5://me@host:1080", nil
	}
	ts.cfg.Desktop.ProxySaved = func(u string) bool { return u == "socks5://me@host:1080" }
	press(t, ts.w, "Main menu")
	press(t, ts.w, "Proxy…")
	ts.w.Frame()
	if ts.saw("password is saved") {
		t.Error("a password is said to be saved before there is one")
	}
	ts.w.Type("socks5://me:secret@host:1080")
	press(t, ts.w, "Ok")
	ts.w.Frame()
	if !slices.Equal(f.proxies, []string{"socks5://me:secret@host:1080"}) || ts.DesktopPrefs().Proxy != "socks5://me@host:1080" {
		t.Fatalf("applied %v, saved %q", f.proxies, ts.DesktopPrefs().Proxy)
	}
	press(t, ts.w, "Main menu")
	press(t, ts.w, "Proxy…")
	ts.w.Frame()
	if got := ts.desk.proxy.field.Text(); got != "socks5://me@host:1080" {
		t.Errorf("the field opens with %q", got)
	}
	if !ts.saw("password is saved") || ts.saw("secret") {
		t.Errorf("the dialog: %v", ts.w.Texts())
	}
	ts.Close()
	if b, _ := mem.saved(); strings.Contains(string(b), "secret") {
		t.Errorf("the preferences have the password: %s", b)
	}
}

// Until the host has moved it, the preferences have the password. The dialog doesn't show it.
func TestTheDialogHidesAPasswordThatIsntMoved(t *testing.T) {
	ts := desktopShell(t, "darwin", &fakeDesktop{}, &memPrefs{})
	ts.cfg.Desktop.ProxySaved = func(u string) bool { return u == "socks5://me@host:1080" }
	ts.SetDesktopPrefs(func(p *DesktopPrefs) { p.Proxy = "socks5://me:secret@host:1080" })
	press(t, ts.w, "Main menu")
	press(t, ts.w, "Proxy…")
	ts.w.Frame()
	if got := ts.desk.proxy.field.Text(); got != "socks5://me@host:1080" || ts.saw("secret") || !ts.saw("password is saved") {
		t.Errorf("the field has %q", got)
	}
}
