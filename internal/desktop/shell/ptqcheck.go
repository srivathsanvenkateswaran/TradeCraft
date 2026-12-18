package shell

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"sync"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/backtest"
	"tradecraft/internal/desktop/kit"
)

// "Check with PTQ" (overview, decision 28): the Strategy Tester's button sends the chart's strategy to the
// user's own PTQ, which tests it again with its own engine, and shows what PTQ answers, as today's box under
// the tester's result does. It only reads: nothing here arms a strategy or places an order. TradingView has
// nothing like it, so the dialog's look is ours.

// The dialog's own words. The verdicts are today's.
const (
	ptqCheckName   = "Check with PTQ"
	ptqTitle       = "Check with PTQ"
	ptqTesting     = "PTQ is testing… This can take up to a minute the first time PTQ loads the price history."
	ptqNotFound    = "PTQ wasn't found. Open PTQ on this computer, then check again."
	ptqSimulated   = "PTQ's engine wasn't running, so PTQ returned a simulated preview. This is not a real test: start the engine in PTQ and check again."
	ptqNoVerdict   = "No verdict"
	ptqBlocked     = "PTQ wouldn't trade this as it stands. Change the rules and check again."
	ptqOpenName    = "Open it in PTQ"
	ptqAgainName   = "Check again"
	ptqOwnNumbers  = "PTQ tested %s on %s with its own costs and fills, so its numbers won't match this tester's exactly."
	ptqSavedAs     = "Saved in your PTQ as %s."
	ptqArmHint     = "To let PTQ trade it, connect your exchange in PTQ and run: ptq arm-strategy %s --max-notional 100"
	ptqRealEngine  = "real-engine"
	ptqVerdictPass = "Passed PTQ's checks"
)

// ptqVerdicts is what PTQ's verdicts read as, with the colour of each: today's.
var ptqVerdicts = map[string]struct {
	label string
	tone  tone
}{"approve": {ptqVerdictPass, toneUp}, "reduce": {"Passed with warnings", toneNone}, "block": {"Didn't pass PTQ's checks", toneDown}}

// ptqLine is a line of the dialog: a sentence, or a gate's name, value and result.
type ptqLine struct {
	text, value, mark string
	tone              tone
	strong            bool
}

// ptqCheck is the dialog and the check under way.
type ptqCheck struct {
	dialog       kit.Dialog
	again, close kit.Button
	open         kit.Button
	key          string
	slot         *slot

	mu      sync.Mutex
	running bool
	lines   []ptqLine
	link    string // PTQ's page of the strategy
	seq     int    // the check whose answer counts
	cancel  context.CancelFunc
	wg      sync.WaitGroup // the check's goroutine
}

// stop cancels the check in flight, if any. The dialog's closing and the shell's do.
func (c *ptqCheck) stop() {
	c.mu.Lock()
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}
	c.seq++
	c.running = false
	c.mu.Unlock()
}

