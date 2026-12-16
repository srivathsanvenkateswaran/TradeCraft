package barstore

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/series"
)

var update = flag.Bool("update", false, "write testdata/vision again")

// visionCSV is bars as Binance Vision writes them. unit is how many of its time's units a second has.
func visionCSV(bars []series.Candle, sec, unit int64, named bool) string {
	var b strings.Builder
	if named {
		b.WriteString("open_time,open,high,low,close,volume,close_time,quote_volume,count,taker_buy_volume,taker_buy_quote_volume,ignore\n")
	}
	for _, c := range bars {
		fmt.Fprintf(&b, "%d,%.8f,%.8f,%.8f,%.8f,%.8f,%d,%.8f,%d,%.8f,%.8f,0\n", c.Time*unit, c.Open, c.High, c.Low, c.Close, c.Volume,
			(c.Time+sec)*unit-1, c.Volume*c.Close, 1000, c.Volume/2, c.Volume*c.Close/2)
	}
	return b.String()
}

func visionZip(t testing.TB, name, csv string) (zipped, checksum []byte) {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, err := z.Create(strings.TrimSuffix(name, ".zip") + ".csv")
	if err == nil {
		_, err = w.Write([]byte(csv))
	}
	if err == nil {
		err = z.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes(), fmt.Appendf(nil, "%x  %s\n", sha256.Sum256(b.Bytes()), name)
}

// cents has a walk's prices in whole cents, which eight decimals write exactly.
func cents(bars []series.Candle) []series.Candle {
	for i := range bars {
		c := &bars[i]
		for _, v := range []*float64{&c.Open, &c.High, &c.Low, &c.Close} {
			*v = float64(int64(*v*100+0.5)) / 100
		}
	}
	return bars
}

// The files in testdata are made here, by -update, from invented prices. None of them is Binance's.
func TestVisionMonth(t *testing.T) {
	for _, x := range []struct {
		symbol, interval, month string
		unit                    int64
		named                   bool
		skip                    int // hours without bars in the middle
	}{
		{"BTCUSDT", "1h", "2024-02", 1e3, false, 3},
		{"ETHUSDT", "1h", "2025-02", 1e6, false, 0},
		{"BTCUSDT", "1D", "2025-03", 1e3, true, 0}, // as the futures files are
	} {
		month, _ := time.Parse("2006-01", x.month)
		name, err := VisionFile(x.symbol, x.interval, month)
		if err != nil {
			t.Fatal(err)
		}
		sec := seconds[x.interval]
		start, end := month.Unix(), month.AddDate(0, 1, 0).Unix()
		want := cents(walk(start, int((end-start)/sec), sec, 5))
		want = slices.Delete(want, 10, 10+x.skip)
		file := filepath.Join("testdata", "vision", name)
		if *update {
			z, sum := visionZip(t, name, visionCSV(want, sec, x.unit, x.named))
			if err := os.WriteFile(file, z, 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file+".CHECKSUM", sum, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		got, err := ParseVision(readFile(t, file), readFile(t, file+".CHECKSUM"), x.symbol, x.interval, month)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %d bars, want %d, or other ones", name, len(got), len(want))
		}

		// Kept as the whole month, the hours Binance was down are no hole.
		s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
		k := Key{"binance-vision", "BINANCE:" + x.symbol, x.interval}
		if err := s.KeepVisionMonth(k.Symbol, x.interval, month, got, live, ticket(s, k)); err != nil {
			t.Fatal(err)
		}
		check(t, s, k, start, end, want)
	}
}

func TestAVisionFileThatIsNotWhole(t *testing.T) {
	month := time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)
	const name = "BTCUSDT-1h-2024-02.zip"
	rows := visionCSV(cents(walk(month.Unix(), 48, 3600, 5)), 3600, 1e3, false)
	lines := strings.SplitAfter(strings.TrimSuffix(rows, "\n"), "\n")
	good, sum := visionZip(t, name, rows)
	parse := func(z, sum []byte) error {
		_, err := ParseVision(z, sum, "BTCUSDT", "1h", month)
		return err
	}
	if err := parse(good, sum); err != nil {
		t.Fatal(err)
	}
	if err := parse(good, bytes.ToUpper(sum[:64])); err == nil {
		t.Error("a checksum without its file's name was taken")
	}
	if err := parse(good[:len(good)-1], sum); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Error("a short file was taken", err)
	}
	if err := parse(good, bytes.Replace(sum, []byte("BTC"), []byte("ETH"), 1)); err == nil {
		t.Error("another file's checksum was taken")
	}
	if err := parse([]byte("not a zip"), fmt.Appendf(nil, "%x  %s", sha256.Sum256([]byte("not a zip")), name)); err == nil {
		t.Error("a file that isn't a zip was taken")
	}
	other, _ := visionZip(t, "ETHUSDT-1h-2024-02.zip", rows)
	if err := parse(other, fmt.Appendf(nil, "%x  %s", sha256.Sum256(other), name)); err == nil {
		t.Error("another symbol's rows were taken")
	}
	ms := month.UnixMilli()
	row := func(t int64, open string) string { return fmt.Sprintf("%d,%s,2,1,1,1,0,0,0,0,0,0\n", t, open) }
	for what, csv := range map[string]string{
		"nothing":               "",
		"only the names":        "open_time,open,high,low,close,volume,close_time,quote_volume,count,taker_buy_volume,taker_buy_quote_volume,ignore\n",
		"too few columns":       "1706745600000,1,2,1,1,1\n",
		"a word for a number":   row(ms, "one"),
		"NaN":                   row(ms, "NaN"),
		"a number too big":      row(ms, "1e999"),
		"the month before":      row(ms-3600e3, "1"),
		"the month after":       row(month.AddDate(0, 1, 0).UnixMilli(), "1"),
		"a time between hours":  row(ms+60e3, "1"),
		"a part of a second":    row(ms+1, "1"),
		"a row twice":           lines[0] + lines[0],
		"rows in another order": lines[1] + lines[0],
		"more than a month has": strings.Repeat(" ", 1<<20) + rows,
	} {
		z, sum := visionZip(t, name, csv)
		if err := parse(z, sum); err == nil {
			t.Errorf("a file with %s was taken", what)
		}
	}
	for _, x := range [][2]string{{"BTC/USDT", "1h"}, {"../X", "1h"}, {"", "1h"}, {"BTCUSDT", "4h"}} {
		if _, err := VisionFile(x[0], x[1], month); err == nil {
			t.Errorf("%v has a file", x)
		}
	}
}

