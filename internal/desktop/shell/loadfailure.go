package shell

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/series"
)

// What the chart's message says of a load that failed (the data design's "Missing data"; measurements 14.2
// for the card). The providers' chain names the sources it asked and how each went, and those of the
// symbol's market that have no key (series.Tried): in process on the desktop, and in the 502's "tried" for a
// page. The card's text is that list in plain words, "Upstox (not set), Yahoo (no such symbol)", under the
// title "Couldn't load NSE:XYZ on 1D."; the error's own text, with the hosts and the HTTP statuses, stays in
// the log and in the header's data sources. When a source only lacks its key the card offers it: the missing
// view's link (pages.KeyLink), which opens Settings › Data at that provider. On a browser on another machine,
// where keys aren't typed, the card says instead where that key is added (series.Tried's KeyOnHost).

// failureDetail is the line under the title for the load that failed: the sources tried, or the error's text
// when it names none.
func (s *Shell) failureDetail() string {
	tried := series.TriedOf(s.loadErr)
	if len(tried) == 0 {
		return s.loadErr.Error()
	}
	text := pages.TriedText(tried)
	for _, t := range tried {
		if t.NoKey && t.KeyOnHost {
			text += ". " + keyOnHostText(t)
			break
		}
	}
	return text
}

// keyOnHostText is where the key of t, a source a browser on another machine can't add one for, is added.
func keyOnHostText(t series.Tried) string {
	name := t.Source
	if name == "" {
		name = pages.ProviderName(t.ID)
	}
	return "A key for " + name + " is added on the computer TradeCraft runs on."
}

// missingKey is the provider whose key the failed load lacked, the first the chain would ask; "" for none.
func (s *Shell) missingKey() string {
	if s.loading || s.loadErr == nil {
		return ""
	}
	for _, t := range series.TriedOf(s.loadErr) {
		if t.NoKey && t.ID != "" && !t.KeyOnHost {
			return t.ID
		}
	}
	return ""
}

// keyOfferEvents does the link's clicks. They are read also in a frame that doesn't draw it, so that none is
// left for later.
func (s *Shell) keyOfferEvents(gtx layout.Context) {
	for s.msgLink.Clicked(gtx) {
		if s.msgKey != "" {
			s.openDataSettings(s.msgKey)
		}
	}
}

// keyOffer records the link to the key the failed load lacked, at most width px wide, and whether there is
// one.
func (s *Shell) keyOffer(gtx layout.Context, width int) (centred, bool) {
	s.msgKey = s.missingKey()
	if s.msgKey == "" {
		return centred{}, false
	}
	s.msgLink.Kind, s.msgLink.Label = kit.Plain, pages.KeyLink(s.msgKey)
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(width, 1<<20)}
	m := op.Record(gtx.Ops)
	d := s.msgLink.Layout(lgtx, s.th)
	return centred{m.Stop(), d.Size}, true
}
