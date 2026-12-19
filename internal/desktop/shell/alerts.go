package shell

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"tradecraft/internal/desktop/kit"
)

// Alerts in the shell. The alerts and their log are the server's, as /api/alerts has them
// (Config.Alerts): the shell keeps each as the JSON it came as and types only what it shows, so that a
// field it doesn't know goes back untouched in an edit, and an edit sends only the keys that changed.
//
// The list is the shell's, not a chart's. Answers and fired events arrive on other goroutines: they go
// into an inbox under a mutex and the next frame takes them (takeAlerts), as a chart's live bars are
// taken. A hidden tab's inbox fills and asks for no frame.

// alertView is an alert as the shell shows it.
type alertView struct {
	ID, Symbol, Watchlist, TF, Name, Message, Trigger string
	// Status is "active", or why it isn't: "stopped" by the user, "triggered" (a Once only alert that
	// fired), "expired" or "stale" (the engine's stopReason).
	Status     string
	Active     bool
	Match      string // "any" on an alert of today's browser version that fires on any of its conditions
	Conds      []alertCond
	Expires    time.Time // zero for open-ended
	HasExpiry  bool      // the alert has the key, as every alert the dialog made has
	NextReport bool      // the engine's expires "nextReport": the alert stops after the next report
	Fired      int
	LastFired  time.Time
	Created    time.Time
	Webhook    string // notify's, or the one today's browser version writes
	Error      string // why the last check couldn't judge it
	Notify     json.RawMessage
	Indicators json.RawMessage
	Raw        json.RawMessage
}

// alertCond is one condition: left, an operator and right, with a channel's other bound and a moving
// operator's bars; or an earnings alert's figure, when and value.
type alertCond struct {
	Left, Right, Right2 json.RawMessage
	Op                  string
	Bars                int
	Figure, When        string // "eps" or "revenue"; "published", "beats", "misses", "greater", "less"
	Value               float64
}

// alertEvent is a line of the log: a fire, or the engine turning an alert off.
type alertEvent struct {
	ID, AlertID, Symbol, TF, Text, StopReason, Webhook string
	Price                                              float64
	At                                                 time.Time
	Raw                                                json.RawMessage
}

// rawObj is a JSON object with its keys in their order, each value as it was written.
type rawObj struct {
	keys []string
	vals map[string]json.RawMessage
}

// parseObj reads raw's top level; something that isn't an object is an empty one.
func parseObj(raw json.RawMessage) rawObj {
	o := rawObj{vals: map[string]json.RawMessage{}}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return o
	}
	for dec.More() {
		t, err := dec.Token()
		k, ok := t.(string)
		if err != nil || !ok {
			break
		}
		var v json.RawMessage
		if dec.Decode(&v) != nil {
			break
		}
		if _, dup := o.vals[k]; !dup {
			o.keys = append(o.keys, k)
		}
		o.vals[k] = v
	}
	return o
}

// setRaw puts v under k, at the end when the key is new.
func (o *rawObj) setRaw(k string, v json.RawMessage) {
	if _, ok := o.vals[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.vals[k] = v
}

// set is setRaw of v as JSON.
func (o *rawObj) set(k string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	o.setRaw(k, b)
}

// drop takes k out.
func (o *rawObj) drop(k string) {
	if _, ok := o.vals[k]; ok {
		delete(o.vals, k)
		o.keys = slices.DeleteFunc(o.keys, func(x string) bool { return x == k })
	}
}

func (o rawObj) has(k string) bool { _, ok := o.vals[k]; return ok }

// str is the string under k, "" for anything else.
func (o rawObj) str(k string) string {
	var s string
	json.Unmarshal(o.vals[k], &s)
	return s
}

// num is the number under k, 0 for anything else.
func (o rawObj) num(k string) float64 {
	var f float64
	json.Unmarshal(o.vals[k], &f)
	return f
}

// bytes is the object as JSON.
func (o rawObj) bytes() json.RawMessage {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		b.Write(kb)
		b.WriteByte(':')
		b.Write(compactJSON(o.vals[k]))
	}
	b.WriteByte('}')
	return b.Bytes()
}

// compactJSON is raw without the spaces between its tokens; raw itself when it isn't JSON.
func compactJSON(raw json.RawMessage) []byte {
	var b bytes.Buffer
	if json.Compact(&b, raw) != nil {
		return raw
	}
	return b.Bytes()
}

