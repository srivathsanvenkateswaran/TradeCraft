package shell

import (
	"context"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/market"
	"tradecraft/internal/state"
)

// Settings › Data is TradeCraft's own section of the Settings dialog, after TradingView's: the providers
// that take a key, grouped by asset class, each with what its key adds, its state, its fields with Save,
// Test and Remove, its quota and its terms; the daily logins of Upstox and Angel One; the SEC's contact;
// how much history is stored; and on the host the pairing code and the paired browsers (data design, "Keys:
// the settings screen" and "Pairing"). TradingView has no such screen, so it is drawn in its dialog's style
// (measurements 23.4): headings of 11 sp in capitals, rows of 50 dp around controls of 34, hints of 13 sp.
//
// Keys are typed on the host only. A page on another machine gets the rows with their keys masked and
// host false, and then draws no field and no button that writes: the server refuses them anyway
// (hostOnly). What is typed stays in its field until Save sends it, once, to Config.Sources; the answer
// has the key masked, and the field is emptied.
//
// The keys, the logins and the pairing are the process's, the section each tab's shell's: a shell asks for
// the rows when its dialog opens and when it is told that they changed (SourcesChanged), which the binary
// does for every shell after a change made in any of them.

// What the section says, in our words.
const (
	keysOnHostNote  = "Keys are added on the computer TradeCraft runs on, in its app or in a page opened there. This browser sees which are set."
	keysStayNote    = "Keys stay on this computer and go only to their own provider."
	sharedKeyNote   = "Another TradeCraft that uses this key shares its limits."
	personalUseNote = "This key is for personal use only."
	secNote         = "Sent to the SEC only, with TradeCraft's name, and never written to a log. Without it the SEC isn't asked."
	signUpLabel     = "Get a free key ↗"
	pasteLabel      = "Address the browser ended on"
	codeLabel       = "Today's code"
	waitingNote     = "Waiting for the login in your browser. If it ends on a page that can't be reached, paste that page's address here."
	storeLabel      = "Keep up to"
	storeNote       = "Bars that charts, replay and backtests loaded are kept in the data folder. The oldest unused go first when this is full."
	pairingNote     = "A browser on another machine opens this computer's address and asks for the code once."
	localOnlyNote   = "This app answers this computer only, so the code is of use only behind a proxy on it. To open TradeCraft from other machines, run tradecraft -host 0.0.0.0 on this data folder: the browsers paired there are listed here."
	noBrowsersNote  = "No browser is paired."
)

// networkFocus and storeFocus are what Shell.dataFocus is for the Network part and for the stored history,
// which are no provider's rows.
const (
	networkFocus = "\x00network"
	storeFocus   = "\x00store"
)

// The key store's backends, as internal/keys names them: the shell doesn't import it.
const (
	backendKeychain = "keychain"
	backendWindows  = "credential-manager"
	backendSecret   = "secret-service"
)

// Lengths of the section, in dp. The rows and headings are the dialog's (settings.go).
const (
	dataFieldWidth unit.Dp = 240 // a field or a select, at the pane's right edge (P)
	dataRowGap     unit.Dp = 20  // between two providers (P)
	dataLineGap    unit.Dp = 4   // between a row's lines of text (P)
	dataDot        unit.Dp = 8   // the state's dot (P)
	dataDotGap     unit.Dp = 6
	dataNameRow    unit.Dp = 28 // a provider's name and its state (P)
	dataQuotaBar   unit.Dp = 4  // the quota's bar: 4 high, corners 2 (P)
	dataButtonGap  unit.Dp = 8
	dataTextRow    unit.Dp = 28 // a field that is only shown (P)
)

// dataPoll is how often the rows are asked for while a login waits for the browser, and dataWait how long
// a row waits before it stops asking.
const (
	dataPoll = 3 * time.Second
	dataWait = 5 * time.Minute
)

// The default size of the bar store, in GB, when the state has none (state.BarStoreBytes' caller's 2).
const defaultStoreGB = 2.0

// SourcesBackend is what a SourcesData also has when it can say where the keys are kept: "keychain",
// "credential-manager", "secret-service" or "file", as /api/sources' backend.
type SourcesBackend interface {
	Backend(ctx context.Context) (string, error)
}

// SourcesLocal is what a SourcesData also has when it knows whether its server answers its own machine only,
// as the desktop app's does: the Network part then says so.
type SourcesLocal interface {
	LocalOnly() bool
}

// dataField is one field of a provider's key: a text field, or a select for a setting with choices.
type dataField struct {
	text   kit.TextField
	pick   kit.Select
	picked bool // the select was changed since the rows came
}

// dataRow is one provider's row and its controls.
type dataRow struct {
	row    market.SourceRow
	fields []*dataField

	signUp, save, test, remove, yes, no kit.Button
	login, finish, copyURI              kit.Button
	code                                kit.TextField // Angel One's code of the day, or the address Upstox's login ended on

	asking bool   // Remove was pressed and the question shows
	busy   string // what is under way, "Saving…"; "" when nothing is
	err    string // why the last action failed
	// waiting is a login that was started in the browser, until waitEnd of the window's time; waitFrom is
	// when the login it replaces ended, so that a new one is told from it.
	waiting  bool
	waitEnd  time.Time
	waitFrom time.Time
	host     bool // the section's, as of the rows

	y0, y1 int // where the row was drawn last, in the section
}

// dataPart is the rows of one asset class under their heading.
type dataPart struct {
	heading string
	rows    []*dataRow
}

