package shell

import (
	"context"

	"tradecraft/internal/market"
)

// Every chart of a shell with a market source asks for its events (chartevents.go). The other tests' sources
// answer only what their own panels ask, so here each says that its symbols have none.

func (m *detailsMarket) Events(context.Context, string, int64, int64, []market.EventKind) ([]market.ChartEvent, error) {
	return nil, nil
}

func (d *stockData) Events(context.Context, string, int64, int64, []market.EventKind) ([]market.ChartEvent, error) {
	return nil, nil
}

func (figuresMarket) Events(context.Context, string, int64, int64, []market.EventKind) ([]market.ChartEvent, error) {
	return nil, nil
}