// isNull is whether raw is absent or JSON's null.
func isNull(raw json.RawMessage) bool {
	t := bytes.TrimSpace(raw)
	return len(t) == 0 || string(t) == "null"
}

// alertTime reads a time as the engine writes it; zero for anything else.
func alertTime(raw json.RawMessage) time.Time {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// readCond reads one condition's object.
func readCond(o rawObj) alertCond {
	c := alertCond{Left: o.vals["left"], Right: o.vals["right"], Right2: o.vals["right2"], Op: o.str("op"),
		Bars: int(o.num("bars")), Figure: o.str("figure"), When: o.str("when"), Value: o.num("value")}
	if isNull(c.Right2) {
		c.Right2 = nil
	}
	return c
}

// readAlert types what the shell shows of an alert. The conditions are the engine's (alerts.ConditionsOf):
// the list when it has any, else the alert's own left, op and right, as today's browser version writes one.
func readAlert(raw json.RawMessage) alertView {
	o := parseObj(raw)
	a := alertView{
		ID: o.str("id"), Symbol: o.str("symbol"), Watchlist: o.str("watchlist"), TF: o.str("tf"), Name: o.str("name"),
		Message: o.str("message"), Trigger: o.str("trigger"), Match: o.str("match"), Fired: int(o.num("fired")),
		LastFired: alertTime(o.vals["lastFiredAt"]), Created: alertTime(o.vals["createdAt"]), Error: o.str("error"),
		Notify: o.vals["notify"], Indicators: o.vals["indicators"], Raw: raw,
	}
	json.Unmarshal(o.vals["active"], &a.Active)
	switch reason := o.str("stopReason"); {
	case a.Active:
		a.Status = "active"
	case reason == "triggered" || reason == "expired" || reason == "stale":
		a.Status = reason
	default:
		a.Status = "stopped"
	}
	a.HasExpiry = o.has("expires")
	if o.str("expires") == "nextReport" {
		a.NextReport = true
	} else {
		a.Expires = alertTime(o.vals["expires"])
	}
	a.Webhook = parseObj(a.Notify).str("webhook")
	if a.Webhook == "" {
		a.Webhook = o.str("webhook")
	}
	var conds []json.RawMessage
	if json.Unmarshal(o.vals["conditions"], &conds); len(conds) > 0 {
		for _, c := range conds {
			a.Conds = append(a.Conds, readCond(parseObj(c)))
		}
	} else {
		a.Conds = []alertCond{readCond(o)}
	}
	return a
}

// readEvent types a line of the log.
func readEvent(raw json.RawMessage) alertEvent {
	o := parseObj(raw)
	return alertEvent{ID: o.str("id"), AlertID: o.str("alertId"), Symbol: o.str("symbol"), TF: o.str("tf"), Text: o.str("text"),
		StopReason: o.str("stopReason"), Webhook: o.str("webhook"), Price: o.num("price"), At: alertTime(o.vals["at"]), Raw: raw}
}

// alertPatch is the keys of now whose values aren't was's, as a PATCH of the alert: nil when there are
// none. A key that now lacks isn't in it: a PATCH takes nothing away.
func alertPatch(was, now json.RawMessage) json.RawMessage {
	a, b := parseObj(was), parseObj(now)
	p := rawObj{vals: map[string]json.RawMessage{}}
	for _, k := range b.keys {
		if old, ok := a.vals[k]; ok && bytes.Equal(compactJSON(old), compactJSON(b.vals[k])) {
			continue
		}
		p.setRaw(k, b.vals[k])
	}
	if len(p.keys) == 0 {
		return nil
	}
	return p.bytes()
}

// alertsState is what a shell keeps of the alerts: the list and the log as of the last answer, and the
// inbox the answers and the fired events wait in for the next frame. The dialog, the page, the lines and
// the toasts keep theirs here too, each in its file.
type alertsState struct {
	list   []alertView
	log    []alertEvent
	loaded bool   // the list was answered once
	rev    uint64 // counts the list's and the log's changes, for what is made of them
	// loading is whether a request for the list is out, and reload whether another was wanted meanwhile.
	loading, reload bool
	// held is the fired events of alerts the list didn't have yet, whose toasts wait for the list that
	// says whether they want one.
	held []json.RawMessage

	mu      sync.Mutex
	inbox   []func(s *Shell) // run in the next frame, in order
	pending atomic.Int32     // requests whose answer isn't in the inbox yet
	has     atomic.Int32     // how many alerts and log lines the shell has, for a goroutine to read
	ctx     context.Context
	cancel  context.CancelFunc

	dialog alertDialog
	page   alertsPage
	lines  alertLineState
	toasts alertToasts
	entry  alertEntries
	sect   alertSection
	del    alDelete
}

// alertStates is each shell's alerts. A shell's is made when it is first asked for and goes with the shell
// (its init gives onClose the removal), so that the Shell itself needs no field for it.
var alertStates sync.Map // *Shell to *alertsState

// alertsOf is s's alerts.
func (s *Shell) alertsOf() *alertsState {
	if v, ok := alertStates.Load(s); ok {
		return v.(*alertsState)
	}
	st := &alertsState{}
	st.ctx, st.cancel = context.WithCancel(context.Background())
	v, _ := alertStates.LoadOrStore(s, st)
	return v.(*alertsState)
}

func init() {
	addShellInit("alerts", func(s *Shell) {
		if !s.hasAlerts() {
			return
		}
		st := s.alertsOf()
		s.onClose(func() {
			st.cancel()
			alertStates.Delete(s)
		})
		s.onClose(s.cfg.Alerts.Fired(func(ev json.RawMessage) {
			// A hidden tab shows no toast for it, now or when it is shown again: the log has it.
			hidden := s.Hidden()
			st.post(s, func(s *Shell) { s.alertFired(ev, hidden) })
		}))
		if w, ok := s.cfg.Alerts.(alLogWatcher); ok {
			// The log was emptied, in this window or elsewhere: every shell shows it empty.
			s.onClose(w.LogCleared(func() {
				st.post(s, func(s *Shell) {
					st := s.alertsOf()
					st.log = st.log[:0]
					st.rev++
				})
			}))
		}
		s.loadAlerts()
	})
}

// post has fn run in the shell's next frame.
func (st *alertsState) post(s *Shell, fn func(s *Shell)) {
	st.mu.Lock()
	st.inbox = append(st.inbox, fn)
	st.mu.Unlock()
	s.cfg.Wake()
}

// askAlerts runs req on a goroutine of its own, and then, in the shell's next frame, which it asks for. A
// request of a closed shell is dropped.
func (s *Shell) askAlerts(req func(ctx context.Context) func(s *Shell)) {
	s.askAlertsQuietly(func(ctx context.Context) (func(*Shell), bool) { return req(ctx), true })
}

// askAlertsQuietly is askAlerts for a request that says whether its answer is worth a frame: one that
// changes nothing on screen waits for the window's next frame, whenever that is.
func (s *Shell) askAlertsQuietly(req func(ctx context.Context) (then func(s *Shell), wake bool)) {
	st := s.alertsOf()
	st.pending.Add(1)
	go func() {
		then, wake := req(st.ctx)
		if st.ctx.Err() == nil && then != nil {
			st.mu.Lock()
			st.inbox = append(st.inbox, then)
			st.mu.Unlock()
		}
		st.pending.Add(-1)
		if wake {
			s.cfg.Wake()
		}
	}()
}

// takeAlerts runs what the inbox has, in a frame.
func (s *Shell) takeAlerts() {
	if !s.hasAlerts() {
		return
	}
	st := s.alertsOf()
	st.mu.Lock()
	in := st.inbox
	st.inbox = nil
	st.mu.Unlock()
	for _, fn := range in {
		fn(s)
	}
	st.has.Store(int32(len(st.list) + len(st.log)))
}

// loadAlerts asks for the list and the log. One request is under way at a time: a second one while the
// first is out is made when that one's answer is in, so that the answer taken last was also asked last,
// and an older list never takes a newer one's place.
func (s *Shell) loadAlerts() {
	if !s.hasAlerts() {
		return
	}
	st := s.alertsOf()
	if st.loading {
		st.reload = true
		return
	}
	st.loading = true
	data, has := s.cfg.Alerts, &st.has
	s.askAlertsQuietly(func(ctx context.Context) (func(*Shell), bool) {
		list, err := data.List(ctx)
		log, logErr := data.Log(ctx)
		// No alerts and no log, where the shell has none either, changes nothing on screen: a window that
		// has nothing else to draw isn't woken for it.
		wake := len(list)+len(log) > 0 || has.Load() > 0
		return func(s *Shell) {
			st := s.alertsOf()
			if err == nil {
				st.list = st.list[:0]
				for _, raw := range list {
					st.list = append(st.list, readAlert(raw))
				}
				st.loaded = true
			}
			if logErr == nil {
				st.log = st.log[:0]
				for _, raw := range log {
					st.log = append(st.log, readEvent(raw))
				}
			}
			st.rev++
			st.loading = false
			if st.reload {
				st.reload = false
				s.loadAlerts()
			} else {
				// This list was asked for after the fires held: their alerts are in it, unless they are
				// gone, and then the toast shows as one without its alert.
				held := st.held
				st.held = nil
				for _, ev := range held {
					s.showAlertToast(ev)
				}
			}
		}, wake
	})
}

// putAlert puts an alert the server answered with in the list, in the place of the one with its id or at
// the end.
func (st *alertsState) putAlert(raw json.RawMessage) {
	v := readAlert(raw)
	if i := slices.IndexFunc(st.list, func(a alertView) bool { return a.ID == v.ID }); i >= 0 {
		st.list[i] = v
	} else {
		st.list = append(st.list, v)
	}
	st.rev++
}

// alertByID is the alert with the id as the list has it.
func (st *alertsState) alertByID(id string) (alertView, bool) {
	if i := slices.IndexFunc(st.list, func(a alertView) bool { return a.ID == id }); i >= 0 {
		return st.list[i], true
	}
	return alertView{}, false
}

// alertRefusal is why the server refused an alert, as the dialog and a toast say it.
func alertRefusal(err error) string {
	return strings.TrimSpace(err.Error())
}

// createAlert adds the alert: one Add. done, when not nil, is told the server's refusal, "" for none, in a
// frame.
func (s *Shell) createAlert(alert json.RawMessage, done func(refused string)) {
	data := s.cfg.Alerts
	s.askAlerts(func(ctx context.Context) func(*Shell) {
		made, err := data.Add(ctx, alert)
		return func(s *Shell) {
			if err != nil {
				s.alertFailed(err, done)
				return
			}
			s.alertsOf().putAlert(made)
			if done != nil {
				done("")
			}
		}
	})
}

// saveAlert sends what of the alert with the id differs from the one the list has: one Update of the
// changed keys, and nothing when there are none.
func (s *Shell) saveAlert(id string, now json.RawMessage, done func(refused string)) {
	was, ok := s.alertsOf().alertByID(id)
	if !ok {
		return
	}
	patch := alertPatch(was.Raw, now)
	if patch == nil {
		if done != nil {
			done("")
		}
		return
	}
	s.patchAlert(id, patch, done)
}

// patchAlert sends a PATCH of the alert with the id.
func (s *Shell) patchAlert(id string, patch json.RawMessage, done func(refused string)) {
	data := s.cfg.Alerts
	s.askAlerts(func(ctx context.Context) func(*Shell) {
		made, err := data.Update(ctx, id, patch)
		return func(s *Shell) {
			if err != nil {
				s.alertFailed(err, done)
				// The list may be behind: the alert was removed or changed elsewhere.
				s.loadAlerts()
				return
			}
			s.alertsOf().putAlert(made)
			if done != nil {
				done("")
			}
		}
	})
}

// removeAlert removes the alert with the id.
func (s *Shell) removeAlert(id string) {
	data := s.cfg.Alerts
	s.askAlerts(func(ctx context.Context) func(*Shell) {
		err := data.Remove(ctx, id)
		return func(s *Shell) {
			if err != nil {
				s.alertFailed(err, nil)
				return
			}
			st := s.alertsOf()
			st.list = slices.DeleteFunc(st.list, func(a alertView) bool { return a.ID == id })
			st.rev++
		}
	})
}

// alertFailed says a refusal: to done when there is one, else in a toast.
func (s *Shell) alertFailed(err error, done func(string)) {
	if done != nil {
		done(alertRefusal(err))
		return
	}
	s.host.Toast(alertRefusal(err), kit.Failure)
}

// alertFired takes a fired event: the log has it first, the alert's count and state are asked for again,
// and the tab shows its toast unless it was hidden when the event came.
func (s *Shell) alertFired(ev json.RawMessage, hidden bool) {
	st := s.alertsOf()
	e := readEvent(ev)
	if e.ID == "" || !slices.ContainsFunc(st.log, func(x alertEvent) bool { return x.ID == e.ID }) {
		st.log = append([]alertEvent{e}, st.log...)
		st.rev++
	}
	s.loadAlerts()
	switch _, listed := st.alertByID(e.AlertID); {
	case hidden:
	case listed:
		s.showAlertToast(ev)
	default: // made elsewhere since the list came: the list asked for now says whether it wants a toast
		st.held = append(st.held, ev)
	}
}
