package fixture

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func TestSynthIsDeterministic(t *testing.T) {
	p := Hourly
	p.Count = 2000
	if !bytes.Equal(CSV(Synth(p)), CSV(Synth(p))) {
		t.Fatal("two runs differ")
	}
	q := p
	q.Seed1++
	if bytes.Equal(CSV(Synth(p)), CSV(Synth(q))) {
		t.Fatal("the seed changes nothing")
	}
}

func TestTheCommittedFixtureIsWhatGenWrites(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	f, err := os.Open(filepath.Join(filepath.Dir(file), FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	if _, err := got.ReadFrom(zr); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Bytes(), CSV(Synth(Hourly))) {
		t.Fatal("the committed file differs from CSV(Synth(Hourly)); rerun go run ./internal/desktop/chart/fixture/gen")
	}
}

func TestTheDailyFixtureIsWhatGenWrites(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	got, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "..", "..", DailyFile))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, JSON(Synth(Daily))) {
		t.Fatal("btc-1d.json differs from JSON(Synth(Daily)); rerun go run ./internal/desktop/chart/fixture/gen -daily")
	}
	var raw []map[string]float64
	if err := json.Unmarshal(got, &raw); err != nil || len(raw) != 1000 {
		t.Fatalf("%d rows, %v", len(raw), err)
	}
	two := regexp.MustCompile(`^-?\d+(\.\d{1,2})?$`)
	five := regexp.MustCompile(`^-?\d+(\.\d{1,5})?$`)
	for i, r := range raw {
		for _, k := range []string{"open", "high", "low", "close"} {
			if s := fmtF(r[k]); !two.MatchString(s) {
				t.Fatalf("row %d %s %s has more than two decimals", i, k, s)
			}
		}
		if s := fmtF(r["volume"]); !five.MatchString(s) {
			t.Fatalf("row %d volume %s", i, s)
		}
	}
	if !strings.HasPrefix(string(got), `[{"time":1577836800,"open":10000,"high":`) {
		t.Fatalf("field order or format: %.80s", got)
	}
}

func TestEveryBarIsWellFormed(t *testing.T) {
	for name, p := range map[string]Params{"hourly": Hourly, "daily": Daily} {
		bars := Synth(p)
		if len(bars) != p.Count {
			t.Fatalf("%s: %d bars, want %d", name, len(bars), p.Count)
		}
		for i, b := range bars {
			if b.Low > math.Min(b.Open, b.Close) || b.High < math.Max(b.Open, b.Close) {
				t.Fatalf("%s bar %d: %+v high or low inside the body", name, i, b)
			}
			if b.Low <= 0 || b.Open <= 0 || b.High <= 0 || b.Close <= 0 || b.Volume <= 0 {
				t.Fatalf("%s bar %d: %+v not above zero", name, i, b)
			}
			if i > 0 && b.Time <= bars[i-1].Time {
				t.Fatalf("%s bar %d: time %d not after %d", name, i, b.Time, bars[i-1].Time)
			}
		}
	}
}

func TestTheHourlyFixtureHasGaps(t *testing.T) {
	bars := Synth(Hourly)
	if len(bars) != 50000 {
		t.Fatalf("%d bars", len(bars))
	}
	gaps := 0
	for i := 1; i < len(bars); i++ {
		d := bars[i].Time - bars[i-1].Time
		if d%3600 != 0 {
			t.Fatalf("bar %d: step %d s is not a whole hour", i, d)
		}
		if d > 3600 {
			gaps++
			if d > 48*3600+3600 {
				t.Fatalf("bar %d: gap of %d s is over 48 h", i, d-3600)
			}
		}
	}
	if gaps != Hourly.Gaps {
		t.Fatalf("%d gaps, want %d", gaps, Hourly.Gaps)
	}
	for i := 1; i < len(Synth(Daily)); i++ {
		if d := Synth(Daily)[i].Time - Synth(Daily)[i-1].Time; d != 86400 {
			t.Fatalf("daily bar %d: step %d", i, d)
		}
	}
}

func TestVolatilityClusters(t *testing.T) {
	bars := Synth(Hourly)
	a := make([]float64, 0, len(bars))
	for i := 1; i < len(bars); i++ {
		a = append(a, math.Abs(bars[i].Close/bars[i].Open-1))
	}
	mean := 0.0
	for _, x := range a {
		mean += x
	}
	mean /= float64(len(a))
	var num, den float64
	for i, x := range a {
		den += (x - mean) * (x - mean)
		if i > 0 {
			num += (x - mean) * (a[i-1] - mean)
		}
	}
	if ac := num / den; ac <= 0.1 {
		t.Fatalf("lag-1 autocorrelation of |r| is %.3f, want above 0.1", ac)
	}
}

func TestNoMathFunctionsButSqrt(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	src, err := os.ReadFile(filepath.Join(filepath.Dir(file), "synth.go"))
	if err != nil {
		t.Fatal(err)
	}
	call := regexp.MustCompile(`\bmath\.([A-Za-z0-9]+)`)
	ok := map[string]bool{"Sqrt": true, "Abs": true, "Round": true, "Max": true, "Min": true}
	for _, m := range call.FindAllStringSubmatch(string(src), -1) {
		if !ok[m[1]] {
			t.Errorf("synth.go calls math.%s", m[1])
		}
	}
	if strings.Contains(string(src), "rand.Float64") || strings.Contains(string(src), ".Float64()") {
		t.Error("synth.go uses Float64 from the generator; draw Uint64 instead")
	}
}
