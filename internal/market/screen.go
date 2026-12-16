package market

import (
	"encoding/json"

	"tradecraft/internal/series"
)

// Column is one of the screener's columns. Kind says how its numbers read: "text", "price", "percent",
// "number", "money" or "rating" (the technical rating, -1 to 1).
type Column struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Unit  string `json:"unit,omitempty"`
	Kind  string `json:"kind"`
	// Note is what the column's tooltip adds: how it differs from TradingView's.
	Note string `json:"note,omitempty"`
}

// ScreenFilter is one of the screener's filter pills: Column Op Value, with Value2 for "between" and Text for a
// text column's "is". Rules is our own custom condition, the rule builder's JSON, for the pill "Custom
// condition".
type ScreenFilter struct {
	Column string          `json:"column,omitempty"`
	Op     string          `json:"op,omitempty"` // ">", ">=", "<", "<=", "=", "between", "is"
	Value  float64         `json:"value,omitempty"`
	Value2 float64         `json:"value2,omitempty"`
	Text   string          `json:"text,omitempty"`
	Rules  json.RawMessage `json:"rules,omitempty"`
}

// ScreenQuery asks a market's screener ("us", "us-etf", "india", "crypto-pairs") for a page of rows.
type ScreenQuery struct {
	Market  string         `json:"market"`
	Filters []ScreenFilter `json:"filters,omitempty"`
	Columns []string       `json:"columns,omitempty"` // none: the market's own
	Sort    string         `json:"sort,omitempty"`
	Desc    bool           `json:"desc,omitempty"`
	Offset  int            `json:"offset,omitempty"`
	Limit   int            `json:"limit,omitempty"`
}

// ScreenRow is one symbol of the screener, its numbers and texts by column id. A column it has no value for is
// left out of both.
type ScreenRow struct {
	Symbol string             `json:"symbol"`
	Name   string             `json:"name,omitempty"`
	Values map[string]float64 `json:"values,omitempty"`
	Texts  map[string]string  `json:"texts,omitempty"`
}

// ScreenPage is a page of the screener: the columns a source fills, the rows, and how many rows pass the
// filters in all.
type ScreenPage struct {
	Columns []Column         `json:"columns"`
	Rows    []ScreenRow      `json:"rows"`
	Total   int              `json:"total"`
	Fresh   series.Freshness `json:"fresh,omitzero"`
	Missing *Missing         `json:"missing,omitempty"`
}

// HeatmapQuery asks for a market's heatmap ("us", "india", "crypto"), its tiles sized by SizeBy ("market_cap",
// the default, or "volume") and coloured by ColorBy ("change", the default).
type HeatmapQuery struct {
	Market  string `json:"market"`
	SizeBy  string `json:"sizeBy,omitempty"`
	ColorBy string `json:"colorBy,omitempty"`
}

// HeatTile is one symbol of the heatmap: Group is its sector, "" on an ungrouped map; Change in percent; Price
// its last price where the source has one, for the card under the pointer.
type HeatTile struct {
	Symbol string  `json:"symbol"`
	Name   string  `json:"name,omitempty"`
	Group  string  `json:"group,omitempty"`
	Size   float64 `json:"size"`
	Change float64 `json:"change"`
	Price  float64 `json:"price,omitempty"`
}

// HeatmapPage is a heatmap's tiles, the largest first.
type HeatmapPage struct {
	Tiles       []HeatTile       `json:"tiles"`
	Fresh       series.Freshness `json:"fresh,omitzero"`
	Missing     *Missing         `json:"missing,omitempty"`
	Attribution string           `json:"attribution,omitempty"`
}
