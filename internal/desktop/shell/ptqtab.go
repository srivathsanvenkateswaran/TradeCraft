package shell

import (
	"context"
	"encoding/json"
	"image"
	"math"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit"
)

// The PTQ tab of the bottom panel, TradeCraft's own (overview, decision 28; TradingView has nothing like
// it): what today's browser version's tab shows of the PTQ connector. PTQ's status, whether it trades, the
// account it trades through, the positions, the strategies it has armed and its last orders, as
// /api/ptq/overview has them. "Stop all PTQ trading" and Disarm ask first. With PTQ not running the tab says
// so, with a button that looks again.
//
// The tab is opened from the main menu's PTQ row and is in the strip from then on. While it shows, it asks
// again every 15 s, as the browser version's does.

// The tab's id, and how often it asks while it shows.
const (
	ptqTabID      = "ptq"
	ptqTabRefresh = 15 * time.Second
)

// What the tab says of a PTQ that isn't running, in our words.
const ptqTabOff = "PTQ isn't running on this computer. The quant checks run here; PTQ takes the same rules further and trades the ones that pass through your own exchange or broker account. Open PTQ, then try again."

// ptqOverview is what the tab reads of /api/ptq/overview.
type ptqOverview struct {
	KillSwitch struct {
		Engaged bool   `json:"engaged"`
		Error   string `json:"error"`
	} `json:"killSwitch"`
	Autopilot struct {
		Running               bool  `json:"running"`
		UnattendedLiveEnabled *bool `json:"unattendedLiveEnabled"`
	} `json:"autopilot"`
	Portfolio struct {
		Connected        bool     `json:"connected"`
		Equity           *float64 `json:"equity"`
		CashValue        *float64 `json:"cash"`
		DayPnlUsd        *float64 `json:"dayPnlUsd"`
		GrossExposurePct *float64 `json:"grossExposurePct"`
		Source           string   `json:"source"`
		Message          string   `json:"message"`
		Positions        []struct {
			Instrument    string   `json:"instrument"`
			Symbol        string   `json:"symbol"`
			Qty           *float64 `json:"qty"`
			AvgPrice      *float64 `json:"avgPrice"`
			MarketValue   *float64 `json:"marketValue"`
			UnrealizedPnl *float64 `json:"unrealizedPnl"`
		} `json:"positions"`
	} `json:"portfolio"`
	Arms    json.RawMessage `json:"arms"`
	Journal json.RawMessage `json:"journal"`
}

type ptqArm struct {
	StrategyID   string `json:"strategyId"`
	StrategyName string `json:"strategyName"`
	Armed        bool   `json:"armed"`
	Halted       bool   `json:"halted"`
	Scope        struct {
		Symbols     []string `json:"symbols"`
		MaxNotional *float64 `json:"maxNotional"`
	} `json:"scope"`
}

type ptqOrder struct {
	TS         string   `json:"ts"`
	Instrument string   `json:"instrument"`
	Direction  string   `json:"direction"`
	FilledQty  *float64 `json:"filledQty"`
	Qty        *float64 `json:"qty"`
	FillPrice  *float64 `json:"fillPrice"`
	LimitPrice *float64 `json:"limitPrice"`
	Status     string   `json:"status"`
}

// ptqTab is what a shell keeps of the tab.
type ptqTab struct {
	opened  bool // from the main menu: the tab is in the strip
	loading bool
	asked   time.Time // when it last asked
	has     bool      // an answer came
	on      bool      // PTQ is connected
	status  string    // the status line
	err     string
	over    ptqOverview
	arms    []ptqArm
	orders  []ptqOrder

	list            layout.List
	refresh, retry  kit.Button
	stop            kit.Button
	disarm          map[string]*kit.Button
	ask             kit.Dialog
	askYes, askNo   kit.Button
	askText, askArm string // askArm is the strategy to disarm, "" for the stop
}

