package live

import (
	"encoding/json"
	"math"
	"strconv"

	"tradecraft/internal/series"
)

// ParseKline reads one message of a Binance kline stream,
// {"e":"kline",…,"k":{"t":1717200000000,"o":"67000.5","h":"…","l":"…","c":"…","v":"…",…}}, into the bar
// it updates: t is the bar's open in milliseconds, the prices and the volume are decimal strings. As in
// the browser, which reads them with +k.o, a field may also be a JSON number. It returns false for any
// other message (a subscription's {"result":null}), for broken JSON, and for a bar with a field that
// isn't a finite number, which the chart would drop anyway (1a Ruling KK).
func ParseKline(msg []byte) (series.Candle, bool) {
	// The bar is read into a map: encoding/json matches a struct's fields without regard to case, and a
	// kline also has T (its close time), L (a trade id) and V (the taker volume).
	var m struct {
		K map[string]json.RawMessage `json:"k"`
	}
	if json.Unmarshal(msg, &m) != nil || m.K == nil {
		return series.Candle{}, false
	}
	var f [6]float64
	for i, key := range []string{"t", "o", "h", "l", "c", "v"} {
		v, ok := number(m.K[key])
		if !ok {
			return series.Candle{}, false
		}
		f[i] = v
	}
	return series.Candle{Time: int64(f[0] / 1000), Open: f[1], High: f[2], Low: f[3], Close: f[4], Volume: f[5]}, true
}

// number reads a JSON number, or a string holding one, as a finite float.
func number(raw json.RawMessage) (float64, bool) {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		var n json.Number
		if json.Unmarshal(raw, &n) != nil {
			return 0, false
		}
		s = string(n)
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}
