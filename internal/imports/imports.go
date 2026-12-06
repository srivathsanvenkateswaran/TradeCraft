// Package imports reads your own CSV files: bars that chart as CSV:<NAME>, and signals that
// become an indicator. Port of quant-terminal/lib/imports.js.
//
// STUB: the API other packages build against. The imports port replaces the bodies.
package imports

import (
	"errors"

	"tradecraft/internal/series"
)

// Summary describes one imported bar file (GET /api/imports).
type Summary struct {
	Name   string `json:"name"`
	Symbol string `json:"symbol"`
	Bars   int    `json:"bars,omitempty"`
	Tf     string `json:"tf,omitempty"`
	Error  string `json:"error,omitempty"`
}

// ListImports lists data/imports/*.csv.
func ListImports() []Summary { return nil }

// CSVCandles charts CSV:<name> at tf, the most recent limit bars.
func CSVCandles(name, tf string, limit int) (series.Chart, error) {
	return series.Chart{}, errors.New("CSV imports aren't ported yet")
}
