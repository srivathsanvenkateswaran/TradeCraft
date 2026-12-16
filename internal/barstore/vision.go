package barstore

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"tradecraft/internal/series"
)

// visionInterval is Binance Vision's name for each stored interval.
var visionInterval = map[string]string{"1s": "1s", "1m": "1m", "1h": "1h", "1D": "1d"}

// VisionFile is the name of Binance Vision's monthly file of klines, "BTCUSDT-1m-2024-01.zip". Its checksum
// is in a file of that name with ".CHECKSUM" after it.
func VisionFile(symbol, interval string, month time.Time) (string, error) {
	name, ok := visionInterval[interval]
	if !ok {
		return "", fmt.Errorf("the bar store keeps no %q bars", interval)
	}
	if symbol == "" || strings.Trim(symbol, "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-") != "" {
		return "", fmt.Errorf("%q isn't a symbol of Binance's", symbol)
	}
	return fmt.Sprintf("%s-%s-%s.zip", symbol, name, month.UTC().Format("2006-01")), nil
}

// ParseVision is the bars in one of Binance Vision's monthly files, in order. zipped is the file and checksum
// what its .CHECKSUM file says: "<sha256 in hex>  <name of the file>". An error means that nothing of the
// file should be used: it isn't the one the checksum is for, or a row isn't a bar of that month.
//
// The month can lack bars (Binance was down) and is complete otherwise: KeepVisionMonth stores it so.
func ParseVision(zipped, checksum []byte, symbol, interval string, month time.Time) ([]series.Candle, error) {
	name, err := VisionFile(symbol, interval, month)
	if err != nil {
		return nil, err
	}
	bars, err := parseVision(zipped, checksum, name, seconds[interval], month.UTC())
	if err != nil {
		return nil, fmt.Errorf("Binance Vision's %s: %w", name, err)
	}
	return bars, nil
}

func parseVision(zipped, checksum []byte, name string, sec int64, month time.Time) ([]series.Candle, error) {
	fields := strings.Fields(string(checksum))
	if len(fields) != 2 || strings.TrimPrefix(fields[1], "*") != name {
		return nil, errors.New("the checksum isn't this file's")
	}
	if sum := sha256.Sum256(zipped); !strings.EqualFold(fields[0], hex.EncodeToString(sum[:])) {
		return nil, errors.New("the file doesn't have its checksum, so it didn't arrive whole")
	}
	z, err := zip.NewReader(bytes.NewReader(zipped), int64(len(zipped)))
	if err != nil {
		return nil, err
	}
	if want := strings.TrimSuffix(name, ".zip") + ".csv"; len(z.File) != 1 || z.File[0].Name != want {
		return nil, fmt.Errorf("it doesn't hold %s alone", want)
	}
	f, err := z.File[0].Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()

	y, m, _ := month.Date()
	start, end := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC).Unix(), time.Date(y, m+1, 1, 0, 0, 0, 0, time.UTC).Unix()
	most := (end - start) / sec
	r := csv.NewReader(io.LimitReader(f, (most+1)*400)) // a row has some 150 bytes
	r.ReuseRecord = true
	r.FieldsPerRecord = 12
	var bars []series.Candle
	for line := 1; ; line++ {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if line == 1 && row[0] == "open_time" {
			continue // the futures files name their columns, the spot ones don't
		}
		c, err := visionBar(row)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		if c.Time < start || c.Time >= end || (c.Time-start)%sec != 0 {
			return nil, fmt.Errorf("line %d: a bar at %d, which isn't in the month", line, c.Time)
		}
		if n := len(bars); n > 0 && bars[n-1].Time >= c.Time {
			return nil, fmt.Errorf("line %d: a bar at %d after the one at %d", line, c.Time, bars[n-1].Time)
		}
		bars = append(bars, c)
	}
	if len(bars) == 0 {
		return nil, errors.New("it has no bars")
	}
	return bars, nil
}

// visionBar is a row's first six columns: open time, open, high, low, close, volume in the base asset. The
// time is in milliseconds, and since January 2025 in microseconds in the spot files.
func visionBar(row []string) (c series.Candle, err error) {
	t, err := strconv.ParseInt(row[0], 10, 64)
	if err != nil {
		return c, err
	}
	unit := int64(1e3)
	if t >= 1e14 { // in milliseconds that is the year 5138
		unit = 1e6
	}
	if t%unit != 0 {
		return c, fmt.Errorf("%d isn't a whole second", t)
	}
	c.Time = t / unit
	for i, v := range []*float64{&c.Open, &c.High, &c.Low, &c.Close, &c.Volume} {
		if *v, err = strconv.ParseFloat(row[i+1], 64); err != nil {
			return c, err
		}
	}
	for _, v := range [...]float64{c.Open, c.High, c.Low, c.Close, c.Volume} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return c, fmt.Errorf("%w: it has the number %v", ErrBadBar, v)
		}
	}
	return c, nil
}

// visionURL is where Binance Vision keeps its monthly spot klines.
const visionURL = "https://data.binance.vision/data/spot/monthly/klines/"

// Vision fetches one month of Binance's spot klines from data.binance.vision into the store, under
// VisionSource and symbol ("BTCUSDT"). get fetches a URL; the caller's waits on its limiter and keeps the
// request gentle. Only a month that is over has a file. Nothing of a file is kept unless it has its checksum
// and every row is a bar of that month.
func Vision(ctx context.Context, s *Store, get func(ctx context.Context, url string) ([]byte, error), symbol, interval string, month time.Time) error {
	name, err := VisionFile(symbol, interval, month)
	if err != nil {
		return err
	}
	y, m, _ := month.UTC().Date()
	month = time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
	if month.AddDate(0, 1, 0).Unix() > s.now().Unix() {
		return fmt.Errorf("Binance Vision has no file of %s yet: the month isn't over", month.Format("January 2006"))
	}
	// The ticket comes before the download, so that a Forget meanwhile refuses what was on its way.
	found, err := s.Read(Key{VisionSource, symbol, interval}, 0, 0)
	if err != nil {
		return err
	}
	u := visionURL + symbol + "/" + visionInterval[interval] + "/" + name
	zipped, err := get(ctx, u)
	if err != nil {
		return fmt.Errorf("Binance Vision's %s: %w", name, err)
	}
	sum, err := get(ctx, u+".CHECKSUM")
	if err != nil {
		return fmt.Errorf("Binance Vision's checksum of %s: %w", name, err)
	}
	bars, err := ParseVision(zipped, sum, symbol, interval, month)
	if err != nil {
		return err
	}
	f := series.Freshness{Kind: series.EndOfDay, Source: "Binance Vision"}
	return s.KeepVisionMonth(symbol, interval, month, bars, f, found.Ticket)
}
