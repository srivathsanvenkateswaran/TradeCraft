package backtest

// The example strategies the tester offers (JS EXAMPLE_STRATEGIES), in their JS order.
const examplesJSON = `{
  "EMA cross (9/21)": {
    "indicators": { "fast": { "id": "ema", "params": { "length": 9 } }, "slow": { "id": "ema", "params": { "length": 21 } } },
    "entryLong": [{ "left": "fast", "op": "crossesAbove", "right": "slow" }],
    "exitLong": [{ "left": "fast", "op": "crossesBelow", "right": "slow" }]
  },
  "RSI mean reversion (30/55)": {
    "indicators": { "rsi": { "id": "rsi", "params": { "length": 14 } } },
    "entryLong": [{ "left": "rsi", "op": "crossesAbove", "right": 30 }],
    "exitLong": [{ "left": "rsi", "op": "crossesAbove", "right": 55 }],
    "stopLossPct": 8
  },
  "Supertrend follow": {
    "indicators": { "st": { "id": "supertrend", "params": { "atrLength": 10, "factor": 3 }, "output": "direction" } },
    "entryLong": [{ "left": "st", "op": "<", "right": 0 }],
    "exitLong": [{ "left": "st", "op": ">", "right": 0 }]
  },
  "MACD + 200 EMA trend filter": {
    "indicators": { "macd": { "id": "macd", "params": {} }, "trend": { "id": "ema", "params": { "length": 200 } } },
    "entryLong": [
      { "left": "macd.macd", "op": "crossesAbove", "right": "macd.signal" },
      { "left": "close", "op": ">", "right": "trend" }
    ],
    "exitLong": [{ "left": "macd.macd", "op": "crossesBelow", "right": "macd.signal" }]
  },
  "Bollinger breakout": {
    "indicators": { "bb": { "id": "bb", "params": { "length": 20, "mult": 2 } } },
    "entryLong": [{ "left": "close", "op": "crossesAbove", "right": "bb.upper" }],
    "exitLong": [{ "left": "close", "op": "crossesBelow", "right": "bb.basis" }],
    "trailingStopPct": 10
  }
}`

var examples = func() *Object {
	v, err := Decode([]byte(examplesJSON))
	if err != nil {
		panic(err)
	}
	return v.(*Object)
}()

// ExampleNames lists the example strategies in order.
func ExampleNames() []string { return examples.Keys() }

// ExampleStrategies returns a fresh copy of the example strategies, keyed by name in order.
func ExampleStrategies() *Object { return examples.Clone() }

// Example returns a fresh copy of one example strategy, or nil.
func Example(name string) *Object {
	v, _ := examples.Get(name)
	o, _ := v.(*Object)
	return o.Clone()
}
