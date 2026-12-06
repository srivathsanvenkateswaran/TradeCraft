package fixture

import (
	"bytes"
	"compress/gzip"
	"math"
	"strings"
	"testing"
)

const (
	firstTime = 1616529600
	lastTime  = 1796569200
	lastClose = 46416.87
)

func TestFixture(t *testing.T) {
	bars, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(bars) != 50000 {
		t.Fatalf("%d bars", len(bars))
	}
	for i, b := range bars {
		if b.Time%3600 != 0 || (i > 0 && b.Time <= bars[i-1].Time) {
			t.Fatalf("bar %d time %d", i, b.Time)
		}
		if !(b.Low <= math.Min(b.Open, b.Close) && b.High >= math.Max(b.Open, b.Close) && b.Low > 0 && b.Volume >= 0) {
			t.Fatalf("bar %d %+v", i, b)
		}
	}
	// Pin the bytes: these three values come from the generated file.
	if bars[0].Time != firstTime || bars[49999].Time != lastTime || bars[49999].Close != lastClose {
		t.Fatal("fixture changed")
	}
}

func gz(t *testing.T, s string) *bytes.Reader {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
	zw.Close()
	return bytes.NewReader(buf.Bytes())
}

func TestParseRejectsBadRows(t *testing.T) {
	const head = "time,open,high,low,close,volume\n"
	cases := map[string]string{
		"five fields":  head + "3600,1,2,0.5,1.5\n",
		"not a number": head + "3600,1,2,x,1.5,10\n",
		"bad time":     head + "abc,1,2,0.5,1.5,10\n",
		"no header":    "3600,1,2,0.5,1.5,10\n",
		"wrong header": "t,open,high,low,close,volume\n3600,1,2,0.5,1.5,10\n",
	}
	for name, in := range cases {
		if _, err := Parse(gz(t, in)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if _, err := Parse(strings.NewReader("not gzip")); err == nil {
		t.Error("non-gzip input: want an error")
	}
	bars, err := Parse(gz(t, head+"3600,1,2,0.5,1.5,10\n"))
	if err != nil || len(bars) != 1 || bars[0].Close != 1.5 {
		t.Fatalf("good row: %v %+v", err, bars)
	}
}
