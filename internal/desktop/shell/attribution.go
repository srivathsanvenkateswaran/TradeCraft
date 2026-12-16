package shell

import (
	"strings"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit"
)

// What the providers' terms ask to be shown where their data is (data design, "Terms and attribution"):
// CoinGecko's line with a link wherever its figures show, and FRED's notice in Settings › Data and on a FRED
// chart's freshness tooltip. Binance Vision's bars show nothing; Settings warns about them while browsers
// on other machines are paired (datasettings.go).
//
// The words are the providers' declarations' (internal/providers, Terms.Attribution), which the shell can't
// import: attribution_test.go holds the two together.

// attributions is each provider's words and where its link goes, by its id.
var attributions = map[string]struct{ text, link string }{
	"coingecko": {"Data provided by CoinGecko", "https://www.coingecko.com/"},
	"fred":      {"This product uses the FRED® API but is not endorsed or certified by the Federal Reserve Bank of St. Louis.", ""},
}

// attributionFor is what has to be shown beside data from source, a provider's id or its name as an
// answer has it ("CoinGecko"); "" for a source that asks for nothing.
func attributionFor(source string) string {
	return attributions[strings.ToLower(strings.TrimSpace(source))].text
}

// attributionLine is the line a panel draws under what a source gave it. A panel keeps one for each place
// it shows such data in.
type attributionLine struct {
	link kit.Button
}

// Layout draws the source's attribution over the constraints' width: a button that opens the provider's
// site when its terms ask for a link, else the words. It takes no room for a source that asks for nothing.
func (a *attributionLine) Layout(s *Shell, gtx layout.Context, source string) layout.Dimensions {
	at := attributions[strings.ToLower(strings.TrimSpace(source))]
	if a.link.Clicked(gtx) && at.link != "" && s.cfg.OpenURL != nil {
		s.cfg.OpenURL(at.link)
	}
	switch {
	case at.text == "":
		return layout.Dimensions{}
	case at.link == "":
		return s.th.Wrapped(gtx, at.text, kit.Body, s.th.Muted)
	}
	a.link.Kind, a.link.Size, a.link.Label = kit.Plain, kit.Compact, at.text
	return a.link.Layout(gtx, s.th)
}
