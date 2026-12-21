package shell

import (
	"image"
	"image/color"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/market"
)

// The watchlist's data-mode letter (measurements 6.1; overview H8): after a row's symbol, a letter that says
// its price isn't live, "D" for delayed as TradingView has it (pages.FreshMark has the others), in 700 10px
// #ff9800 in both themes. Under the pointer it has TradingView's tooltip for a delay, "Quotes are delayed by
// N min" (32.8), and our sentence for the other kinds. A row whose price is live has none.

// wlLetterColour is the letter's colour, in both themes (6.1).
var wlLetterColour = theme.Hex("#ff9800")

const (
	wlLetterStyle = kit.TenBold
	// The letter is wlLetterGap after the symbol, 4 as measured on TradingView Desktop (47.4), its top
	// wlLetterRise over the top of the symbol's letters: tradingview.com raises it like an exponent, by how
	// much wasn't measured (P).
	wlLetterGap  = 4
	wlLetterRise = 1
)

// wlLetter is a row's letter on screen: what the pointer's coming and going is told to, and where its
// tooltip hangs. In All lists a symbol may have a row in each of two lists, so a letter is its list's too.
type wlLetter struct {
	over bool
	spot kit.Spot
}

type wlLetterKey struct {
	list int
	sym  string
}

// layoutWatchLetter draws row's letter after its symbol, whose text is name px large and at the origin. The
// pointer passes through it to the row.
func (s *Shell) layoutWatchLetter(gtx layout.Context, row *wlRow, name image.Point) {
	if row.q == nil {
		return
	}
	letter, ok := pages.FreshMark(row.q.fresh)
	if !ok {
		return
	}
	wl, th := &s.watchlist, s.th
	key := wlLetterKey{row.list, row.sym}
	l := wl.letters[key]
	if l == nil {
		if wl.letters == nil {
			wl.letters = map[wlLetterKey]*wlLetter{}
		}
		l = &wlLetter{}
		wl.letters[key] = l
	}
	for {
		e, ok := gtx.Event(pointer.Filter{Target: l, Kinds: pointer.Enter | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		if p, ok := e.(pointer.Event); ok {
			l.over = p.Kind == pointer.Enter
		}
	}
	size := th.Measure(gtx, letter, wlLetterStyle)
	// The symbol's letters start a fifth of its line under the line's top, as a browser places them.
	top := max(0, name.Y/5-gtx.Dp(wlLetterRise))
	defer op.Offset(image.Pt(name.X+gtx.Dp(wlLetterGap), top)).Push(gtx.Ops).Pop()
	th.Label(gtx, letter, wlLetterStyle, wlLetterColour)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, l)
	area.Pop()
	pass.Pop()
	f := row.q.fresh
	tip := kit.Tip{Name: pages.QuoteTip(f)}
	if word := pages.FreshPill(f); tip.Name == pages.FreshTip(f) && word != "" {
		tip = kit.Tip{Name: word, Desc: tip.Name} // our sentence, on as many lines as it needs
	}
	l.spot.Layout(gtx, th, size, l.over, tip)
}

// forgetWatchLetters drops the letters of symbols that are in no list any more.
func (s *Shell) forgetWatchLetters() {
	wl := &s.watchlist
	for key := range wl.letters {
		if !wl.seenAll[key.sym] {
			delete(wl.letters, key)
		}
	}
	for key := range wl.dots {
		if !wl.seenAll[key.sym] {
			delete(wl.dots, key)
		}
	}
}

// The watchlist's market dot (measured on tradingview.com, 21 Dec 2026, pre-market): a row whose market is in
// its pre- or post-market hours has a dot of 6 after its symbol and data letter, 4 from them, centred on the
// symbol's line, #ff9800 before the open, titled "Pre-market". After the close the dot is blue, #2962ff, as the
// legend's Post-market item is (P: not seen). A market that is open or closed has none. The row's numbers
// are the regular session's meanwhile (Shell.rowQuote).
const (
	wlDotSize = 6
	wlDotGap  = 4
)

var wlDotColours = map[market.MarketStatus]color.NRGBA{
	market.PreMarket:  theme.Hex("#ff9800"),
	market.PostMarket: theme.Hex("#2962ff"),
}

// wlDotNames are the dots' tooltips, tradingview.com's titles.
var wlDotNames = map[market.MarketStatus]string{
	market.PreMarket:  "Pre-market",
	market.PostMarket: "Post-market",
}

// wlDot is a row's dot on screen, as wlLetter is its letter.
type wlDot struct {
	over bool
	spot kit.Spot
}

// markDots works out which rows have a dot in this frame, as the market tables say at the shell's clock.
func (s *Shell) markDots() {
	wl := &s.watchlist
	clear(wl.dotted)
	now := s.cfg.Now()
	for i := range wl.rows {
		sym := wl.rows[i].sym
		if sym == "" {
			continue
		}
		if st, _ := s.statusFor(sym, now); wlDotColours[st] != (color.NRGBA{}) {
			if wl.dotted == nil {
				wl.dotted = map[string]market.MarketStatus{}
			}
			wl.dotted[sym] = st
		}
	}
}

// rowDot is the market state whose dot row has, "" for none.
func (s *Shell) rowDot(row *wlRow) market.MarketStatus { return s.watchlist.dotted[row.sym] }

// layoutWatchDot draws row's dot after its symbol, whose text is name px large and at the origin, and its data
// letter, when it has one. The pointer passes through it to the row.
func (s *Shell) layoutWatchDot(gtx layout.Context, row *wlRow, name image.Point) {
	st := s.rowDot(row)
	if st == "" {
		return
	}
	wl, th := &s.watchlist, s.th
	x := name.X
	if row.q != nil {
		if letter, ok := pages.FreshMark(row.q.fresh); ok {
			x += gtx.Dp(wlLetterGap) + th.Measure(gtx, letter, wlLetterStyle).X
		}
	}
	key := wlLetterKey{row.list, row.sym}
	d := wl.dots[key]
	if d == nil {
		if wl.dots == nil {
			wl.dots = map[wlLetterKey]*wlDot{}
		}
		d = &wlDot{}
		wl.dots[key] = d
	}
	for {
		e, ok := gtx.Event(pointer.Filter{Target: d, Kinds: pointer.Enter | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		if p, ok := e.(pointer.Event); ok {
			d.over = p.Kind == pointer.Enter
		}
	}
	size := gtx.Dp(wlDotSize)
	defer op.Offset(image.Pt(x+gtx.Dp(wlDotGap), (name.Y-size)/2)).Push(gtx.Ops).Pop()
	box := image.Pt(size, size)
	kit.Fill(gtx, image.Rectangle{Max: box}, size/2, wlDotColours[st])
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: box}.Push(gtx.Ops)
	event.Op(gtx.Ops, d)
	area.Pop()
	pass.Pop()
	d.spot.Layout(gtx, th, box, d.over, kit.Tip{Name: wlDotNames[st]})
}