// pairingPart is the host's Network part.
type pairingPart struct {
	shown    bool // the host answered with a code
	code     string
	expires  time.Time
	browsers []market.PairedBrowser
	revoke   map[string]*kit.Button
	y0, y1   int
}

// dataResult is what a goroutine of the section brings back for a frame to take.
type dataResult struct {
	id   string // the provider's, "" for the rows
	done func(d *dataSettings, s *Shell)
}

// dataSettings is Settings › Data of one shell.
type dataSettings struct {
	ctx      context.Context // ends with the shell
	mu       sync.Mutex
	results  []dataResult
	inflight atomic.Int32
	stale    atomic.Bool // SourcesChanged: the rows are asked for at the next frame

	asked   bool // the rows were asked for since the dialog opened
	loaded  bool
	err     string // why the rows couldn't be read
	host    bool
	backend string
	parts   []dataPart
	byID    map[string]*dataRow
	pair    pairingPart
	retry   kit.Button
	nextAsk time.Time // when a waiting login asks for the rows next

	origin image.Point // where the section starts in the dialog's body, as of the last frame

	storeGB  kit.TextField // the bar store's size
	storeWas float64
	storeY   int // where its part was drawn last, in the section
}

// groupHeadings are the asset classes' headings by /api/sources' groups, in the order they are shown.
var groupHeadings = []struct{ group, heading string }{
	{"us-stock", "US STOCKS"}, {"in-stock", "INDIA"}, {"forex", "FOREX"}, {"crypto", "CRYPTO"}, {"economics", "FUNDAMENTALS AND ECONOMICS"},
}

func init() {
	addSettingsSection(settingsSection{
		ID: dataSection, Name: "Data", Order: 90, Icon: icons.SettingsData,
		Shown: func(s *Shell) bool { return s.hasSources() },
		Open:  func(s *Shell) { s.sources.open(s) },
		Layout: func(s *Shell, gtx layout.Context, _ *chartSettingsDialog) layout.Dimensions {
			return s.sources.layout(s, gtx)
		},
		Closed: func(s *Shell) { s.sources.forget() },
		Dirty:  func(s *Shell) bool { _, ok := s.sources.storeSize(); return ok },
		Apply: func(s *Shell, st *state.State) {
			if gb, ok := s.sources.storeSize(); ok {
				if st.Settings == nil {
					st.Settings = &state.Settings{}
				}
				st.Settings.BarStoreGB = &gb
			}
		},
	})
}

// SourcesChanged says that a key, a login or the pairing changed: the section asks for its rows again at
// its next frame, which this asks for. The binary calls it for every shell after a change made in one of
// them, and the page for the server's "sources" event. It may be called on any goroutine.
func (s *Shell) SourcesChanged() {
	s.sources.stale.Store(true)
	s.cfg.Wake()
}

// open is the section's part of the dialog's opening: the rows are asked for, and the store's size read.
func (d *dataSettings) open(s *Shell) {
	d.asked = false
	d.storeWas = defaultStoreGB
	s.cfg.State.View(func(st *state.State) {
		if st.Settings != nil && st.Settings.BarStoreGB != nil {
			if gb := *st.Settings.BarStoreGB; gb > 0 && gb <= 1<<20 {
				d.storeWas = gb
			}
		}
	})
	d.storeGB = kit.TextField{Numeric: true, Width: settingsNumber}
	d.storeGB.SetText(strconv.FormatFloat(d.storeWas, 'f', -1, 64))
}

// forget empties every field of a key, a code or a pasted address, and closes the rows' questions: what was
// typed and not saved doesn't outlive the dialog.
func (d *dataSettings) forget() {
	for _, r := range d.byID {
		r.clear()
		r.code.SetText("")
		r.asking, r.err = false, ""
	}
}

// storeSize is the size in the field when it is one and differs from what the state has.
func (d *dataSettings) storeSize() (float64, bool) {
	gb, err := strconv.ParseFloat(strings.TrimSpace(d.storeGB.Text()), 64)
	if err != nil || !(gb > 0) || gb > 1<<20 || gb == d.storeWas {
		return 0, false
	}
	return gb, true
}

// idle is whether the section waits for nothing it asked for.
func (d *dataSettings) idle() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.inflight.Load() == 0 && len(d.results) == 0 && !d.stale.Load()
}

// run has fn work on a goroutine of its own and its result taken by a later frame.
func (d *dataSettings) run(s *Shell, id string, fn func(ctx context.Context) func(d *dataSettings, s *Shell)) {
	if d.ctx == nil {
		ctx, cancel := context.WithCancel(context.Background())
		d.ctx = ctx
		s.onClose(cancel)
	}
	ctx, wake := d.ctx, s.cfg.Wake
	d.inflight.Add(1)
	go func() {
		done := fn(ctx)
		d.mu.Lock()
		d.results = append(d.results, dataResult{id, done})
		d.inflight.Add(-1)
		d.mu.Unlock()
		wake()
	}()
}

// take applies what the goroutines brought.
func (d *dataSettings) take(s *Shell) {
	d.mu.Lock()
	results := d.results
	d.results = nil
	d.mu.Unlock()
	for _, r := range results {
		if row := d.byID[r.id]; row != nil {
			row.busy = ""
		}
		if r.done != nil {
			r.done(d, s)
		}
	}
}

