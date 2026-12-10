package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"

	"github.com/coder/websocket"

	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
)

// Deriv: synthetic indices like Volatility 75, Boom, Crash, Jump, Step, from Deriv's public
// market-data socket. No key or account.

const derivWS = "wss://api.derivws.com/trading/v1/options/ws/public"

var derivNative = map[string]int64{
	"1m": 60, "2m": 120, "3m": 180, "5m": 300, "10m": 600, "15m": 900, "30m": 1800,
	"1h": 3600, "2h": 7200, "4h": 14400, "8h": 28800, "1D": 86400,
}
var derivOrder = []string{"1m", "2m", "3m", "5m", "10m", "15m", "30m", "1h", "2h", "4h", "8h", "1D"}

const derivPage = 2000 // Deriv's most candles per request

// derivConn is one socket for a run of requests (a long chart is several 2,000-bar pages):
// ask sends a message and returns the reply to it.
type derivConn interface {
	ask(ctx context.Context, msg any) ([]byte, error)
	close()
}

// newDerivConn opens Deriv's socket lazily, on the first ask. Tests replace it.
var newDerivConn = func() derivConn { return &wsConn{} }

type wsConn struct {
	mu    sync.Mutex
	conn  *websocket.Conn
	err   error
	tried bool
}

func (w *wsConn) open(ctx context.Context) error {
	if w.tried {
		return w.err
	}
	w.tried = true
	dctx, cancel := context.WithTimeout(ctx, httpx.Timeout)
	defer cancel()
	// httpx.Client, so that the socket takes the proxy that the requests take (httpx.SetProxy).
	c, _, err := websocket.Dial(dctx, derivWS, &websocket.DialOptions{HTTPClient: httpx.Client})
	if err != nil {
		w.err = errors.New("Deriv couldn't be reached")
		if p := httpx.ProxyDown(derivWS, err); p != "" {
			w.err = errors.New("Deriv couldn't be reached: the proxy " + p + " didn't answer")
		}
		return w.err
	}
	c.SetReadLimit(64 << 20)
	w.conn = c
	return nil
}

func (w *wsConn) ask(ctx context.Context, msg any) ([]byte, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.open(ctx); err != nil {
		return nil, err
	}
	actx, cancel := context.WithTimeout(ctx, httpx.Timeout)
	defer cancel()
	payload, _ := json.Marshal(msg)
	if err := w.conn.Write(actx, websocket.MessageText, payload); err != nil {
		return nil, derivDropped(actx)
	}
	_, data, err := w.conn.Read(actx)
	if err != nil {
		return nil, derivDropped(actx)
	}
	return data, nil
}

func derivDropped(ctx context.Context) error {
	if ctx.Err() != nil {
		return errors.New("Deriv timed out")
	}
	return errors.New("Deriv dropped the connection")
}

func (w *wsConn) close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.conn != nil {
		w.conn.Close(websocket.StatusNormalClosure, "")
		w.conn = nil
	}
}

// derivAsk sends one message and checks the reply for Deriv's own error.
func derivAsk(ctx context.Context, c derivConn, msg any) ([]byte, error) {
	data, err := c.ask(ctx, msg)
	if err != nil {
		return nil, err
	}
	var j struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(data, &j) != nil {
		return nil, errors.New("Deriv sent something unreadable")
	}
	if j.Error != nil {
		return nil, fmt.Errorf("Deriv: %s", j.Error.Message)
	}
	return data, nil
}

type derivSymbol struct {
	key, symbol, name, market string
}

// derivList is Deriv's active symbols in its own order; keys are upper case because symbols are
// upper-cased on the way in and Deriv's own are mixed (frxEURUSD, stpRNG).
type derivList struct {
	byKey map[string]derivSymbol
	order []derivSymbol
}

