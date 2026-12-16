package shell

import (
	"errors"
	"image"
	"net/url"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
)

// DesktopHooks is what only the desktop app has: Config.Desktop. It is nil in the page, which shows none of
// it: the main menu keeps its Dark theme switch and has no Launch at login and no Proxy rows. Each hook may
// be nil; a row whose hook is nil isn't shown.
//
// The shell writes the preferences ("desktop" in desktop.json, DesktopPrefs) itself; the hooks do what the
// system needs.
type DesktopHooks struct {
	// FollowSystem starts or stops showing the system's appearance (ShowTheme). It is called when the
	// Color theme is picked as System, and with false when Dark or Light is picked.
	FollowSystem func(on bool)
	// LoginItem is whether this executable starts at login: autostart.Enabled for it. ErrLoginNeedsApproval is
	// a Mac's login item that waits for the user to allow it.
	LoginItem func() (bool, error)
	// SetLoginItem turns it on or off, with ErrLoginNeedsApproval for one that then waits for the user.
	SetLoginItem func(on bool) error
	// OpenLoginItems opens System Settings at Login Items, where such an item is allowed. nil where there is
	// none (every system but macOS).
	OpenLoginItems func() error
	// SetProxy applies a proxy URL, "" for none, and gives back the URL to save: it has no password, which the
	// host keeps in the system's credential store. The error says why a URL can't be used, or its password
	// can't be kept; then nothing changed.
	SetProxy func(raw string) (keep string, err error)
	// ProxySaved is whether a password is kept for a saved proxy URL.
	ProxySaved func(url string) bool
	// CheckUpdates is told when the main menu's "Check for updates" switch turns the update check on or off
	// (updatenotice.go). nil leaves the switch out: a build that never checks.
	CheckUpdates func(on bool)
}

// The theme preference's value for following the system.
const themeSystem = "system"

// desktopSettings is the state of the three settings' rows and the Proxy dialog.
type desktopSettings struct {
	proxy proxyDialog
}

// following is whether the window follows the system's appearance: DesktopPrefs().Theme is "system".
func (s *Shell) following() bool { return s.cfg.Desktop != nil && s.cmds.system.Load() }

// noteFollowing keeps what the menu bar's thread reads (Checked) as the preference has it.
func (s *Shell) noteFollowing(choice string) { s.cmds.system.Store(choice == themeSystem) }

// pickSystem is Color theme ▸ System: follow the system from now on. It writes the preference and not
// settings.theme, which the browser and the page read (decision 17).
func (s *Shell) pickSystem() {
	h := s.cfg.Desktop
	if h == nil || s.following() {
		return
	}
	s.SetDesktopPrefs(func(p *DesktopPrefs) { p.Theme = themeSystem })
	if h.FollowSystem != nil {
		h.FollowSystem(true)
	}
}

// pickTheme is Color theme ▸ Dark or Light, and the main menu's Dark theme switch: it stops following the
// system, if the window did, and writes settings.theme as it always has.
func (s *Shell) pickTheme(name string) {
	if h := s.cfg.Desktop; h != nil && s.following() {
		s.SetDesktopPrefs(func(p *DesktopPrefs) { p.Theme = "" })
		if h.FollowSystem != nil {
			h.FollowSystem(false)
		}
		s.ShowTheme("") // the follower does too; a host without one has nothing else that would
	}
	s.setTheme(name)
}

// colorThemeItems is the rows of the Color theme submenu of the main menu, as the preference and the shown
// theme have them.
func (s *Shell) colorThemeItems() []kit.MenuItem {
	sys, dark := s.following(), s.shown.Theme == theme.Dark.Name
	return []kit.MenuItem{
		{Label: "System", Checked: sys, Radio: true},
		{Label: "Dark", Checked: !sys && dark, Radio: true},
		{Label: "Light", Checked: !sys && !dark, Radio: true},
	}
}

// The Color theme submenu's rows.
const (
	themeRowSystem = iota
	themeRowDark
	themeRowLight
)

// colorThemePicked does what a row of the Color theme submenu asks.
func (s *Shell) colorThemePicked(row int) {
	switch row {
	case themeRowSystem:
		s.pickSystem()
	case themeRowDark:
		s.pickTheme(theme.Dark.Name)
	case themeRowLight:
		s.pickTheme(theme.Light.Name)
	}
}

// ErrLoginNeedsApproval is the hooks' word for a Mac's login item that waits for the user to allow it in System
// Settings › General › Login Items (autostart.ErrNeedsApproval): nothing launches at login until then.
var ErrLoginNeedsApproval = errors.New("launch at login waits for your approval in Login Items")

// The Launch at login row's second line while the login item waits for approval, and the toast that offers to
// open the pane (P).
const (
	loginApprovalDetail = "Waiting for your approval in Login Items"
	loginApprovalToast  = "Allow TradeCraft in System Settings › General › Login Items to launch it at login."
	loginItemsAction    = "Open Login Items"
	loginToastID        = "login-items"
)

// loginRow reads the Launch at login switch from the system, as the menu opens: what is registered may
// have changed since, and reads as on only when it names this executable. An entry that can't be read is off,
// and so is one that waits for the user's approval, which waiting says.
func (s *Shell) loginRow() (on, waiting bool) {
	h := s.cfg.Desktop
	if h == nil || h.LoginItem == nil {
		return false, false
	}
	on, err := h.LoginItem()
	return err == nil && on, errors.Is(err, ErrLoginNeedsApproval)
}

// syncLoginRow shows the switch as the system has it, with a second line while it waits for approval.
func (s *Shell) syncLoginRow(it *kit.MenuItem) {
	on, waiting := s.loginRow()
	it.On, it.Detail = on, ""
	if waiting {
		it.Detail = loginApprovalDetail
	}
}

