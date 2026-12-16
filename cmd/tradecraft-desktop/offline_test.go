package main

import (
	"context"

	"tradecraft/internal/hub"
	"tradecraft/internal/market"
)

// The tests ask no source on the network (netguard_test.go fails them if they do): the panels' data, the
// watchlist's details among them, is a market that answers nothing, and the hub has no socket, no bars and no
// quotes. A test that wants either sets marketSource or liveOptions itself and puts this one back.
func init() {
	marketSource = offlineMarket{}
	liveOptions = &hub.Options{}
}

type offlineMarket struct{}

func (offlineMarket) Details(context.Context, string) (market.Details, error) {
	return market.Details{}, errOffline
}
func (offlineMarket) News(context.Context, market.NewsQuery) (market.NewsPage, error) {
	return market.NewsPage{}, errOffline
}
func (offlineMarket) Calendar(context.Context, market.CalendarQuery) (market.CalendarPage, error) {
	return market.CalendarPage{}, errOffline
}
func (offlineMarket) Screen(context.Context, market.ScreenQuery) (market.ScreenPage, error) {
	return market.ScreenPage{}, errOffline
}
func (offlineMarket) Heatmap(context.Context, market.HeatmapQuery) (market.HeatmapPage, error) {
	return market.HeatmapPage{}, errOffline
}
func (offlineMarket) Metrics(context.Context, string) ([]market.Metric, error) {
	return nil, errOffline
}
func (offlineMarket) MetricSeries(context.Context, string, string, string) (market.MetricSeries, error) {
	return market.MetricSeries{}, errOffline
}
func (offlineMarket) Financials(context.Context, string, string) (market.Financials, error) {
	return market.Financials{}, errOffline
}
func (offlineMarket) Events(context.Context, string, int64, int64, []market.EventKind) ([]market.ChartEvent, error) {
	return nil, errOffline
}
func (offlineMarket) Dividends(context.Context, string) ([]market.ChartEvent, error) {
	return nil, errOffline
}
