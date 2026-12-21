package shell

import (
	"strings"
	"testing"
)

// The search footer names where forex comes from: Deriv, then Yahoo, with an OANDA token first
// (internal/providers' forex chain). It said Kraken, the last stand-in, on 21 Dec 2026.
func TestSearchHintNamesForexsSources(t *testing.T) {
	if !strings.Contains(searchHint, "Forex: Deriv") || strings.Contains(searchHint, "Forex: Kraken") {
		t.Fatalf("search hint %q", searchHint)
	}
}