// ask asks for the rows, the key store's backend and the pairing.
func (d *dataSettings) ask(s *Shell) {
	src := s.cfg.Sources
	d.asked = true
	d.stale.Store(false)
	d.run(s, "", func(ctx context.Context) func(*dataSettings, *Shell) {
		rows, host, err := src.Rows(ctx)
		backend := ""
		if b, ok := src.(SourcesBackend); ok && err == nil {
			backend, _ = b.Backend(ctx)
		}
		var pair pairingPart
		if host && err == nil {
			// The host's own: a page elsewhere is refused, and then has no Network part.
			code, expires, browsers, perr := src.Pairing(ctx)
			pair = pairingPart{shown: perr == nil && code != "", code: code, expires: expires, browsers: browsers}
		}
		return func(d *dataSettings, s *Shell) {
			if err != nil {
				if ctx.Err() == nil {
					d.err = err.Error()
				}
				return
			}
			d.setRows(rows, host, backend, pair)
		}
	})
}

// setRows puts an answer's rows in their parts. A row that was there keeps its controls, and with them
// what is typed in its fields.
func (d *dataSettings) setRows(rows []market.SourceRow, host bool, backend string, pair pairingPart) {
	d.loaded, d.err, d.host, d.backend = true, "", host, backend
	old := d.byID
	d.byID = make(map[string]*dataRow, len(rows))
	d.parts = d.parts[:0]
	part := func(heading string) *dataPart {
		for i := range d.parts {
			if d.parts[i].heading == heading {
				return &d.parts[i]
			}
		}
		d.parts = append(d.parts, dataPart{heading: heading})
		return &d.parts[len(d.parts)-1]
	}
	for _, g := range groupHeadings {
		for _, r := range rows {
			if r.Group == g.group {
				p := part(g.heading)
				p.rows = append(p.rows, d.rowFor(old[r.ID], r, host))
			}
		}
	}
	for _, r := range rows { // a group this version doesn't know
		if d.byID[r.ID] == nil {
			p := part("OTHER")
			p.rows = append(p.rows, d.rowFor(old[r.ID], r, host))
		}
	}
	if pair.revoke = d.pair.revoke; pair.revoke == nil {
		pair.revoke = map[string]*kit.Button{}
	}
	pair.y0, pair.y1 = d.pair.y0, d.pair.y1
	d.pair = pair
}

// rowFor is the row's controls with the answer's row in them.
func (d *dataSettings) rowFor(row *dataRow, r market.SourceRow, host bool) *dataRow {
	if row == nil || len(row.fields) != len(r.Fields) {
		row = &dataRow{}
		for range r.Fields {
			row.fields = append(row.fields, &dataField{})
		}
	}
	row.row, row.host = r, host
	for i, f := range r.Fields {
		c := row.fields[i]
		c.text.Secret, c.text.Placeholder, c.text.Width = f.Secret, f.Masked, dataFieldWidth
		if len(f.Options) > 0 && !c.picked {
			c.pick.Options = optionNames(f.Options)
			c.pick.Width = dataFieldWidth
			c.pick.Value = max(0, slices.Index(f.Options, f.Masked))
		}
	}
	if row.waiting && row.loggedIn(row.waitFrom) {
		row.waiting = false
	}
	d.byID[r.ID] = row
	return row
}

// optionNames is a setting's choices as the select lists them: the empty one is "None".
func optionNames(options []string) []string {
	out := make([]string, len(options))
	for i, o := range options {
		if out[i] = o; o == "" {
			out[i] = "None"
		}
	}
	return out
}

// set is whether the provider has a key.
func (r *dataRow) set() bool { return r.row.State != "" && r.row.State != "not-set" }

// editable is whether the row lays out fields and buttons that write: on the host only.
func (r *dataRow) editable() bool { return r.host }

// fieldFixed is whether the field's value comes from the environment or feeds.json, where this screen can't
// change it.
func fieldFixed(f market.SourceField) bool { return f.From == "env" || f.From == "feeds.json" }

// typed is the fields that were typed in or picked, by name.
func (r *dataRow) typed() map[string]string {
	out := map[string]string{}
	for i, f := range r.row.Fields {
		c := r.fields[i]
		switch {
		case fieldFixed(f):
		case len(f.Options) > 0:
			if c.picked && c.pick.Value >= 0 && c.pick.Value < len(f.Options) {
				out[f.Name] = f.Options[c.pick.Value]
			}
		default:
			if v := strings.TrimSpace(c.text.Text()); v != "" {
				out[f.Name] = v
			}
		}
	}
	return out
}

// clear empties the fields after their text was sent.
func (r *dataRow) clear() {
	for _, c := range r.fields {
		c.text.SetText("")
		c.picked = false
	}
}

// loggedIn is whether the row's daily login holds, and began after the one that ended at from.
func (r *dataRow) loggedIn(from time.Time) bool {
	l := r.row.Login
	return l != nil && l.Expires != nil && r.row.State != "expired" && l.Expires.After(from)
}

// stateWords is the row's state as it is shown, and its dot's colour; hollow is a dot that is only a ring.
func (r *dataRow) stateWords(s *Shell, now time.Time) (words string, col color.NRGBA, hollow bool) {
	th := s.th
	if r.busy != "" {
		return r.busy, th.Muted, true
	}
	switch r.row.State {
	case "works":
		if l := r.row.Login; l != nil && l.Expires != nil && l.Expires.After(now) {
			return "Logged in until " + clock(*l.Expires), th.Up, false
		}
		return "Works", th.Up, false
	case "refused":
		return "Refused", th.Down, false
	case "expired":
		return "Expired", amber, false
	case "resting":
		if r.row.Until != nil {
			return "Resting until " + clock(*r.row.Until), amber, false
		}
		return "Resting", amber, false
	case "not-tested":
		return "Not tested", amber, false
	}
	return "Not set", th.Muted, true
}

