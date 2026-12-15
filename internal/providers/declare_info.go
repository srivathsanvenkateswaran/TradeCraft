package providers

import (
	"time"

	"tradecraft/internal/series"
)

// The keyless reference and news sources: Forex Factory's weekly calendar (screener.go) and the crypto news
// feeds (internal/marketinfo). None serves bars.

func init() {
	minutes := series.Freshness{Kind: series.UnknownDelay, Reason: "updated every few minutes"}
	Register(&source{
		id: "forexfactory",
		declare: func(Plan) Declaration {
			return Declaration{
				Name:   "Forex Factory",
				Serves: []Capability{{Class: Economic, Kind: Calendar, Fresh: minutes}},
				// Reported (not confirmed): 2 requests per 5 minutes per file, then "Request Denied" for 5
				// minutes. The calendar is kept 30 minutes (screener.go), so a few requests an hour reach it.
				Limits:      []Limit{{Per: 5 * time.Minute, N: 2}},
				Interactive: true,
				Rank:        50,
				Hosts:       []string{"nfs.faireconomy.media"},
			}
		},
	})
	Register(&source{
		id: "rss",
		declare: func(Plan) Declaration {
			return Declaration{
				Name:        "News feeds",
				Serves:      []Capability{{Class: Crypto, Kind: News, Fresh: minutes}},
				Limits:      []Limit{{Per: time.Minute, N: 30}}, // polite polling
				Terms:       Terms{Attribution: "Headlines and links from each publisher's own feed"},
				Interactive: true,
				Rank:        50,
				Hosts:       []string{"cointelegraph.com", "decrypt.co"},
			}
		},
	})
}
