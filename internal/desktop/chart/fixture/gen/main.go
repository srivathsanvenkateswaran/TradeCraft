// Command gen writes the generated fixtures: the hourly file btcusdt-1h-50k.csv.gz
// and, with -daily, quant-terminal/test/fixtures/btc-1d.json.
//
// It can be rerun at any time and must produce the same CSV and JSON bytes: the
// series comes from fixture.Synth, a seeded generator whose arithmetic rounds the
// same on every architecture. Only the gzip wrapper may differ between Go releases,
// so the tests compare the decompressed CSV, never the wrapper.
//
// Run it from the repository root.
package main

import (
	"compress/gzip"
	"flag"
	"fmt"
	"os"

	"tradecraft/internal/desktop/chart/fixture"
)

func main() {
	out := flag.String("out", "", "output file (default: the hourly file, or the daily file with -daily)")
	daily := flag.Bool("daily", false, "write the daily JSON instead of the hourly CSV")
	flag.Parse()
	if err := run(*out, *daily); err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
}

func run(out string, daily bool) error {
	if daily {
		if out == "" {
			out = fixture.DailyFile
		}
		return os.WriteFile(out, fixture.JSON(fixture.Synth(fixture.Daily)), 0o644)
	}
	if out == "" {
		out = "internal/desktop/chart/fixture/" + fixture.FileName
	}
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	zw, err := gzip.NewWriterLevel(f, gzip.BestCompression)
	if err != nil {
		f.Close()
		return err
	}
	// The gzip header's time and name stay zero.
	if _, err := zw.Write(fixture.CSV(fixture.Synth(fixture.Hourly))); err != nil {
		f.Close()
		return err
	}
	if err := zw.Close(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