// clock is t as the section writes a time of day, in the local zone.
func clock(t time.Time) string { return t.Local().Format("15:04") }

// unreachedNote is what a row says when its key was stored and the test got no answer: the key isn't
// called wrong for it.
func unreachedNote(name string) string {
	return name + " didn't answer the test, so the key isn't known to work yet. The key is saved: test it again later."
}

// quota is the row's use against its limit, and how full it is, from 0 to 1; "" when nothing was asked.
func quota(u market.SourceUsage) (text string, part float64) {
	var day, month int
	for _, l := range u.Limits {
		if l.What != "requests" {
			continue
		}
		switch {
		case l.Per == 86400:
			day = l.N
		case l.Per >= 28*86400 && l.Per <= 31*86400:
			month = l.N
		}
	}
	switch {
	case day > 0 && u.Today > 0:
		return groupDigits(u.Today) + " of " + groupDigits(day) + " today", math.Min(1, float64(u.Today)/float64(day))
	case month > 0 && u.Month > 0:
		return groupDigits(u.Month) + " of " + groupDigits(month) + " this month", math.Min(1, float64(u.Month)/float64(month))
	case u.Today > 0:
		return groupDigits(u.Today) + " today", 0
	}
	return "", 0
}

// groupDigits is n with a comma between its thousands.
func groupDigits(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// backendNote says where the keys are kept, with the keychain's trade-off (data design, "Where keys live").
func backendNote(backend string) string {
	switch backend {
	case backendKeychain:
		return "They are kept in the login keychain, written through macOS's security tool: any program that runs as you can read them there without a prompt, as it could a file only you may read."
	case backendWindows:
		return "They are kept in the Credential Manager."
	case backendSecret:
		return "They are kept in the system's Secret Service."
	case "":
		return ""
	}
	return "They are kept in the data folder's secrets.json, which only your account may read."
}

// pairedWarning is the Network part's warning while browsers on other machines are paired: the providers
// whose keys are for personal use and have one, and Binance Vision's bars (data design, "Terms and
// attribution"). TradeCraft doesn't block it.
func (d *dataSettings) pairedWarning() string {
	var names []string
	for _, p := range d.parts {
		for _, r := range p.rows {
			if r.row.PersonalOnly && r.set() {
				names = append(names, r.row.Name)
			}
		}
	}
	keys := ""
	if len(names) > 0 {
		keys = "data from keys that are for personal use (" + strings.Join(names, ", ") + ") or "
	}
	return "Browsers on other machines are paired. Showing other people " + keys +
		"bars downloaded from Binance Vision may break those providers' terms. TradeCraft doesn't block it: the choice is yours."
}

// rowRect is where a provider's row, or the Network part, was drawn last, in the window.
func (d *dataSettings) rowRect(s *Shell, id string) (image.Rectangle, bool) {
	y0, y1 := 0, 0
	switch row := d.byID[id]; {
	case id == networkFocus && d.pair.shown:
		y0, y1 = d.pair.y0, d.pair.y1
	case row != nil:
		y0, y1 = row.y0, row.y1
	default:
		return image.Rectangle{}, false
	}
	dlg := &s.chartSettings.dialog
	at := dlg.BodyAt().Add(d.origin)
	return image.Rect(at.X, at.Y+y0, dlg.Rect().Max.X, at.Y+y1), true
}

// dataCol draws the section's lines one under the other.
type dataCol struct {
	gtx layout.Context // Max.X is the pane's width
	th  *kit.Theme
	y   int
}

func (c *dataCol) gap(v unit.Dp) { c.y += c.gtx.Dp(v) }

// text draws s over the pane's width, on as many lines as it needs.
func (c *dataCol) text(s string, st kit.TextStyle, col color.NRGBA) {
	if s == "" {
		return
	}
	at := op.Offset(image.Pt(0, c.y)).Push(c.gtx.Ops)
	c.y += c.th.Wrapped(c.gtx, s, st, col).Size.Y
	at.Pop()
}

// heading is a part's heading, as the dialog's (settings.go).
func (c *dataCol) heading(text string) {
	p := chartSettingsPane{gtx: c.gtx, th: c.th, y: c.y}
	p.heading(text)
	c.y = p.y
}

// buttons draws bs in a row of the dialog's row height, from the left, and returns nothing: the buttons
// keep their own clicks.
func (c *dataCol) buttons(bs ...*kit.Button) {
	if len(bs) == 0 {
		return
	}
	gtx := c.gtx
	row, x := gtx.Dp(settingsRow), 0
	for _, b := range bs {
		bg := gtx
		bg.Constraints = layout.Constraints{Max: image.Pt(max(0, gtx.Constraints.Max.X-x), gtx.Dp(settingsControl))}
		at := op.Offset(image.Pt(x, c.y+(row-gtx.Dp(settingsControl))/2)).Push(gtx.Ops)
		x += b.Layout(bg, c.th).Size.X + gtx.Dp(dataButtonGap)
		at.Pop()
	}
	c.y += row
}

// labelled draws a label at the left, on as many lines as it needs before the control's column, and
// control at the pane's right edge, width wide, in a row at least rowH high.
func (c *dataCol) labelled(label string, rowH, width unit.Dp, control func(gtx layout.Context) layout.Dimensions) {
	gtx := c.gtx
	w := min(gtx.Dp(width), gtx.Constraints.Max.X)
	lg := gtx
	lg.Constraints = layout.Constraints{Max: image.Pt(max(0, gtx.Constraints.Max.X-w-gtx.Dp(settingsLabelGap)), 1<<20)}
	m := op.Record(gtx.Ops)
	ld := c.th.Wrapped(lg, label, kit.Roomy, c.th.Text)
	lab := m.Stop()
	cg := gtx
	cg.Constraints = layout.Constraints{Max: image.Pt(w, gtx.Dp(settingsControl))}
	m = op.Record(gtx.Ops)
	cd := control(cg)
	ctl := m.Stop()
	row := max(gtx.Dp(rowH), ld.Size.Y+gtx.Dp(16), cd.Size.Y)
	at := op.Offset(image.Pt(0, c.y+(row-ld.Size.Y)/2)).Push(gtx.Ops)
	lab.Add(gtx.Ops)
	at.Pop()
	at = op.Offset(image.Pt(gtx.Constraints.Max.X-w, c.y+(row-cd.Size.Y)/2)).Push(gtx.Ops)
	ctl.Add(gtx.Ops)
	at.Pop()
	c.y += row
}

// layout draws the section and returns its height.
func (d *dataSettings) layout(s *Shell, gtx layout.Context) layout.Dimensions {
	d.take(s)
	if (!d.asked || d.stale.Load()) && d.inflight.Load() == 0 {
		d.ask(s)
	}
	th := s.th
	c := &dataCol{gtx: gtx, th: th}
	d.origin = image.Pt(gtx.Dp(settingsPaneX), gtx.Dp(settingsPanePad))
	if d.retry.Clicked(gtx) {
		d.err = ""
		d.ask(s)
	}
	switch {
	case d.err != "" && !d.loaded:
		c.text("The keys couldn't be read: "+d.err, kit.Body, th.Down)
		d.retry.Label = "Try again"
		c.buttons(&d.retry)
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, c.y)}
	case !d.loaded:
		c.text("Reading the keys…", kit.Body, th.Muted)
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, c.y)}
	}
	now := s.cfg.Now()
	d.poll(s, gtx)
	if d.err != "" {
		c.text("The keys couldn't be read again: "+d.err, kit.Body, th.Down)
		c.gap(dataLineGap)
	}
	if !d.host {
		c.text(keysOnHostNote, kit.Body, th.Muted)
		c.gap(settingsBreak)
	}
	for i, p := range d.parts {
		if i > 0 {
			c.gap(settingsBreak)
		}
		c.heading(p.heading)
		for j, r := range p.rows {
			if j > 0 {
				c.gap(dataRowGap)
			}
			r.y0 = c.y
			d.layoutRow(s, c, r, now)
			r.y1 = c.y
		}
	}
	c.gap(settingsBreak)
	c.text(keysStayNote, kit.Body, th.Muted)
	if d.host {
		c.text(backendNote(d.backend), kit.Body, th.Muted)
	}

	c.gap(settingsBreak)
	d.storeY = c.y
	c.heading("STORED HISTORY")
	c.labelled(storeLabel, settingsRow, settingsNumber+settingsUnitGap+30, func(gtx layout.Context) layout.Dimensions {
		p := chartSettingsPane{gtx: gtx, th: th}
		d.storeGB.Changed(gtx)
		return p.number(gtx, &d.storeGB, &s.focus, "GB")
	})
	c.text(storeNote, kit.Body, th.Muted)

	if d.pair.shown {
		c.gap(settingsBreak)
		d.pair.y0 = c.y
		d.layoutPairing(s, c, now)
		d.pair.y1 = c.y
	}

	// A link elsewhere asked for a provider's row: it goes to the top of what the card shows.
	if focus := s.dataFocus; focus != "" {
		if r, ok := d.byID[focus]; ok {
			s.chartSettings.dialog.ScrollTo(gtx.Dp(settingsPanePad) + r.y0 - gtx.Dp(settingsBreak))
		} else if focus == networkFocus && d.pair.shown {
			s.chartSettings.dialog.ScrollTo(gtx.Dp(settingsPanePad) + d.pair.y0)
		} else if focus == storeFocus {
			s.chartSettings.dialog.ScrollTo(gtx.Dp(settingsPanePad) + d.storeY)
		}
		s.dataFocus = ""
		gtx.Execute(op.InvalidateCmd{})
	}
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, c.y)}
}

