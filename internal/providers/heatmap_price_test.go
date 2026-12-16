package providers

import (
	"context"
	"testing"

	"tradecraft/internal/market"
)

// A tile carries its last price, for the heatmap's card under the pointer: a stock's close, and a coin's
// pair's price on Binance where its change comes from there.
func TestHeatmapTilesHaveTheirPrice(t *testing.T) {
	withScreenNet(t, nil, &screenNet{nasdaq: []map[string]any{nqRow("AAA", 12.5, 1, 1000, 5e9, "Energy")}})
	h, err := Heatmap(context.Background(), market.HeatmapQuery{Market: "us"})
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Tiles) != 1 || h.Tiles[0].Price != 12.5 {
		t.Errorf("the US tile is %+v", h.Tiles)
	}
	c, err := Heatmap(context.Background(), market.HeatmapQuery{Market: "crypto"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tile := range c.Tiles {
		if tile.Price <= 0 {
			t.Errorf("the coin %q has no price: %+v", tile.Name, tile)
		}
	}
}