// visionServer answers Binance Vision's paths with the files in testdata/vision, and counts what was asked.
func visionServer(t *testing.T, change func(name string, b []byte) []byte) (func(ctx context.Context, url string) ([]byte, error), *[]string) {
	var asked []string
	return func(ctx context.Context, url string) ([]byte, error) {
		asked = append(asked, url)
		const prefix = "https://data.binance.vision/data/spot/monthly/klines/"
		if !strings.HasPrefix(url, prefix) {
			return nil, fmt.Errorf("not Vision's: %s", url)
		}
		parts := strings.Split(strings.TrimPrefix(url, prefix), "/")
		b, err := os.ReadFile(filepath.Join("testdata", "vision", parts[len(parts)-1]))
		if err != nil {
			return nil, errors.New("404")
		}
		if change != nil {
			b = change(parts[len(parts)-1], b)
		}
		return b, nil
	}, &asked
}

func TestVisionFetchesAMonth(t *testing.T) {
	month := time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)
	get, asked := visionServer(t, nil)
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	if err := Vision(context.Background(), s, get, "BTCUSDT", "1h", month); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"https://data.binance.vision/data/spot/monthly/klines/BTCUSDT/1h/BTCUSDT-1h-2024-02.zip",
		"https://data.binance.vision/data/spot/monthly/klines/BTCUSDT/1h/BTCUSDT-1h-2024-02.zip.CHECKSUM",
	}
	if !slices.Equal(*asked, want) {
		t.Fatalf("asked %v", *asked)
	}
	bars, err := ParseVision(readFile(t, filepath.Join("testdata", "vision", "BTCUSDT-1h-2024-02.zip")),
		readFile(t, filepath.Join("testdata", "vision", "BTCUSDT-1h-2024-02.zip.CHECKSUM")), "BTCUSDT", "1h", month)
	if err != nil {
		t.Fatal(err)
	}
	check(t, s, Key{VisionSource, "BTCUSDT", "1h"}, month.Unix(), month.AddDate(0, 1, 0).Unix(), bars)
}

func TestVisionKeepsNothingOfABadFile(t *testing.T) {
	month := time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)
	k := Key{VisionSource, "BTCUSDT", "1h"}
	start, end := month.Unix(), month.AddDate(0, 1, 0).Unix()
	for what, change := range map[string]func(string, []byte) []byte{
		"a wrong checksum": func(name string, b []byte) []byte {
			if strings.HasSuffix(name, ".CHECKSUM") {
				return bytes.Replace(b, b[:4], []byte("0000"), 1)
			}
			return b
		},
		"a file cut short": func(name string, b []byte) []byte {
			if strings.HasSuffix(name, ".zip") {
				return b[:len(b)/2]
			}
			return b
		},
	} {
		get, _ := visionServer(t, change)
		s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
		if err := Vision(context.Background(), s, get, "BTCUSDT", "1h", month); err == nil {
			t.Errorf("%s was kept", what)
		}
		check(t, s, k, start, end, nil, [2]int64{start, end})
	}
	// A month that isn't over, and one Vision doesn't have, ask nothing or keep nothing.
	get, asked := visionServer(t, nil)
	s, _ := openAt(t, t.TempDir(), 0, "2024-02-20 12:00")
	if err := Vision(context.Background(), s, get, "BTCUSDT", "1h", month); err == nil || len(*asked) != 0 {
		t.Errorf("a month that isn't over: %v, asked %v", err, *asked)
	}
	s, _ = openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	if err := Vision(context.Background(), s, get, "BTCUSDT", "1h", month.AddDate(0, 1, 0)); err == nil {
		t.Error("a month without a file was kept")
	}
}

func TestVisionBarsAreStoredApart(t *testing.T) {
	month := time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC)
	get, _ := visionServer(t, nil)
	dir := t.TempDir()
	s, _ := openAt(t, dir, 0, "2026-12-15 12:00")
	if err := Vision(context.Background(), s, get, "ETHUSDT", "1h", month); err != nil {
		t.Fatal(err)
	}
	start, end := month.Unix(), month.AddDate(0, 1, 0).Unix()
	check(t, s, Key{"binance", "ETHUSDT", "1h"}, start, end, nil, [2]int64{start, end})
	for _, name := range files(t, dir) {
		if !strings.HasPrefix(name, "binance-vision/") && !strings.HasPrefix(name, ".") {
			t.Errorf("Vision's bars made %s", name)
		}
	}
}