func init() {
	addBottomTab(bottomTab{ID: ptqTabID, Name: "PTQ", Order: 85,
		Shown:  func(s *Shell) bool { return s.hasPTQ() && s.toolsOf().ptq.opened },
		Layout: func(s *Shell, gtx layout.Context) layout.Dimensions { return s.layoutPTQTab(gtx) },
		Hidden: func(s *Shell, hidden bool) {
			if !hidden {
				s.ptqTabAsk()
			}
		},
	})
	addMenuRow(MenuMain, menuRow{ID: "ptq", Order: 76, Group: 3,
		Row: func(s *Shell, _ menuCtx) (kit.MenuItem, bool) { return kit.MenuItem{Label: "PTQ"}, s.hasPTQ() },
		Act: func(s *Shell, _ menuCtx) {
			s.toolsOf().ptq.opened = true
			s.openBottom(ptqTabID)
			s.ptqTabAsk()
		},
	})
}

// ptqMoney is a sum of money as the tab writes it: two decimals, the thousands apart, "—" for none.
func ptqMoney(v *float64) string {
	if v == nil || math.IsNaN(*v) {
		return "—"
	}
	s := strconv.FormatFloat(math.Abs(*v), 'f', 2, 64)
	whole, frac, _ := strings.Cut(s, ".")
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	if *v < 0 {
		whole = "-" + whole
	}
	return whole + "." + frac
}

