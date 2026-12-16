package shell

import (
	"image"
	"image/color"
	"strings"
	"sync"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/notices"
	"tradecraft/internal/version"
)

// About TradeCraft: the main menu's last row on both surfaces, and the first row of the macOS menu bar's
// TradeCraft menu (CmdAbout). It says the version, the licences, whose data is shown and on what terms, and
// NOTICE's own words.
//
// TradingView Desktop's About window wasn't measured (measurements section 46): the dialog is the kit's at
// 400 dp wide, its parts' sizes and gaps (P). No wording of TradingView's is used.

// The About dialog's lengths, in dp (P).
const (
	aboutWidth    = 400
	aboutLogo     = 64 // the mark, as docs/BRAND.md draws it
	aboutGapS     = 4  // between a line and the next of its group
	aboutGapM     = 12 // between groups
	aboutGapL     = 20 // around the line between the app's part and the data's
	aboutButtons  = 8  // between the two buttons
	licencesRow   = 17 // a line of the licences, Small's line box
	licencesWidth = 100
)

// aboutNotice is NOTICE's sentences, quoted whole (stage 5 overview, Global Constraints).
const aboutNotice = `TradeCraft is an independent project. It is not affiliated with, endorsed by, or connected to TradingView, Inc. or Part-Time Quant. "TradingView" is a trademark of TradingView, Inc.`

// The dialog's other words.
const (
	aboutLicence  = "Free and open source, under the MIT or Apache 2.0 licence."
	aboutMarket   = "Market data comes from each provider under its own terms. Nothing in TradeCraft is financial advice."
	aboutCoinGeck = "Data provided by CoinGecko" // as providers' CoinGecko attribution (Terms.Attribution) says it
	aboutRepo     = "https://github.com/srivathsanvenkateswaran/TradeCraft"
)

// aboutVersion is what the dialog says after "Version": version.Short. The golden images give a fixed one.
var aboutVersion = version.Short

// aboutDialog is the dialog and the licences' dialog it opens.
type aboutDialog struct {
	dialog            kit.Dialog
	licencesBtn, repo kit.Button
	coingecko         kit.Button
	licences          licencesDialog
}

// licencesDialog shows notices.Text(), a line a row of a list, so that a frame lays out only what is in view.
type licencesDialog struct {
	dialog kit.Dialog
	list   kit.List
}

// aboutStates is each shell's About dialog, made when it is first opened and dropped when the shell closes.
var aboutStates sync.Map // *Shell to *aboutDialog

func (s *Shell) aboutOf() *aboutDialog {
	if v, ok := aboutStates.Load(s); ok {
		return v.(*aboutDialog)
	}
	a := &aboutDialog{}
	a.licencesBtn = kit.Button{Label: "Open-source licences"}
	a.repo = kit.Button{Label: "Source code"}
	a.coingecko = kit.Button{Kind: kit.Plain, Size: kit.Compact, Label: aboutCoinGeck}
	a.dialog = kit.Dialog{Title: "About TradeCraft", Width: aboutWidth, Body: s.layoutAbout}
	a.licences.dialog = kit.Dialog{Title: "Open-source licences", Wide: true, Fitted: true, Body: s.layoutLicences}
	v, loaded := aboutStates.LoadOrStore(s, a)
	if !loaded {
		s.onClose(func() { aboutStates.Delete(s) })
	}
	return v.(*aboutDialog)
}

func init() {
	addMenuRow(MenuMain, menuRow{ID: "about", Order: 90, Group: 9,
		Row: func(*Shell, menuCtx) (kit.MenuItem, bool) { return kit.MenuItem{Label: "About TradeCraft"}, true },
		Act: func(s *Shell, _ menuCtx) { s.openAbout() },
	})
}

// openAbout opens the dialog, unless it or another dialog is open.
func (s *Shell) openAbout() {
	a := s.aboutOf()
	if a.dialog.IsOpen(&s.host) || s.host.Modal() {
		return
	}
	a.dialog.Open(&s.host, &s.header.menu.Button)
}