// checkWithPTQ sends the strategy study key of the active chart to PTQ, with the chart's symbol and
// interval and the strategy's name, and opens the dialog that shows PTQ's answer.
func (s *Shell) checkWithPTQ(key string) {
	if !s.hasPTQ() {
		return
	}
	sl := s.cur()
	var ind struct {
		name   string
		params []byte
		ok     bool
	}
	run := func() {
		if in, has := s.strategyStudy(); has && *in.UID == key {
			ind.name, ind.params, ind.ok = strategyName(in), in.Params, true
		}
	}
	if !s.onSlot(sl, run) {
		run()
	}
	if !ind.ok {
		return
	}
	strat, err := strategyObject(kindIndicator(strategyPrefix+ind.name, nil))
	if v, derr := backtest.Decode(ind.params); derr == nil {
		if o, ok := v.(*backtest.Object); ok {
			strat, err = keepOldCosts(o.Clone()), nil
		}
	}
	if err != nil {
		return
	}
	strat.Delete(marksKey)
	body, err := backtest.Marshal(backtest.NewObject("strategy", strat, "symbol", sl.shown.Symbol, "tf", sl.shown.TF, "name", ind.name))
	if err != nil {
		return
	}
	c := &s.ptqCheck
	c.key, c.slot = key, sl
	if !c.dialog.IsOpen(&s.host) {
		c.again.Label, c.close.Label = ptqAgainName, "Close"
		c.dialog = kit.Dialog{Title: ptqTitle, Width: 520, Body: s.layoutPTQCheck, Foot: []*kit.Button{&c.again, &c.close}, OnClose: c.stop}
		c.dialog.Open(&s.host, &s.tester.ptq)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*loadTimeout)
	c.mu.Lock()
	if c.cancel != nil {
		c.cancel()
	}
	c.seq++
	seq := c.seq
	c.cancel = cancel
	c.running, c.lines, c.link = true, []ptqLine{{text: ptqTesting}}, ""
	c.mu.Unlock()
	ptq, wake := s.cfg.PTQ, s.cfg.Wake
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		defer cancel()
		lines, link := ptqAnswer(ctx, ptq, body)
		c.mu.Lock()
		if c.seq == seq {
			c.running, c.lines, c.link = false, lines, link
		}
		c.mu.Unlock()
		wake()
	}()
}