// poll asks for the rows again while a login waits for the browser to come back to the host, every
// dataPoll, and gives a login up after dataWait. It goes by the window's time, which a frame has.
func (d *dataSettings) poll(s *Shell, gtx layout.Context) {
	now, waiting := gtx.Now, false
	for _, r := range d.byID {
		if r.waiting && r.waitEnd.IsZero() {
			r.waitEnd = now.Add(dataWait)
		}
		if r.waiting && !now.Before(r.waitEnd) {
			r.waiting = false
		}
		waiting = waiting || r.waiting
	}
	if !waiting {
		d.nextAsk = time.Time{}
		return
	}
	if d.nextAsk.IsZero() {
		d.nextAsk = now.Add(dataPoll)
	}
	if !now.Before(d.nextAsk) && d.inflight.Load() == 0 {
		d.nextAsk = now.Add(dataPoll)
		d.ask(s)
	}
	gtx.Execute(op.InvalidateCmd{At: d.nextAsk})
}

// layoutRow reads a row's controls and draws it.
func (d *dataSettings) layoutRow(s *Shell, c *dataCol, r *dataRow, now time.Time) {
	gtx, th, row := c.gtx, c.th, &r.row
	d.rowEvents(s, gtx, r)

	// The name, and at the right the state: a dot and its words.
	words, col, hollow := r.stateWords(s, now)
	nameH := gtx.Dp(dataNameRow)
	size := th.Measure(gtx, row.Name, kit.Heavy)
	at := op.Offset(image.Pt(0, c.y+(nameH-size.Y)/2)).Push(gtx.Ops)
	th.Label(gtx, row.Name, kit.Heavy, th.Text)
	at.Pop()
	ws := th.Measure(gtx, words, kit.Body)
	wx := gtx.Constraints.Max.X - ws.X
	at = op.Offset(image.Pt(wx, c.y+(nameH-ws.Y)/2)).Push(gtx.Ops)
	th.Label(gtx, words, kit.Body, th.Text)
	at.Pop()
	dot := gtx.Dp(dataDot)
	dr := image.Rect(0, 0, dot, dot).Add(image.Pt(wx-gtx.Dp(dataDotGap)-dot, c.y+(nameH-dot)/2))
	if hollow {
		kit.Border(gtx, dr, dot/2, col)
	} else {
		kit.Fill(gtx, dr, dot/2, col)
	}
	c.y += nameH
	c.text(row.Adds, kit.Body, th.Muted)

	edit := r.editable()
	if edit && !r.set() && row.SignUp != "" {
		r.signUp.Label, r.signUp.Size = signUpLabel, kit.Compact
		c.gap(dataLineGap)
		bg := gtx
		at := op.Offset(image.Pt(0, c.y)).Push(gtx.Ops)
		c.y += r.signUp.Layout(bg, th).Size.Y
		at.Pop()
	}
	c.gap(dataLineGap)

	// The fields: to type in on the host, and as they are, masked, anywhere else.
	for i, f := range row.Fields {
		ctl := r.fields[i]
		switch {
		case !edit || fieldFixed(f):
			if f.Masked == "" && !edit {
				continue
			}
			value := f.Masked
			if value == "" {
				value = "Not set"
			}
			c.labelled(f.Label, dataTextRow, dataFieldWidth, func(gtx layout.Context) layout.Dimensions {
				return th.Label(gtx, value, kit.Roomy, th.Muted)
			})
			switch {
			case f.From == "env" && edit:
				c.text("Set by the variable "+f.Env+", which wins over a key stored here.", kit.Body, th.Muted)
			case f.From == "feeds.json" && edit:
				c.text("From data/feeds.json: change it there.", kit.Body, th.Muted)
			}
		case len(f.Options) > 0:
			c.labelled(f.Label, settingsRow, dataFieldWidth, func(gtx layout.Context) layout.Dimensions {
				return ctl.pick.Layout(gtx, th)
			})
		default:
			c.labelled(f.Label, settingsRow, dataFieldWidth, func(gtx layout.Context) layout.Dimensions {
				return ctl.text.Layout(gtx, th, &s.focus)
			})
		}
	}
	if row.ID == "sec" {
		c.text(secNote, kit.Body, th.Muted)
	}

	// The daily login.
	login := row.Login
	if login != nil && login.Kind == "browser" && login.Redirect != "" {
		c.text("Redirect URI to register in your "+row.Name+" app: "+login.Redirect, kit.Body, th.Muted)
		c.gap(dataLineGap)
	}
	if edit && login != nil && r.set() {
		switch {
		case login.Kind == "code":
			r.code.Width = dataFieldWidth
			c.labelled(codeLabel, settingsRow, dataFieldWidth, func(gtx layout.Context) layout.Dimensions {
				return r.code.Layout(gtx, th, &s.focus)
			})
		case r.waiting:
			c.text(waitingNote, kit.Body, th.Muted)
			r.code.Width = dataFieldWidth
			c.labelled(pasteLabel, settingsRow, dataFieldWidth, func(gtx layout.Context) layout.Dimensions {
				return r.code.Layout(gtx, th, &s.focus)
			})
		}
	}

	// The buttons.
	if edit {
		busy := r.busy != ""
		var bs []*kit.Button
		add := func(b *kit.Button, label string, kind kit.ButtonKind) {
			b.Label, b.Kind, b.Disabled = label, kind, busy
			bs = append(bs, b)
		}
		typed := len(r.typed()) > 0
		switch {
		case r.asking:
			c.text("Remove "+row.Name+"'s key from this computer, and the data it fetched?", kit.Body, th.Text)
			add(&r.yes, "Remove", kit.Danger)
			add(&r.no, "Keep", kit.Plain)
		default:
			if login != nil && r.set() {
				switch {
				case login.Kind == "code":
					add(&r.login, "Log in", kit.Primary)
				case r.waiting:
					add(&r.finish, "Finish login", kit.Primary)
				case login.Expires != nil:
					add(&r.login, "Log in again", kit.Plain)
				default:
					add(&r.login, "Log in", kit.Plain)
				}
				if login.Kind == "browser" && s.cfg.CopyText != nil {
					add(&r.copyURI, "Copy the address", kit.Plain)
				}
			}
			if typed || !r.set() {
				add(&r.save, "Save", kit.Primary)
				r.save.Disabled = busy || !typed
			} else {
				add(&r.test, "Test", kit.Plain)
			}
			if r.removable() {
				add(&r.remove, "Remove", kit.Plain)
			}
		}
		c.buttons(bs...)
	}

	// What came of the last action, and what the provider said of the key.
	if r.err != "" {
		c.text(r.err, kit.Body, th.Down)
		c.gap(dataLineGap)
	}
	switch row.State {
	case "not-tested":
		if row.Message != "" {
			c.text(unreachedNote(row.Name), kit.Body, th.Text)
			c.text(row.Message, kit.Body, th.Muted)
			c.gap(dataLineGap)
		}
	case "refused", "expired", "resting":
		if row.Message != "" {
			c.text(row.Message, kit.Body, th.Muted)
			c.gap(dataLineGap)
		}
	}

	// The quota, and the terms.
	if text, part := quota(row.Usage); text != "" {
		c.text(text, kit.Body, th.Text)
		if part > 0 {
			h := gtx.Dp(dataQuotaBar)
			track := image.Rect(0, c.y+gtx.Dp(2), gtx.Constraints.Max.X, c.y+gtx.Dp(2)+h)
			kit.Fill(gtx, track, h/2, th.Border)
			fill := track
			fill.Max.X = max(h, int(float64(track.Dx())*part))
			col := th.Accent
			if part >= 0.9 {
				col = amber
			}
			kit.Fill(gtx, fill, h/2, col)
			c.y = track.Max.Y + gtx.Dp(dataLineGap)
		}
	}
	if row.PerKey {
		c.text(sharedKeyNote, kit.Body, th.Muted)
	}
	if row.PersonalOnly {
		c.text(personalUseNote, kit.Body, th.Muted)
	}
	c.text(row.Attribution, kit.Body, th.Muted)
}

