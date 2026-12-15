package providers

import "time"

// Your own files (data/imports/<NAME>.csv, internal/imports). getCandles reads them before any chain, so
// this declaration only says what they are: no network, and no freshness, since nobody but you knows how
// current a file is.

func init() {
	Register(&source{
		id: "csv",
		declare: func(Plan) Declaration {
			return Declaration{
				Name:   "CSV import",
				Serves: []Capability{{Class: CSV, Kind: Bars}},
				// Read from disk; the limit is there so every provider has one, and is never reached.
				Limits:      []Limit{{Per: time.Second, N: 1000}},
				Interactive: true,
				Rank:        10,
			}
		},
	})
}