// ptqAnswer asks PTQ and reads its answer as the dialog's lines.
func ptqAnswer(ctx context.Context, ptq PTQData, body []byte) (lines []ptqLine, link string) {
	fail := func(text string) ([]ptqLine, string) { return []ptqLine{{text: text, tone: toneDown}}, "" }
	// As today's page: a status that can't be had is PTQ not found (ptq.js ptqStatus).
	raw, err := ptq.Status(ctx)
	if err != nil {
		return fail(ptqNotFound)
	}
	var st struct {
		Connected bool `json:"connected"`
	}
	if json.Unmarshal(raw, &st) == nil && !st.Connected {
		return fail(ptqNotFound)
	}
	raw, err = ptq.Check(ctx, body)
	if err != nil {
		return fail(err.Error())
	}
	var r struct {
		StrategyID   any    `json:"strategyId"`
		StrategyName any    `json:"strategyName"`
		Instrument   string `json:"instrument"`
		Timeframe    string `json:"timeframe"`
		Provenance   any    `json:"provenance"`
		Metrics      struct {
			NetReturnPct   any `json:"netReturnPct"`
			Sharpe         any `json:"sharpe"`
			MaxDrawdownPct any `json:"maxDrawdownPct"`
			Trades         any `json:"trades"`
		} `json:"metrics"`
		Validation *struct {
			Verdict any `json:"verdict"`
			Gates   []struct {
				Label any `json:"label"`
				Value any `json:"value"`
				Pass  any `json:"pass"`
			} `json:"gates"`
		} `json:"validation"`
		ValidationError *string  `json:"validationError"`
		Notes           []string `json:"notes"`
		Links           struct {
			Strategy string `json:"strategy"`
		} `json:"links"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return fail("PTQ's answer couldn't be read: " + err.Error())
	}
	text := func(v any) string {
		if v == nil {
			return noValue
		}
		return fmt.Sprint(v)
	}
	if text(r.Provenance) != ptqRealEngine {
		lines = append(lines, ptqLine{text: ptqSimulated, tone: toneDown})
	}
	verdict := ""
	if r.Validation != nil {
		verdict = text(r.Validation.Verdict)
	}
	v, known := ptqVerdicts[verdict]
	if !known {
		v.label = ptqNoVerdict
	}
	lines = append(lines, ptqLine{text: v.label, tone: v.tone, strong: true})
	switch {
	case r.Validation != nil && len(r.Validation.Gates) > 0:
		for _, g := range r.Validation.Gates {
			l := ptqLine{text: text(g.Label), value: text(g.Value), mark: "Fail", tone: toneDown}
			if g.Pass == true {
				l.mark, l.tone = "Pass", toneUp
			}
			lines = append(lines, l)
		}
	case r.ValidationError != nil:
		lines = append(lines, ptqLine{text: *r.ValidationError, tone: toneDown})
	}
	pct := func(v any) string {
		if f, ok := v.(float64); ok && f >= 0 {
			return "+" + backtest.NumString(f) + "%"
		} else if ok {
			return backtest.NumString(f) + "%"
		}
		return noValue
	}
	dd := noValue
	if f, ok := r.Metrics.MaxDrawdownPct.(float64); ok {
		dd = "-" + backtest.NumString(f) + "%"
	}
	lines = append(lines,
		ptqLine{text: "PTQ net return", value: pct(r.Metrics.NetReturnPct)}, ptqLine{text: "PTQ Sharpe", value: text(r.Metrics.Sharpe)},
		ptqLine{text: "PTQ max drawdown", value: dd}, ptqLine{text: "PTQ trades", value: text(r.Metrics.Trades)},
		ptqLine{text: fmt.Sprintf(ptqOwnNumbers, r.Instrument, r.Timeframe)})
	for _, n := range r.Notes {
		lines = append(lines, ptqLine{text: n})
	}
	lines = append(lines, ptqLine{text: fmt.Sprintf(ptqSavedAs, text(r.StrategyName))})
	switch {
	case verdict == "block":
		lines = append(lines, ptqLine{text: ptqBlocked})
	case r.Validation != nil:
		lines = append(lines, ptqLine{text: fmt.Sprintf(ptqArmHint, text(r.StrategyID))})
	}
	return lines, r.Links.Strategy
}

// ptqLines is the dialog's lines now, and whether a check is under way.
func (c *ptqCheck) state() (lines []ptqLine, link string, running bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lines, c.link, c.running
}

// layoutPTQCheck draws the dialog's body.
func (s *Shell) layoutPTQCheck(gtx layout.Context) layout.Dimensions {
	c, th, dp := &s.ptqCheck, s.th, gtx.Dp
	lines, link, running := c.state()
	if c.close.Clicked(gtx) {
		c.dialog.Close(&s.host)
	}
	if c.again.Disabled != running {
		c.again.Disabled = running // the foot is laid out before the body: the next frame shows it
		gtx.Execute(op.InvalidateCmd{})
	}
	if c.again.Clicked(gtx) && !running {
		s.checkWithPTQ(c.key)
	}
	if c.open.Clicked(gtx) && link != "" && s.cfg.OpenURL != nil {
		s.cfg.OpenURL(link)
	}
	width := gtx.Constraints.Max.X
	y := 0
	for _, l := range lines {
		col := s.toneColor(l.tone)
		if l.tone == toneNone && !l.strong && l.value == "" {
			col = color.NRGBA(th.Muted)
		}
		style := kit.Body
		if l.strong {
			style = kit.Title
		}
		at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		lgtx := gtx
		lgtx.Constraints.Min = image.Point{}
		h := 0
		if l.value != "" || l.mark != "" {
			lgtx.Constraints.Max.X = width * 5 / 10
			h = th.Wrapped(lgtx, l.text, style, th.Text).Size.Y
			v := op.Offset(image.Pt(width*5/10+dp(8), 0)).Push(gtx.Ops)
			lgtx.Constraints.Max.X = width * 3 / 10
			h = max(h, th.Wrapped(lgtx, l.value, style, th.Muted).Size.Y)
			v.Pop()
			if l.mark != "" {
				m := op.Offset(image.Pt(width-dp(40), 0)).Push(gtx.Ops)
				th.Label(lgtx, l.mark, style, col)
				m.Pop()
			}
		} else {
			lgtx.Constraints.Max.X = width
			h = th.Wrapped(lgtx, l.text, style, col).Size.Y
		}
		at.Pop()
		y += h + dp(8)
	}
	if link != "" && s.cfg.OpenURL != nil {
		c.open.Label, c.open.Size = ptqOpenName, kit.Compact
		at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		lgtx := gtx
		lgtx.Constraints.Min = image.Point{}
		y += c.open.Layout(lgtx, th).Size.Y + dp(8)
		at.Pop()
	}
	return layout.Dimensions{Size: image.Pt(width, y)}
}