// removable is whether Remove has something to take out: a field this screen stored.
func (r *dataRow) removable() bool {
	if !r.set() {
		return false
	}
	return slices.ContainsFunc(r.row.Fields, func(f market.SourceField) bool { return f.Masked != "" && !fieldFixed(f) })
}

// rowEvents reads a row's buttons and fields and starts what they ask for.
func (d *dataSettings) rowEvents(s *Shell, gtx layout.Context, r *dataRow) {
	src, id, name := s.cfg.Sources, r.row.ID, r.row.Name
	for i, f := range r.row.Fields {
		c := r.fields[i]
		if len(f.Options) > 0 {
			if c.pick.Changed(gtx) {
				c.picked = true
			}
			continue
		}
		c.text.Changed(gtx)
		if _, ok := c.text.Submitted(gtx); ok && r.editable() && r.busy == "" {
			d.save(s, r)
		}
	}
	r.code.Changed(gtx)
	submitted := false
	if _, ok := r.code.Submitted(gtx); ok {
		submitted = true
	}
	if !r.editable() {
		return
	}
	if r.signUp.Clicked(gtx) && s.cfg.OpenURL != nil {
		s.cfg.OpenURL(r.row.SignUp)
	}
	if r.copyURI.Clicked(gtx) && r.row.Login != nil && s.cfg.CopyText != nil {
		if s.cfg.CopyText(r.row.Login.Redirect) {
			s.Toast("Address copied", kit.Info, 0)
		}
	}
	if r.busy != "" {
		return
	}
	// with runs an action that answers the row.
	with := func(busy string, fn func(ctx context.Context) (market.SourceRow, error), after func(r *dataRow)) {
		r.busy, r.err = busy, ""
		d.run(s, id, func(ctx context.Context) func(*dataSettings, *Shell) {
			row, err := fn(ctx)
			return func(d *dataSettings, s *Shell) {
				r := d.byID[id]
				if r == nil {
					return
				}
				if err != nil {
					if ctx.Err() == nil {
						r.err = err.Error()
					}
					return
				}
				if row.ID == id {
					d.rowFor(r, row, d.host)
				}
				if after != nil {
					after(r)
				}
			}
		})
	}
	loginClicked, finishClicked := r.login.Clicked(gtx), r.finish.Clicked(gtx)
	byCode := r.row.Login != nil && r.row.Login.Kind == "code"
	switch {
	case r.save.Clicked(gtx):
		d.save(s, r)
	case r.test.Clicked(gtx):
		with("Testing…", func(ctx context.Context) (market.SourceRow, error) { return src.Test(ctx, id) }, nil)
	case r.remove.Clicked(gtx):
		r.asking, r.err = true, ""
	case r.no.Clicked(gtx):
		r.asking = false
	case r.yes.Clicked(gtx):
		r.asking = false
		with("Removing…", func(ctx context.Context) (market.SourceRow, error) {
			if id == "sec" {
				return market.SourceRow{}, src.SetContact(ctx, "")
			}
			return market.SourceRow{}, src.Remove(ctx, id)
		}, func(r *dataRow) {
			r.clear()
			r.waiting = false
			d.stale.Store(true) // the row as it is without its key
		})
	case finishClicked, submitted && r.waiting, loginClicked && byCode, submitted && byCode:
		answer := strings.TrimSpace(r.code.Text())
		if answer == "" {
			r.err = "Type today's code from your authenticator app first."
			if r.waiting {
				r.err = "Paste the address the browser ended on first."
			}
			break
		}
		// It works once: the field is emptied whatever comes of it.
		r.code.SetText("")
		with("Logging in…", func(ctx context.Context) (market.SourceRow, error) {
			_, row, err := src.Login(ctx, id, answer)
			return row, err
		}, func(r *dataRow) { r.waiting = false })
	case loginClicked:
		from := time.Time{}
		if l := r.row.Login; l != nil && l.Expires != nil {
			from = *l.Expires
		}
		r.busy, r.err = "Opening "+name+"…", ""
		d.run(s, id, func(ctx context.Context) func(*dataSettings, *Shell) {
			url, row, err := src.Login(ctx, id, "")
			return func(d *dataSettings, s *Shell) {
				r := d.byID[id]
				switch {
				case r == nil:
				case err != nil:
					if ctx.Err() == nil {
						r.err = err.Error()
					}
				case url != "":
					if s.cfg.OpenURL != nil {
						s.cfg.OpenURL(url)
					}
					r.waiting, r.waitFrom, r.waitEnd = true, from, time.Time{}
				case row.ID == id:
					d.rowFor(r, row, d.host)
				}
			}
		})
	}
}

