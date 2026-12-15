package series

// FreshKind is how current an answer is (the data design's "Delays, gaps and how the app shows them").
type FreshKind string

const (
	Live         FreshKind = "live"
	LivePartial  FreshKind = "live-partial" // one venue (Alpaca IEX): volume undercounted
	Delayed      FreshKind = "delayed"      // DelayMin minutes
	EndOfDay     FreshKind = "eod"
	Indicative   FreshKind = "indicative"
	NotExchange  FreshKind = "not-exchange" // a broker's own prices (OANDA)
	UnknownDelay FreshKind = "unknown-delay"
	StandIn      FreshKind = "stand-in" // another instrument
)

// Freshness says how current an answer is, who gave it, why, and what would make it better. The zero value
// is an answer nobody has said anything about (an imported file, the offline fixture), and is left out of JSON.
type Freshness struct {
	Kind     FreshKind `json:"kind,omitempty"`
	DelayMin int       `json:"delayMin,omitempty"`
	Venue    string    `json:"venue,omitempty"`  // "IEX"
	Source   string    `json:"source,omitempty"` // the provider's display name
	Reason   string    `json:"reason,omitempty"` // our words: "CME charges for live futures data"
	Fix      string    `json:"fix,omitempty"`    // a provider id whose key would make it better
}

// staleness orders the kinds from the most current to the least. A stand-in is last: its prices aren't the
// symbol's at all.
var staleness = map[FreshKind]int{
	Live:         1,
	LivePartial:  2,
	NotExchange:  3,
	Indicative:   4,
	Delayed:      5,
	UnknownDelay: 6,
	EndOfDay:     7,
	StandIn:      8,
}

// Worse is the less current of two (a spread or a joined chart takes the worse side's). A zero Freshness
// says nothing and loses to the other; between two delays the longer one is worse; a tie keeps a.
func Worse(a, b Freshness) Freshness {
	ra, rb := staleness[a.Kind], staleness[b.Kind]
	switch {
	case ra == 0:
		return b
	case rb == 0:
		return a
	case rb > ra:
		return b
	case rb == ra && a.Kind == Delayed && b.DelayMin > a.DelayMin:
		return b
	}
	return a
}
