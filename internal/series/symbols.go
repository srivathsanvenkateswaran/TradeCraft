package series

// CryptoExchanges are the exchanges whose symbol ids (BINANCE:BTCUSDT) are crypto. It is the one list: the
// providers, the live socket planner and the trading hours all read it, and none of them may keep a copy.
var CryptoExchanges = []string{"BINANCE", "COINBASE", "KRAKEN", "BYBIT", "BLOFIN"}
