// Command gen writes the chart fixture, btcusdt-1h-50k.csv.gz.
//
// It ran once, on 2026-12-06, and must not be rerun casually: the golden images and
// benchmark numbers depend on the committed bytes.
//
// providers.LoadCandles caps a request at 50,000 bars and returns the still-forming bar
// as the last one. The fixture holds only closed bars, so gen drops the forming bar and
// fetches the one older bar it displaced straight from Binance.
package main

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
)

const want = 50000

func main() {
	out := flag.String("out", "internal/desktop/chart/fixture/btcusdt-1h-50k.csv.gz", "output file")
	flag.Parse()
	if err := run(*out); err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
}

func run(out string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	ch, err := providers.LoadCandles(ctx, fixture.Symbol, fixture.Tf, want)
	if err != nil {
		return err
	}
	if ch.Provider != fixture.Provider {
		return fmt.Errorf("provider %q, want %q", ch.Provider, fixture.Provider)
	}
	bars := ch.Candles
	if len(bars) != want {
		return fmt.Errorf("loader returned %d bars, want %d", len(bars), want)
	}
	now := time.Now().Unix()
	if last := bars[len(bars)-1]; last.Time+3600 > now {
		bars = bars[:len(bars)-1]
		older, err := olderBar(ctx, bars[0].Time)
		if err != nil {
			return err
		}
		if older.Time >= bars[0].Time {
			return fmt.Errorf("prepended bar %d is not older than %d", older.Time, bars[0].Time)
		}
		bars = append([]series.Candle{older}, bars...)
	}
	if len(bars) != want {
		return fmt.Errorf("%d bars, want %d", len(bars), want)
	}
	for i, b := range bars {
		if b.Time+3600 > now {
			return fmt.Errorf("bar %d (time %d) is still open", i, b.Time)
		}
		if i > 0 && b.Time <= bars[i-1].Time {
			return fmt.Errorf("bar %d time %d not after %d", i, b.Time, bars[i-1].Time)
		}
	}
	return write(out, bars)
}

// olderBar fetches the 1h bar that closed just before firstTime (UTC seconds).
func olderBar(ctx context.Context, firstTime int64) (series.Candle, error) {
	url := fmt.Sprintf("https://api.binance.com/api/v3/klines?symbol=BTCUSDT&interval=1h&limit=1&endTime=%d", firstTime*1000-1)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return series.Candle{}, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return series.Candle{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return series.Candle{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return series.Candle{}, fmt.Errorf("binance %s: %s", resp.Status, body)
	}
	var rows [][]json.RawMessage
	if err := json.Unmarshal(body, &rows); err != nil {
		return series.Candle{}, err
	}
	if len(rows) != 1 || len(rows[0]) < 6 {
		return series.Candle{}, fmt.Errorf("binance returned %d rows", len(rows))
	}
	r := rows[0]
	var ms int64
	if err := json.Unmarshal(r[0], &ms); err != nil {
		return series.Candle{}, err
	}
	var f [5]float64
	for i := range f {
		var s string
		if err := json.Unmarshal(r[i+1], &s); err != nil {
			return series.Candle{}, err
		}
		if f[i], err = strconv.ParseFloat(s, 64); err != nil {
			return series.Candle{}, err
		}
	}
	return series.Candle{Time: ms / 1000, Open: f[0], High: f[1], Low: f[2], Close: f[3], Volume: f[4]}, nil
}

func write(path string, bars []series.Candle) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	zw, err := gzip.NewWriterLevel(f, gzip.BestCompression)
	if err != nil {
		f.Close()
		return err
	}
	fmtF := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	io.WriteString(zw, "time,open,high,low,close,volume\n")
	for _, b := range bars {
		fmt.Fprintf(zw, "%d,%s,%s,%s,%s,%s\n", b.Time, fmtF(b.Open), fmtF(b.High), fmtF(b.Low), fmtF(b.Close), fmtF(b.Volume))
	}
	if err := zw.Close(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