// layoutAbout is the dialog's body: the mark and the name, the version, the licence and two buttons, a line,
// then the data's notices and NOTICE's sentences.
func (s *Shell) layoutAbout(gtx layout.Context) layout.Dimensions {
	a, th := s.aboutOf(), s.th
	if a.licencesBtn.Clicked(gtx) {
		a.licences.list = kit.List{RowHeight: licencesRow, Selected: -1, Heading: func(int) bool { return true }}
		a.licences.dialog.Open(&s.host, &a.licencesBtn)
	}
	if a.repo.Clicked(gtx) && s.cfg.OpenURL != nil {
		s.cfg.OpenURL(aboutRepo)
	}
	if a.coingecko.Clicked(gtx) && s.cfg.OpenURL != nil {
		s.cfg.OpenURL(attributions["coingecko"].link)
	}
	width, y := gtx.Constraints.Max.X, 0
	dp := func(v unit.Dp) int { return gtx.Dp(v) }
	// place draws w at y, centred when centre is set, and moves y under it.
	place := func(centre bool, gap unit.Dp, w layout.Widget) {
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(width, 1<<20)}
		m := op.Record(gtx.Ops)
		d := w(lgtx)
		c := m.Stop()
		x := 0
		if centre {
			x = (width - d.Size.X) / 2
		}
		at := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		c.Add(gtx.Ops)
		at.Pop()
		y += d.Size.Y + dp(gap)
	}
	text := func(st kit.TextStyle, col color.NRGBA, s string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return th.Wrapped(gtx, s, st, col) }
	}
	place(true, aboutGapM, func(gtx layout.Context) layout.Dimensions {
		n := gtx.Dp(aboutLogo)
		Logo(gtx, image.Point{}, n)
		return layout.Dimensions{Size: image.Pt(n, n)}
	})
	place(true, aboutGapS, text(kit.Title, th.Text, "TradeCraft"))
	place(true, aboutGapM, text(kit.Body, th.Muted, "Version "+aboutVersion()))
	place(true, aboutGapM, text(kit.Small, th.Text, aboutLicence))
	place(true, aboutGapL, func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		l := a.licencesBtn.Layout(gtx, th)
		lc := m.Stop()
		m = op.Record(gtx.Ops)
		r := a.repo.Layout(gtx, th)
		rc := m.Stop()
		lc.Add(gtx.Ops)
		at := op.Offset(image.Pt(l.Size.X+gtx.Dp(aboutButtons), 0)).Push(gtx.Ops)
		rc.Add(gtx.Ops)
		at.Pop()
		return layout.Dimensions{Size: image.Pt(l.Size.X+gtx.Dp(aboutButtons)+r.Size.X, max(l.Size.Y, r.Size.Y))}
	})
	kit.Fill(gtx, image.Rect(0, y, width, y+max(1, gtx.Dp(1))), 0, th.Border)
	y += max(1, gtx.Dp(1)) + dp(aboutGapL)
	place(false, aboutGapS, text(kit.Small, th.Muted, attributions["fred"].text))
	place(false, aboutGapS, func(gtx layout.Context) layout.Dimensions { return a.coingecko.Layout(gtx, th) })
	place(false, aboutGapM, text(kit.Small, th.Muted, aboutMarket))
	place(false, 0, text(kit.Small, th.Muted, aboutNotice))
	return layout.Dimensions{Size: image.Pt(width, y)}
}

// licenceLines is notices.Text() broken into lines of at most licencesWidth characters, between words where it can.
var licenceLines = sync.OnceValue(func() []string {
	var out []string
	for _, line := range strings.Split(strings.TrimRight(notices.Text(), "\n"), "\n") {
		line = strings.TrimRight(line, " \t\r")
		for len([]rune(line)) > licencesWidth {
			r := []rune(line)
			cut := strings.LastIndex(string(r[:licencesWidth]), " ")
			if cut <= 0 {
				cut = len(string(r[:licencesWidth]))
			}
			out = append(out, line[:cut])
			line = strings.TrimLeft(line[cut:], " ")
		}
		out = append(out, line)
	}
	return out
})

// layoutLicences is the licences' body: the lines, from the top when it opens.
func (s *Shell) layoutLicences(gtx layout.Context) layout.Dimensions {
	l, th := &s.aboutOf().licences, s.th
	lines := licenceLines()
	pad := gtx.Dp(20)
	return l.list.Layout(gtx, th, len(lines), func(gtx layout.Context, i int, _ kit.RowState) layout.Dimensions {
		at := op.Offset(image.Pt(pad, 0)).Push(gtx.Ops)
		lgtx := gtx
		lgtx.Constraints.Max.X = max(0, gtx.Constraints.Max.X-2*pad)
		th.Label(lgtx, lines[i], kit.Small, th.Text)
		at.Pop()
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(licencesRow))}
	})
}
