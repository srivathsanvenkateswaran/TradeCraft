package screener

import (
	"slices"
	"testing"

	"tradecraft/internal/market"
)

// A market's default screen has TradingView's Overview columns, less those no source of the market fills:
// crypto pairs have no market cap and no sector, India no market cap.
func TestDefaultScreensPerMarket(t *testing.T) {
	for mkt, want := range map[string]struct {
		name    string
		columns []string
	}{
		"us":           {"All stocks", []string{"close", "change", "volume", "market_cap", "sector"}},
		"us-etf":       {"All ETFs", []string{"close", "change", "volume"}},
		"india":        {"All stocks", []string{"close", "change", "volume", "sector"}},
		"crypto-pairs": {"All pairs", []string{"close", "change", "volume"}},
	} {
		s := defaultScreen(mkt)
		if s.Name != want.name || s.Market != mkt || s.Tab != tabOverview || s.ID != "" || !slices.Equal(s.Columns, want.columns) {
			t.Errorf("%s: the default screen is %+v", mkt, s)
		}
		for _, c := range s.Columns {
			if !scrFills(mkt, c) {
				t.Errorf("%s: the default screen has %s, which no source of the market fills", mkt, c)
			}
		}
		q := s.query(200, 100)
		if q.Market != mkt || q.Offset != 200 || q.Limit != 100 || q.Sort != "" || len(q.Filters) != 0 || !slices.Equal(q.Columns, want.columns) {
			t.Errorf("%s: the query is %+v", mkt, q)
		}
	}
	// A market this version doesn't know has the stock screener's screen, on the US.
	if s := defaultScreen("moon"); s.Market != "us" {
		t.Errorf("an unknown market's screen is %+v", s)
	}
}

// The column sets are tabs: each has the columns of its set that the market fills, and a tab none of whose
// columns a market fills isn't offered.
func TestColumnTabsSwitchColumns(t *testing.T) {
	s := defaultScreen("us")
	tabs := tabsOf("us")
	if len(tabs) != 2 || tabs[0].ID != tabOverview || tabs[0].Name != "Overview" || tabs[1].ID != tabTechnicals || tabs[1].Name != "Technicals" {
		t.Fatalf("the US tabs are %+v", tabs)
	}
	s.setTab(tabTechnicals)
	if s.Tab != tabTechnicals || !slices.Equal(s.Columns, []string{"close", "rating", "rsi", "macd", "macd_signal", "sma20", "sma50", "sma200", "ema20", "ema50", "ema200"}) {
		t.Errorf("Technicals has %v", s.Columns)
	}
	if q := s.query(0, 100); !slices.Equal(q.Columns, s.Columns) {
		t.Errorf("the query asks for %v", q.Columns)
	}
	s.setTab(tabOverview)
	if !slices.Equal(s.Columns, defaultScreen("us").Columns) {
		t.Errorf("back on Overview: %v", s.Columns)
	}
	// A sort by a column the new tab doesn't show stays: the source sorts by any column it fills.
	s.Sort, s.Desc = "rsi", true
	s.setTab(tabOverview)
	if q := s.query(0, 50); q.Sort != "rsi" || !q.Desc {
		t.Errorf("the sort went with the tab: %+v", q)
	}
	s.setTab("later")
	if s.Tab != tabOverview {
		t.Errorf("an unknown tab was taken: %q", s.Tab)
	}
}

// A filter on a column the market doesn't fill isn't sent, and a custom condition always is.
func TestTheQuerySendsOnlyWhatTheMarketFills(t *testing.T) {
	s := defaultScreen("crypto-pairs")
	s.Filters = []market.ScreenFilter{
		{Column: "market_cap", Op: ">", Value: 1e10},
		{Column: "change", Op: ">", Value: 5},
		{Rules: []byte(`{"rules":[{"left":"close","op":">","right":1}]}`)},
	}
	q := s.query(0, 100)
	if len(q.Filters) != 2 || q.Filters[0].Column != "change" || len(q.Filters[1].Rules) == 0 {
		t.Errorf("the query's filters are %+v", q.Filters)
	}
}