func ptqNum(v *float64) string {
	if v == nil {
		return "—"
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}

// ptqTabAsk asks PTQ for its status and, when it runs, for what it holds. One question runs at a time.
func (s *Shell) ptqTabAsk() {
	p := &s.toolsOf().ptq
	if p.loading || !s.hasPTQ() {
		return
	}
	p.loading, p.asked = true, s.cfg.Now()
	s.toolsGo(func(ctx context.Context) func(*Shell) {
		var st struct {
			Connected bool   `json:"connected"`
			Version   string `json:"version"`
			URL       string `json:"url"`
			Licensed  *bool  `json:"licensed"`
		}
		raw, err := s.cfg.PTQ.Status(ctx)
		if err == nil {
			err = json.Unmarshal(raw, &st)
		}
		var over ptqOverview
		var arms []ptqArm
		var orders []ptqOrder
		if err == nil && st.Connected {
			if raw, err = s.cfg.PTQ.Overview(ctx); err == nil {
				if err = json.Unmarshal(raw, &over); err == nil {
					json.Unmarshal(over.Arms, &arms) // an object with an error instead of a list: none
					json.Unmarshal(over.Journal, &orders)
				}
			}
		}
		return func(s *Shell) {
			p := &s.toolsOf().ptq
			p.loading, p.has, p.err = false, true, ""
			if err != nil {
				p.err = err.Error()
				return
			}
			p.on = st.Connected
			p.status = strings.TrimSpace("PTQ "+st.Version) + " connected"
			if st.URL != "" {
				p.status += " · " + st.URL
			}
			if st.Licensed != nil && !*st.Licensed {
				p.status += " · no licence on this computer"
			}
			p.over, p.arms, p.orders = over, arms, orders
		}
	})
}

// ptqTabQuestion opens the tab's question.
func (s *Shell) ptqTabQuestion(title, text, yes, arm string) {
	p := &s.toolsOf().ptq
	if p.ask.Body == nil {
		p.ask = kit.Dialog{Body: s.layoutPTQAsk}
		p.askNo = kit.Button{Label: "Cancel"}
	}
	p.askYes = kit.Button{Label: yes, Kind: kit.Danger}
	p.askText, p.askArm = text, arm
	p.ask.Title, p.ask.Foot, p.ask.Default = title, []*kit.Button{&p.askNo, &p.askYes}, &p.askNo
	p.ask.Open(&s.host, nil)
}

// layoutPTQAsk is the question's sentence, and its answer.
func (s *Shell) layoutPTQAsk(gtx layout.Context) layout.Dimensions {
	p := &s.toolsOf().ptq
	switch {
	case p.askNo.Clicked(gtx):
		p.ask.Close(&s.host)
	case p.askYes.Clicked(gtx):
		p.ask.Close(&s.host)
		arm := p.askArm
		s.toolsGo(func(ctx context.Context) func(*Shell) {
			var err error
			if arm == "" {
				err = s.cfg.PTQ.KillSwitch(ctx)
			} else {
				err = s.cfg.PTQ.Disarm(ctx, arm)
			}
			return func(s *Shell) {
				switch {
				case err != nil:
					s.host.Toast(err.Error(), kit.Failure)
				case arm == "":
					s.host.Toast("PTQ stopped. No new orders.", kit.Info)
				default:
					s.host.Toast("Disarmed.", kit.Info)
				}
				s.ptqTabAsk()
			}
		})
	}
	return s.th.Wrapped(gtx, p.askText, kit.Roomy, s.th.Text)
}

// ptqLine is a line of the tab: a heading, a text, or a text with a button at its right.
type ptqTabLine struct {
	text   string
	head   bool
	muted  bool
	down   bool
	button *kit.Button
	click  func()
}

// layoutPTQTab draws the tab's body.
func (s *Shell) layoutPTQTab(gtx layout.Context) layout.Dimensions {
	p, th, dp := &s.toolsOf().ptq, s.th, gtx.Dp
	size := gtx.Constraints.Max
	if !p.has && !p.loading {
		s.ptqTabAsk()
	}
	if p.has && !p.loading && !s.Hidden() {
		due := p.asked.Add(ptqTabRefresh)
		if !gtx.Now.Before(due) && !s.cfg.Now().Before(due) {
			s.ptqTabAsk()
		} else {
			gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(ptqTabRefresh)})
		}
	}
	if p.refresh.Label == "" {
		p.refresh = kit.Button{Label: "Refresh", Size: kit.Compact}
		p.retry = kit.Button{Label: "Try again", Size: kit.Compact}
		p.stop = kit.Button{Label: "Stop all PTQ trading", Kind: kit.Danger, Size: kit.Compact}
		p.disarm = map[string]*kit.Button{}
	}
	var lines []ptqTabLine
	text := func(t string) { lines = append(lines, ptqTabLine{text: t}) }
	muted := func(t string) { lines = append(lines, ptqTabLine{text: t, muted: true}) }
	head := func(t string) { lines = append(lines, ptqTabLine{text: t, head: true}) }
	switch {
	case !p.has:
		muted("Asking PTQ…")
	case p.err != "":
		lines = append(lines, ptqTabLine{text: p.err, down: true, button: &p.retry, click: s.ptqTabAsk})
	case !p.on:
		lines = append(lines, ptqTabLine{text: ptqTabOff, button: &p.retry, click: s.ptqTabAsk})
	default:
		o := &p.over
		lines = append(lines, ptqTabLine{text: p.status, button: &p.refresh, click: s.ptqTabAsk})
		head("Trading")
		if o.KillSwitch.Engaged {
			lines = append(lines, ptqTabLine{text: "Stopped. PTQ's stop is on, so it places no new orders. Release it in PTQ when you're ready.", down: true})
		} else {
			state := "PTQ's autopilot is paused"
			if o.Autopilot.Running {
				state = "PTQ's autopilot is running"
			}
			if u := o.Autopilot.UnattendedLiveEnabled; u != nil && !*u {
				state += " (unattended live is switched off)"
			}
			lines = append(lines, ptqTabLine{text: state + ".", button: &p.stop, click: func() {
				s.ptqTabQuestion("Stop all PTQ trading now?", "PTQ places no new orders until you release the stop in PTQ. Open positions stay as they are.", "Stop trading", "")
			}})
		}
		if o.KillSwitch.Error != "" {
			lines = append(lines, ptqTabLine{text: o.KillSwitch.Error, down: true})
		}
		head("Account")
		if pf := &o.Portfolio; pf.Connected {
			exposure := "—"
			if pf.GrossExposurePct != nil {
				exposure = ptqNum(pf.GrossExposurePct) + "%"
			}
			text("Equity " + ptqMoney(pf.Equity) + " · Cash " + ptqMoney(pf.CashValue) + " · Today " + ptqMoney(pf.DayPnlUsd) + " · Exposure " + exposure)
			from := pf.Source
			if from == "" {
				from = "your broker"
			}
			muted("From " + from + ".")
		} else if pf.Message != "" {
			muted(pf.Message)
		} else {
			muted("No exchange connected in PTQ yet.")
		}
		head("Positions")
		for _, pos := range o.Portfolio.Positions {
			name := pos.Instrument
			if name == "" {
				name = pos.Symbol
			}
			text(name + " · " + ptqNum(pos.Qty) + " at " + ptqMoney(pos.AvgPrice) + " · value " + ptqMoney(pos.MarketValue) + " · P&L " + ptqMoney(pos.UnrealizedPnl))
		}
		if len(o.Portfolio.Positions) == 0 {
			muted("No open positions.")
		}
		head("Armed strategies")
		for i := range p.arms {
			a := &p.arms[i]
			name := a.StrategyName
			if name == "" {
				name = a.StrategyID
			}
			line := ptqTabLine{text: name + " · " + strings.Join(a.Scope.Symbols, ", ") + " · at most " + ptqMoney(a.Scope.MaxNotional) + " per order"}
			if a.Halted {
				line.text += " · halted"
			}
			if a.Armed {
				b := p.disarm[a.StrategyID]
				if b == nil {
					b = &kit.Button{Label: "Disarm", Kind: kit.Danger, Size: kit.Compact}
					p.disarm[a.StrategyID] = b
				}
				id := a.StrategyID
				line.button, line.click = b, func() {
					s.ptqTabQuestion("Disarm "+name+"?", "PTQ stops trading this strategy.", "Disarm strategy", id)
				}
			} else {
				line.text += " · disarmed"
			}
			lines = append(lines, line)
		}
		if len(p.arms) == 0 {
			muted("Nothing armed. Run \"Check with PTQ\" in the Strategy Tester to send a strategy over.")
		}
		head("Recent PTQ orders")
		for i, j := range p.orders {
			if i == 25 {
				break
			}
			qty, price := j.FilledQty, j.FillPrice
			if qty == nil {
				qty = j.Qty
			}
			if price == nil {
				price = j.LimitPrice
			}
			text(strings.TrimSpace(strings.Replace(j.TS, "T", " ", 1)+" · "+j.Instrument+" · "+j.Direction) + " · " + ptqNum(qty) + " at " + ptqMoney(price) + " · " + j.Status)
		}
		if len(p.orders) == 0 {
			muted("No orders yet.")
		}
	}
	for i := range lines {
		if l := &lines[i]; l.button != nil && l.button.Clicked(gtx) && l.click != nil {
			l.click()
		}
	}
	pad := dp(16)
	p.list.Axis = layout.Vertical
	gtx.Constraints = layout.Exact(size)
	p.list.Layout(gtx, len(lines), func(gtx layout.Context, i int) layout.Dimensions {
		l := &lines[i]
		width := max(0, size.X-2*pad)
		top := dp(6)
		style, col := kit.Roomy, th.Text
		switch {
		case l.head:
			style, top = kit.Heavy, dp(14)
		case l.down:
			col = th.Down
		case l.muted:
			col = th.Muted
		}
		bw := 0
		var bops op.CallOp
		var bsize image.Point
		if l.button != nil {
			bgtx := gtx
			bgtx.Constraints = layout.Constraints{Max: image.Pt(width, 1<<20)}
			m := op.Record(gtx.Ops)
			bsize = l.button.Layout(bgtx, th).Size
			bops = m.Stop()
			bw = bsize.X + dp(12)
		}
		tgtx := gtx
		tgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, min(width-bw, dp(760))), 1<<20)}
		at := op.Offset(image.Pt(pad, top)).Push(gtx.Ops)
		d := th.Wrapped(tgtx, l.text, style, col)
		at.Pop()
		h := d.Size.Y
		if l.button != nil {
			at := op.Offset(image.Pt(pad+d.Size.X+dp(12), top+(d.Size.Y-bsize.Y)/2)).Push(gtx.Ops)
			bops.Add(gtx.Ops)
			at.Pop()
			h = max(h, bsize.Y)
		}
		return layout.Dimensions{Size: image.Pt(size.X, top+h+dp(2))}
	})
	return layout.Dimensions{Size: size}
}
