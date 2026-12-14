package state

import (
	"bytes"
	"encoding/json"
	"maps"
	"testing"
)

// withLayouts is the browser's fixture with the keys of layouts.json that it doesn't have: a state with a
// value for every field.
func withLayouts(t *testing.T) []byte {
	t.Helper()
	full, more := decode(t, read(t, "browser-full.json")), decode(t, read(t, "layouts.json"))
	for k, v := range more {
		if _, ok := full[k]; !ok {
			full[k] = v
		}
	}
	out, err := json.Marshal(full)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestLayoutsRoundTrip(t *testing.T) {
	in := read(t, "layouts.json")
	roundTrip(t, "layouts.json", in)
	s := parse(t, string(in))
	if len(s.Extra) != 0 {
		t.Errorf("keys of the fixture without a field: %v", maps.Keys(s.Extra))
	}
	if got := s.Layouts.Keys(); len(got) != 2 || got[0] != "k3J9xQ2a" || got[1] != "Zz81mnP0" {
		t.Fatalf("the layouts are %v", got)
	}
	a, _ := s.Layouts.Get("k3J9xQ2a")
	if a.Name == nil || a.Grid == nil || len(a.Panes) != 2 || a.Active == nil || a.Sync == nil || len(a.Splits) != 2 ||
		a.Drawings.Len() != 1 || a.Replay == nil || a.Draft == nil || a.Updated == nil || a.Opened == nil || len(a.Extra) != 0 {
		t.Errorf("the full layout misses a field: %+v", a)
	}
	if d := a.Draft; d.Grid == nil || len(d.Panes) != 2 || *d.Active != 1 || d.Sync == nil || len(d.Splits) != 2 || d.Drawings == nil || len(d.Extra) != 0 {
		t.Errorf("the draft misses a field: %+v", d)
	}
	p := a.Panes[0]
	if p.CompareOpts.Len() != 2 || p.Heights == nil || p.Look == nil || p.SyncGroup == nil || len(p.Drawings) != 1 || len(p.Extra) != 0 {
		t.Errorf("the pane misses a field: %+v", p)
	}
	if o, _ := p.CompareOpts.Get("BINANCE:ETHUSDT"); o.Scale == nil || o.Color == nil || o.Width == nil || o.Hidden == nil {
		t.Errorf("the compare option misses a field: %+v", o)
	}
	if st, ok := p.Indicators[0].Styles.Get("ema"); !ok || *st.Width != 3 || *st.Dash != "dotted" {
		t.Errorf("the indicator's styles are %+v", p.Indicators[0].Styles)
	}
	if r := a.Replay; *r.At != 1700000000 || *r.Step != "1h" || *r.Mode != "all" || *r.Chart != 1 || *r.Playing {
		t.Errorf("the replay is %+v", r)
	}
	if b, _ := s.Layouts.Get("Zz81mnP0"); *b.Name != "Swing" || b.Panes != nil || b.Grid != nil || b.Draft != nil {
		t.Errorf("the layout with only a name is %+v", b)
	}
	if *s.Settings.Autosave || *s.Settings.DrawingsSync != "layout" || !*s.Settings.Look.SymbolLabels {
		t.Errorf("the settings are %+v", s.Settings)
	}
	it, _ := s.IndicatorTemplates.Get("t1")
	dt, _ := s.DrawingTemplates.Get("trend")
	ct, _ := s.ChartTemplates.Get("c1")
	if *it.Name != "Trend" || len(it.Indicators) != 1 || *it.Symbol != "BINANCE:BTCUSDT" || *it.TF != "1h" {
		t.Errorf("the indicator template is %+v", it)
	}
	if len(dt) != 1 || *dt[0].ID != "d1" || *dt[0].Style.Width != 3 || string(dt[0].Extra["extend"]) != `"right"` {
		t.Errorf("the drawing templates are %+v", dt)
	}
	if *ct.Name != "Plain" || !sameJSON(t, ct.Look, `{"grid":"none","up":"#089981"}`) {
		t.Errorf("the chart template is %+v", ct)
	}
}

func TestUnknownKeysAtEveryNewLevel(t *testing.T) {
	in := read(t, "layouts-unknown.json")
	roundTrip(t, "layouts-unknown.json", in)
	s := parse(t, string(in))
	a, _ := s.Layouts.Get("k3J9xQ2a")
	b, _ := s.Layouts.Get("Zz81mnP0")
	opt, _ := a.Panes[0].CompareOpts.Get("US:SPY")
	style, _ := a.Draft.Panes[0].Indicators[0].Styles.Get("rsi")
	it, _ := s.IndicatorTemplates.Get("t1")
	dt, _ := s.DrawingTemplates.Get("trend")
	ct, _ := s.ChartTemplates.Get("c1")
	for level, extra := range map[string]map[string]json.RawMessage{
		"a layout": a.Extra, "a layout with only a name": b.Extra, "a draft": a.Draft.Extra, "a sync": a.Sync.Extra,
		"a draft's sync": a.Draft.Sync.Extra, "a replay": a.Replay.Extra, "a compare option": opt.Extra,
		"a pane's look": a.Panes[0].Look.Extra, "an indicator's style": style.Extra, "an indicator template": it.Extra,
		"a drawing template": dt[0].Extra, "a chart template": ct.Extra,
	} {
		if extra["x-unknown"] == nil {
			t.Errorf("%s doesn't keep its unknown key in its own Extra", level)
		}
	}
}

func TestOddLayoutsRead(t *testing.T) {
	const odd = `{"layout":5,"layouts":[],"layoutId":7,"indicatorTemplates":3,"drawingTemplates":{"trend":{"id":"x"}},"chartTemplates":null}`
	s := parse(t, odd)
	if s.Layout != nil || s.Layouts != nil || s.LayoutID != nil || s.IndicatorTemplates != nil || s.ChartTemplates != nil {
		t.Errorf("a value that doesn't fit is in its field: %+v", s)
	}
	if s.DrawingTemplates.Len() != 0 || !s.DrawingTemplates.Taken("trend") {
		t.Errorf("a tool's templates that aren't a list: %+v", s.DrawingTemplates)
	}
	roundTrip(t, "odd top-level values", []byte(odd))

	const inside = `{"layoutId":"A","layouts":{"A":{"panes":"none","splits":"x","draft":3,"active":"0","sync":[],"replay":1,"drawings":[],"layout":2},"B":7,"C":{"panes":null,"draft":{"panes":{"0":1}}}}}`
	s = parse(t, inside)
	a, _ := s.Layouts.Get("A")
	if a.Panes != nil || a.Splits != nil || a.Draft != nil || a.Active != nil || a.Sync != nil || a.Replay != nil || a.Drawings != nil || a.Grid != nil {
		t.Errorf("a layout's value that doesn't fit is in its field: %+v", a)
	}
	for _, k := range []string{"panes", "splits", "draft", "active", "sync", "replay", "drawings", "layout"} {
		if a.Extra[k] == nil {
			t.Errorf("the layout's odd %s isn't kept", k)
		}
	}
	if _, ok := s.Layouts.Get("B"); ok || !s.Layouts.Taken("B") {
		t.Error("a layout that is a number isn't kept beside the others")
	}
	if c, ok := s.Layouts.Get("C"); !ok || c.Panes != nil || c.Draft == nil || c.Draft.Panes != nil {
		t.Errorf("the layout with null panes is %+v", c)
	}
	roundTrip(t, "odd values in layouts", []byte(inside))

	// An odd state is read without a panic by what reads layouts, and derives nothing it can't.
	DeriveMirror(s)
	if s.Panes != nil || s.Layout != nil || s.Active != nil {
		t.Errorf("a layout without charts gave the mirror some: %s", marshal(t, s))
	}
}

func TestAbsentLayoutsStayAbsent(t *testing.T) {
	if got := marshalCompact(t, parse(t, `{}`)); string(got) != `{}` {
		t.Errorf("{} is written as %s", got)
	}
	s := parse(t, string(read(t, "browser-full.json")))
	if s.LayoutID != nil || s.Layouts != nil || s.IndicatorTemplates != nil || s.DrawingTemplates != nil || s.ChartTemplates != nil ||
		s.Settings.Autosave != nil || s.Settings.DrawingsSync != nil {
		t.Error("the browser's file has got a new key")
	}
	for _, p := range s.Panes {
		if p.CompareOpts != nil || p.Heights != nil || p.Look != nil || p.SyncGroup != nil || p.Drawings != nil {
			t.Errorf("a pane of the browser's file has got a new key: %+v", p)
		}
		for _, i := range p.Indicators {
			if i.Styles != nil {
				t.Errorf("an indicator of the browser's file has got styles: %+v", i)
			}
		}
	}
	// A state without layouts has no mirror to derive, and stays as it is.
	before := marshal(t, s)
	DeriveMirror(s)
	if got := marshal(t, s); !bytes.Equal(got, before) {
		t.Errorf("DeriveMirror changed a state without layouts: %s", got)
	}
	// A layout that says little is written back with as little.
	roundTrip(t, "a layout with only a name", []byte(`{"layouts":{"A":{"name":"x"}},"layoutId":"A"}`))
	roundTrip(t, "empty layouts", []byte(`{"layouts":{},"indicatorTemplates":{},"drawingTemplates":{"trend":[]},"chartTemplates":{}}`))
	roundTrip(t, "empty lists in a layout", []byte(`{"layouts":{"A":{"panes":[],"splits":[],"drawings":{},"draft":{}}}}`))
}

func TestCloneSharesNothing(t *testing.T) {
	s := parse(t, string(read(t, "layouts-unknown.json")))
	before := marshal(t, s)
	c := s.Clone()
	if got := marshal(t, c); !bytes.Equal(got, before) {
		t.Fatalf("the clone is written as %s", got)
	}
	a, _ := c.Layouts.Get("k3J9xQ2a")
	*a.Name = "changed"
	*a.Panes[0].Symbol = "X:Y"
	a.Splits[0] = 0.9
	*a.Sync.Symbol = false
	*a.Replay.At = 1
	a.Extra["x-unknown"][0] = '!'
	*a.Draft.Panes[0].Symbol = "X:Z"
	*a.Draft.Active = 0
	a.Draft.Splits[0] = 0.1
	opt, _ := a.Panes[0].CompareOpts.Get("US:SPY")
	*opt.Scale = "price"
	*a.Panes[0].Look.Grid = "both"
	a.Panes[0].Heights.ByOwner.Set("e1", 0.9)
	a.Panes[1].Heights.List[0] = 9
	*a.Panes[0].Drawings[0].ID = "changed"
	style, _ := a.Panes[0].Indicators[0].Styles.Get("ema")
	*style.Width = 1
	list, _ := a.Drawings.Get("US:AAPL")
	*list[0].ID = "changed"
	c.Layouts.Delete("Zz81mnP0")
	it, _ := c.IndicatorTemplates.Get("t1")
	*it.Name = "changed"
	*it.Indicators[0].ID = "sma"
	dt, _ := c.DrawingTemplates.Get("trend")
	*dt[0].Style.Width = 1
	ct, _ := c.ChartTemplates.Get("c1")
	ct.Look[1] = '!'
	*c.LayoutID = "other"
	*c.Settings.Autosave = true
	if got := marshal(t, s); !bytes.Equal(got, before) {
		t.Errorf("a change to the clone reached the original: %s", got)
	}

	l := CloneLayout(a)
	*l.Draft.Panes[0].Symbol = "again"
	if *a.Draft.Panes[0].Symbol != "X:Z" {
		t.Error("CloneLayout shares the draft")
	}
}

func TestPaneHeightsByOwnerRoundTrip(t *testing.T) {
	const in = `{"panes":[{"heights":{"":1,"r1":0.4}}]}`
	s := parse(t, in)
	h := s.Panes[0].Heights
	if h == nil || h.List != nil || h.ByOwner.Len() != 2 {
		t.Fatalf("the heights are %+v", h)
	}
	if price, _ := h.ByOwner.Get(""); price != 1 {
		t.Errorf("the price pane's height is %v", price)
	}
	if r1, _ := h.ByOwner.Get("r1"); r1 != 0.4 {
		t.Errorf("r1's height is %v", r1)
	}
	if got := marshalCompact(t, s); string(got) != in {
		t.Errorf("written back as %s", got)
	}
	// Heights with one that isn't a number aren't heights: they stay as they are.
	const odd = `{"panes":[{"heights":{"":1,"r1":"tall"}},{"heights":"x"},{"heights":[1,"x"]}]}`
	s = parse(t, odd)
	for i, p := range s.Panes {
		if p.Heights != nil || p.Extra["heights"] == nil {
			t.Errorf("pane %d: odd heights are in the field: %+v", i, p)
		}
	}
	if got := marshalCompact(t, s); string(got) != odd {
		t.Errorf("written back as %s", got)
	}
}

func TestAPositionalHeightsListIsKept(t *testing.T) {
	const in = `{"panes":[{"heights":[1,0.28]}]}`
	s := parse(t, in)
	h := s.Panes[0].Heights
	if h == nil || h.ByOwner != nil || len(h.List) != 2 || h.List[1] != 0.28 {
		t.Fatalf("the heights are %+v", h)
	}
	if got := marshalCompact(t, s); string(got) != in {
		t.Errorf("written back as %s", got)
	}
}

func TestAChartsZoneRoundTrips(t *testing.T) {
	const in = `{"panes":[{"look":{"utc":false}},{"look":{"grid":"none"}}],"settings":{"utc":true}}`
	s := parse(t, in)
	if !*s.Settings.UTC || *s.Panes[0].Look.UTC || s.Panes[1].Look.UTC != nil {
		t.Errorf("the zones are read as %+v, %+v, %+v", s.Settings, s.Panes[0].Look, s.Panes[1].Look)
	}
	if got := marshalCompact(t, s); string(got) != in {
		t.Errorf("written back as %s", got)
	}
}

func TestWorkingCopyAndDraft(t *testing.T) {
	s := parse(t, `{"layouts":{"A":{"name":"a","layout":"2h","panes":[{"symbol":"X"}],"active":0,"sync":{"time":true},"splits":[1,2],"drawings":{"X":[{"id":"d"}]},"replay":{"at":1},"updated":5,"x":1}}}`)
	a, _ := s.Layouts.Get("A")
	if a.Working() != &a {
		t.Error("the working copy of a layout without a draft isn't the layout")
	}
	a.StartDraft()
	d := a.Draft
	if a.Working() != d {
		t.Error("the working copy of a layout with a draft isn't the draft")
	}
	if d.Name != nil || d.Replay != nil || d.Updated != nil || d.Extra != nil || d.Draft != nil {
		t.Errorf("the draft has more than a working copy: %+v", d)
	}
	*d.Panes[0].Symbol = "Y"
	d.Splits[0] = 9
	*d.Sync.Time = false
	list, _ := d.Drawings.Get("X")
	*list[0].ID = "e"
	if *a.Panes[0].Symbol != "X" || a.Splits[0] != 1 || !*a.Sync.Time {
		t.Error("the draft shares its values with the saved copy")
	}
	if saved, _ := a.Drawings.Get("X"); *saved[0].ID != "d" {
		t.Error("the draft shares its drawings with the saved copy")
	}
	a.StartDraft()
	if a.Draft != d {
		t.Error("StartDraft replaced a draft")
	}
	d.Extra = map[string]json.RawMessage{"newer": json.RawMessage(`1`)}
	a.SaveDraft()
	if a.Draft != nil || *a.Panes[0].Symbol != "Y" || a.Splits[0] != 9 || *a.Sync.Time || *a.Name != "a" || a.Replay == nil ||
		string(a.Extra["newer"]) != `1` || string(a.Extra["x"]) != `1` {
		t.Errorf("after SaveDraft the layout is %+v", a)
	}
	a.SaveDraft() // without a draft nothing happens
	if *a.Panes[0].Symbol != "Y" {
		t.Error("SaveDraft without a draft changed the layout")
	}
}
