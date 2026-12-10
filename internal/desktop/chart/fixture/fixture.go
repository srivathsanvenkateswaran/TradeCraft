// Package fixture holds the 50,000-bar 1h series that the chart engine's tests,
// golden images and benchmarks share. The bars are generated (see Synth), not recorded.
// It imports nothing from gioui.org.
package fixture

import (
	"compress/gzip"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"

	"tradecraft/internal/series"
)

const (
	Symbol   = "DEMO" // what the window shows for the fixture's bars
	Tf       = "1h"
	Provider = "Generated"
)

// DailyFile is the generated daily series, relative to the repository root.
const DailyFile = "quant-terminal/test/fixtures/btc-1d.json"

// FileName is the fixture file, stored next to fixture.go. The name is older than its
// contents: the bars are generated.
const FileName = "btcusdt-1h-50k.csv.gz"

var header = []string{"time", "open", "high", "low", "close", "volume"}

// Parse reads a gzip-compressed CSV with the header time,open,high,low,close,volume.
func Parse(r io.Reader) ([]series.Candle, error) {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return nil, fmt.Errorf("fixture: %w", err)
	}
	defer zr.Close()
	cr := csv.NewReader(zr)
	cr.FieldsPerRecord = len(header)
	head, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("fixture: header: %w", err)
	}
	for i, h := range header {
		if head[i] != h {
			return nil, fmt.Errorf("fixture: header column %d is %q, want %q", i, head[i], h)
		}
	}
	var out []series.Candle
	for {
		row, err := cr.Read()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("fixture: %w", err)
		}
		t, err := strconv.ParseInt(row[0], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("fixture: row %d time: %w", len(out)+1, err)
		}
		var f [5]float64
		for i := range f {
			if f[i], err = strconv.ParseFloat(row[i+1], 64); err != nil {
				return nil, fmt.Errorf("fixture: row %d %s: %w", len(out)+1, header[i+1], err)
			}
		}
		out = append(out, series.Candle{Time: t, Open: f[0], High: f[1], Low: f[2], Close: f[3], Volume: f[4]})
	}
}

// LoadFile parses the fixture at path.
func LoadFile(path string) ([]series.Candle, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Parse(f)
}

// Load reads the fixture next to this source file. It works for go test and go run
// inside a checkout.
func Load() ([]series.Candle, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return nil, errors.New("fixture: cannot locate source directory")
	}
	return LoadFile(filepath.Join(filepath.Dir(file), FileName))
}
