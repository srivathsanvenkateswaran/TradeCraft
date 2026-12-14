//go:build golden

package shell

import (
	"errors"
	"testing"
	"time"
)

// The desktop's rows of the main menu and the Proxy dialog (golden_cases_desktop_test.go lists the scenes).
func init() {
	// The hooks the desktop's scenes have: launch at login is on, and a proxy that isn't a URL is refused.
	desktop := func(goos string) func(cfg *Config) {
		return func(cfg *Config) {
			f := &fakeDesktop{login: true, proxyErr: errors.New("The proxy must be a URL such as http://host:8080, https://host or socks5://host:1080")}
			cfg.GOOS, cfg.Desktop = goos, f.hooks()
		}
	}
	// A Mac: the Dark theme switch stays, Launch at login is on, the pointer rests on Proxy….
	goldenPoses["desktop-menu"] = goldenScene{config: desktop("darwin"), pose: func(t *testing.T, ts *testShell, s float32) {
		press(t, ts.w, "Main menu")
		x, y := centre(button(t, ts.w, "Proxy…"))
		ts.w.Move(x, y)
	}}
	// Elsewhere: the Color theme row with its submenu open on System, Dark and Light, System checked.
	goldenPoses["desktop-menu-color"] = goldenScene{config: desktop("windows"),
		pose: func(t *testing.T, ts *testShell, s float32) {
			ts.SetDesktopPrefs(func(p *DesktopPrefs) { p.Theme = "system" })
			ts.ShowTheme(ts.shown.Theme)
			press(t, ts.w, "Main menu")
			press(t, ts.w, "Color theme")
			ts.w.Advance(time.Second)
			x, y := centre(button(t, ts.w, "Dark"))
			ts.w.Move(x, y)
		}}
	// The Proxy dialog with a URL that isn't one, refused under the field.
	goldenPoses["proxy-dialog"] = goldenScene{config: desktop("darwin"), pose: func(t *testing.T, ts *testShell, s float32) {
		press(t, ts.w, "Main menu")
		press(t, ts.w, "Proxy…")
		ts.w.Frame()
		ts.w.Type("ftp://proxy.example:8080")
		press(t, ts.w, "Ok")
	}}
}