// toggleLogin switches launch at login. An error is a toast, and the switch shows what the system has. A login
// item that waits for approval is a toast that offers to open Login Items.
func (s *Shell) toggleLogin(on bool) {
	h := s.cfg.Desktop
	if h == nil || h.SetLoginItem == nil {
		return
	}
	err := h.SetLoginItem(on)
	switch {
	case err == nil:
	case errors.Is(err, ErrLoginNeedsApproval):
		o := kit.ToastOptions{ID: loginToastID, Text: loginApprovalToast, Close: true, Stay: true}
		if h.OpenLoginItems != nil {
			o.Action = loginItemsAction
		}
		s.host.ToastWith(o)
	default:
		s.host.ToastFor("Launch at login couldn't be changed: "+err.Error(), kit.Failure, 0)
	}
}

// openLoginItems is the approval toast's button.
func (s *Shell) openLoginItems() {
	h := s.cfg.Desktop
	if h == nil || h.OpenLoginItems == nil {
		return
	}
	if err := h.OpenLoginItems(); err != nil {
		s.host.ToastFor("Login Items couldn't be opened: "+err.Error(), kit.Failure, 0)
	}
}

// proxyDialog is the Proxy… dialog: one field for the URL, with Cancel and Ok.
type proxyDialog struct {
	dialog     kit.Dialog
	field      kit.TextField
	cancel, ok kit.Button
	focus      bool   // the field takes the keyboard at the next layout
	problem    string // why the last Ok was refused, shown under the field until the field changes
	saved      bool   // a password is kept for the URL the dialog opened with
}

// proxyHint is the field's placeholder.
const proxyHint = "http://host:8080"

// proxySavedHint is the line under the field while a password is kept for the proxy shown.
const proxySavedHint = "Its password is saved. Leave it out to keep it."

// proxyHintLine is the room for the line under the field, in dp: the 13 dp / 18 dp of a hint under a row
// (measurements 23.4) with 8 above it.
const (
	proxyHintGap  = 8
	proxyHintLine = 18
)

func (s *Shell) initDesktopSettings() {
	d := &s.desk.proxy
	d.cancel = kit.Button{Label: "Cancel"}
	d.ok = kit.Button{Kind: kit.Primary, Label: "Ok"}
	d.field.Placeholder = proxyHint
	d.dialog = kit.Dialog{
		Title: "Proxy", Body: s.layoutProxyDialog,
		Foot: []*kit.Button{&d.cancel, &d.ok}, Default: &d.ok,
	}
	s.noteFollowing(s.DesktopPrefs().Theme)
}

// withoutPassword is a proxy's URL as the dialog may show it. The preferences have the password until the host has
// moved it into the system's credential store, which may take the user's answer.
func withoutPassword(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.User == nil {
		return raw
	}
	if _, has := u.User.Password(); !has {
		return raw
	}
	u.User = url.User(u.User.Username())
	return u.String()
}

// openProxyDialog opens the dialog with the saved proxy in the field, selected, so that typing replaces it. The field
// never has the password: a line under it says when one is kept.
func (s *Shell) openProxyDialog() {
	d := &s.desk.proxy
	if d.dialog.IsOpen(&s.host) || s.host.Modal() {
		return
	}
	shown := withoutPassword(s.DesktopPrefs().Proxy)
	d.field.SetText(shown)
	d.problem, d.field.Invalid, d.focus = "", false, true
	h := s.cfg.Desktop
	d.saved = h != nil && h.ProxySaved != nil && h.ProxySaved(shown)
	d.dialog.Open(&s.host, &s.header.menu.Button)
}

// layoutProxyDialog is the dialog's body: the field, and under it what is wrong with it. Ok applies the URL
// through the hook, which says whether it is one; a refusal stays in the dialog and applies nothing. What was
// applied is written to the preferences, so that the next launch has it.
func (s *Shell) layoutProxyDialog(gtx layout.Context) layout.Dimensions {
	d, th := &s.desk.proxy, s.th
	if d.focus {
		d.focus = false
		d.field.Focus(gtx)
	}
	if d.field.Changed(gtx) {
		d.problem, d.field.Invalid = "", false
	}
	_, entered := d.field.Submitted(gtx)
	switch {
	case d.field.Escaped(gtx), d.cancel.Clicked(gtx):
		d.dialog.Close(&s.host)
	case d.ok.Clicked(gtx) || entered:
		keep := strings.TrimSpace(d.field.Text())
		var err error
		if h := s.cfg.Desktop; h != nil && h.SetProxy != nil {
			keep, err = h.SetProxy(keep)
		}
		if err != nil {
			d.problem, d.field.Invalid = err.Error(), true
			break
		}
		s.SetDesktopPrefs(func(p *DesktopPrefs) { p.Proxy = keep })
		d.dialog.Close(&s.host)
	}
	if !d.dialog.IsOpen(&s.host) {
		return layout.Dimensions{}
	}
	dp := gtx.Dp
	field := d.field.Layout(gtx, th, &s.focus).Size
	text, color := d.problem, th.Down
	if text == "" && d.saved {
		text, color = proxySavedHint, th.Muted
	}
	if text == "" {
		return layout.Dimensions{Size: field}
	}
	y := field.Y + dp(proxyHintGap)
	at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Max.Y)}
	hint := th.Wrapped(lgtx, text, kit.Small, color)
	at.Pop()
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, y+max(hint.Size.Y, dp(proxyHintLine)))}
}

// loginIcon and proxyIcon are the main menu's two rows' icons.
var (
	loginIcon = icons.Login
	proxyIcon = icons.Proxy
)