// save sends what is typed in the row's fields, once: the SEC's contact through its own call, any other
// provider's fields through Set, whose answer is the row after the server tried the key.
func (d *dataSettings) save(s *Shell, r *dataRow) {
	src, id := s.cfg.Sources, r.row.ID
	fields := r.typed()
	if len(fields) == 0 {
		return
	}
	r.busy, r.err = "Saving…", ""
	d.run(s, id, func(ctx context.Context) func(*dataSettings, *Shell) {
		var row market.SourceRow
		var err error
		if id == "sec" {
			err = src.SetContact(ctx, fields["contact"])
		} else {
			row, err = src.Set(ctx, id, fields)
		}
		return func(d *dataSettings, s *Shell) {
			r := d.byID[id]
			if r == nil {
				return
			}
			if err != nil {
				if ctx.Err() == nil {
					r.err = err.Error()
				}
				return
			}
			r.clear()
			if row.ID == id {
				d.rowFor(r, row, d.host)
			} else {
				d.stale.Store(true)
			}
		}
	})
}

// layoutPairing draws the host's Network part: the code that pairs the next browser and when it ends, the
// paired browsers with Revoke, and the terms' warning while there are any.
func (d *dataSettings) layoutPairing(s *Shell, c *dataCol, now time.Time) {
	gtx, th, p := c.gtx, c.th, &d.pair
	src := s.cfg.Sources
	for _, b := range p.browsers {
		btn := p.revoke[b.ID]
		if btn == nil {
			btn = &kit.Button{Label: "Revoke", Size: kit.Compact}
			p.revoke[b.ID] = btn
		}
		if btn.Clicked(gtx) && !btn.Disabled {
			btn.Disabled = true
			id := b.ID
			d.run(s, "", func(ctx context.Context) func(*dataSettings, *Shell) {
				err := src.Revoke(ctx, id)
				return func(d *dataSettings, s *Shell) {
					delete(d.pair.revoke, id)
					if err != nil && ctx.Err() == nil {
						s.Toast("Couldn't revoke the browser: "+err.Error(), kit.Failure, 0)
					}
					d.stale.Store(true)
				}
			})
		}
	}
	c.heading("NETWORK")
	c.labelled("Pairing code", settingsRow, dataFieldWidth, func(gtx layout.Context) layout.Dimensions {
		code := th.Label(gtx, p.code, kit.Heavy, th.Text)
		if p.expires.IsZero() {
			return code
		}
		at := op.Offset(image.Pt(code.Size.X+gtx.Dp(12), 0)).Push(gtx.Ops)
		until := th.Label(gtx, "until "+clock(p.expires), kit.Roomy, th.Muted)
		at.Pop()
		return layout.Dimensions{Size: image.Pt(code.Size.X+gtx.Dp(12)+until.Size.X, max(code.Size.Y, until.Size.Y))}
	})
	if l, ok := src.(SourcesLocal); ok && l.LocalOnly() {
		c.text(localOnlyNote, kit.Body, th.Muted)
	} else {
		c.text(pairingNote, kit.Body, th.Muted)
	}
	c.gap(dataLineGap)
	if len(p.browsers) == 0 {
		c.text(noBrowsersNote, kit.Body, th.Muted)
		return
	}
	for _, b := range p.browsers {
		seen := "not seen yet"
		if !b.LastSeen.IsZero() {
			seen = "last seen " + clock(b.LastSeen)
			if now.Sub(b.LastSeen) > 20*time.Hour {
				seen = "last seen " + b.LastSeen.Local().Format("2 Jan 15:04")
			}
		}
		name := b.Name
		if name == "" {
			name = "A browser"
		}
		rowH := gtx.Dp(settingsRow)
		ns := th.Measure(gtx, name, kit.Roomy)
		at := op.Offset(image.Pt(0, c.y+rowH/2-ns.Y)).Push(gtx.Ops)
		th.Label(gtx, name, kit.Roomy, th.Text)
		at.Pop()
		at = op.Offset(image.Pt(0, c.y+rowH/2)).Push(gtx.Ops)
		th.Label(gtx, seen, kit.Body, th.Muted)
		at.Pop()
		btn := p.revoke[b.ID]
		m := op.Record(gtx.Ops)
		bs := btn.Layout(gtx, th).Size
		call := m.Stop()
		at = op.Offset(image.Pt(gtx.Constraints.Max.X-bs.X, c.y+(rowH-bs.Y)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		at.Pop()
		c.y += rowH
	}
	c.gap(dataLineGap)
	c.text(d.pairedWarning(), kit.Body, th.Text)
}