func derivSymbols(ctx context.Context) *derivList {
	l, err := cached("deriv:symbols", sixHours, func() (*derivList, error) {
		c := newDerivConn()
		defer c.close()
		data, err := derivAsk(ctx, c, map[string]string{"active_symbols": "brief"})
		if err != nil {
			return nil, err
		}
		var j struct {
			ActiveSymbols []struct {
				UnderlyingSymbol     string `json:"underlying_symbol"`
				Symbol               string `json:"symbol"`
				UnderlyingSymbolName string `json:"underlying_symbol_name"`
				DisplayName          string `json:"display_name"`
				Market               string `json:"market"`
			} `json:"active_symbols"`
		}
		if err := json.Unmarshal(data, &j); err != nil {
			return nil, err
		}
		out := &derivList{byKey: map[string]derivSymbol{}}
		for _, s := range j.ActiveSymbols {
			symbol := s.UnderlyingSymbol
			if symbol == "" {
				symbol = s.Symbol
			}
			name := s.UnderlyingSymbolName
			if name == "" {
				name = s.DisplayName
			}
			d := derivSymbol{strings.ToUpper(symbol), symbol, name, s.Market}
			if prev, dup := out.byKey[d.key]; dup {
				// A Map keeps the first position and the last value.
				for i := range out.order {
					if out.order[i] == prev {
						out.order[i] = d
						break
					}
				}
			} else {
				out.order = append(out.order, d)
			}
			out.byKey[d.key] = d
		}
		return out, nil
	})
	if err != nil {
		return &derivList{byKey: map[string]derivSymbol{}}
	}
	return l
}

type derivCandle struct {
	Epoch jnum `json:"epoch"`
	Open  jnum `json:"open"`
	High  jnum `json:"high"`
	Low   jnum `json:"low"`
	Close jnum `json:"close"`
}

func parseDeriv(data []byte) ([]series.Candle, error) {
	var j struct {
		Candles []derivCandle `json:"candles"`
	}
	if err := json.Unmarshal(data, &j); err != nil {
		return nil, err
	}
	out := make([]series.Candle, len(j.Candles))
	for i, c := range j.Candles {
		out[i] = series.Candle{Time: int64(c.Epoch), Open: float64(c.Open), High: float64(c.High), Low: float64(c.Low), Close: float64(c.Close)}
	}
	return out, nil
}

// derivHistory is one ticks_history request; field order matches the Node app's message.
type derivHistory struct {
	TicksHistory string `json:"ticks_history"`
	Style        string `json:"style"`
	Granularity  int64  `json:"granularity"`
	Count        int    `json:"count"`
	End          any    `json:"end"`
}

func derivCandles(ctx context.Context, ticker, tf string, limit int) ([]series.Candle, error) {
	base := series.NativeBase(tf, derivOrder)
	if base == "" {
		return nil, fmt.Errorf("Deriv can't build a %s chart", tf)
	}
	out, err := func() ([]series.Candle, error) {
		symbol := ticker
		if d, ok := derivSymbols(ctx).byKey[ticker]; ok && d.symbol != "" {
			symbol = d.symbol
		}
		per := 1
		if base != tf {
			per = int(math.Ceil(float64(series.MustParseTf(tf).Seconds) / float64(derivNative[base])))
		}
		want := min(limit*per, series.MaxBars)
		var pages [][]series.Candle
		got := 0
		var end any = "latest"
		c := newDerivConn()
		defer c.close()
		for got < want {
			count := min(derivPage, want-got)
			data, err := derivAsk(ctx, c, derivHistory{symbol, "candles", derivNative[base], count, end})
			if err != nil {
				return nil, err
			}
			page, err := parseDeriv(data)
			if err != nil {
				return nil, errors.New("Deriv sent something unreadable")
			}
			pages = append(pages, page)
			got += len(page)
			if len(page) < count {
				break
			}
			end = page[0].Time - 1
		}
		return dedupe(joinPages(pages)), nil
	}()
	if err != nil {
		mark("deriv", false, err)
		return nil, err
	}
	mark("deriv", true, nil)
	return finishTf(out, base, tf, limit), nil
}
