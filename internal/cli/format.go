package cli

import (
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"text/tabwriter"

	"tradecraft/internal/jsonx"
)

// table writes aligned columns.
type table struct{ tw *tabwriter.Writer }

func newTable(w io.Writer) *table { return &table{tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)} }

func (t *table) row(cells ...string) {
	for i, c := range cells {
		cells[i] = strings.NewReplacer("\t", " ", "\n", " ").Replace(c)
	}
	fmt.Fprintln(t.tw, strings.Join(cells, "\t"))
}

func (t *table) flush() { t.tw.Flush() }

// fnum is a number written in full, for CSV.
func fnum(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// fmtNum is a price-like number for a table: two decimals from 1000 up, four from 1, six
// significant digits below.
func fmtNum(v float64) string {
	switch a := math.Abs(v); {
	case math.IsNaN(v) || math.IsInf(v, 0):
		return "-"
	case a >= 1000:
		return strconv.FormatFloat(v, 'f', 2, 64)
	case a >= 1:
		return trimZeros(strconv.FormatFloat(v, 'f', 4, 64))
	case a == 0:
		return "0"
	default:
		return strconv.FormatFloat(v, 'g', 6, 64)
	}
}

func trimZeros(s string) string {
	if !strings.Contains(s, ".") {
		return s
	}
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}

// fmtBig is a volume or market cap: 1.23K, 4.56M, 7.89B, 1.2T.
func fmtBig(v float64) string {
	a := math.Abs(v)
	switch {
	case math.IsNaN(v):
		return "-"
	case a >= 1e12:
		return trimZeros(strconv.FormatFloat(v/1e12, 'f', 2, 64)) + "T"
	case a >= 1e9:
		return trimZeros(strconv.FormatFloat(v/1e9, 'f', 2, 64)) + "B"
	case a >= 1e6:
		return trimZeros(strconv.FormatFloat(v/1e6, 'f', 2, 64)) + "M"
	case a >= 1e4:
		return trimZeros(strconv.FormatFloat(v/1e3, 'f', 2, 64)) + "K"
	}
	return fmtNum(v)
}

func fmtPct(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "-"
	}
	s := strconv.FormatFloat(v, 'f', 2, 64) + "%"
	if v > 0 {
		s = "+" + s
	}
	return s
}

// fmtPctU is a percentage without a sign for positive values (drawdown, win rate, exposure).
func fmtPctU(v *float64) string {
	if v == nil || math.IsNaN(*v) {
		return "-"
	}
	return strconv.FormatFloat(*v, 'f', 2, 64) + "%"
}

func fmtNumP(v *float64) string {
	if v == nil {
		return "-"
	}
	return fmtNum(*v)
}

func fmtPctP(v *float64) string {
	if v == nil {
		return "-"
	}
	return fmtPct(*v)
}

func fmtBigP(v *float64) string {
	if v == nil {
		return "-"
	}
	return fmtBig(*v)
}

func asFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case jsonx.F:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	}
	return 0, false
}

func fmtAny(v any) string {
	if f, ok := asFloat(v); ok {
		return fmtNum(f)
	}
	return str(v)
}

func fmtPctAny(v any) string {
	if f, ok := asFloat(v); ok {
		return fmtPct(f)
	}
	return str(v)
}

func fmtBigAny(v any) string {
	if f, ok := asFloat(v); ok {
		return fmtBig(f)
	}
	return str(v)
}

// str is a JSON value as text; null is "-".
func str(v any) string {
	switch x := v.(type) {
	case nil:
		return "-"
	case string:
		return x
	case float64:
		return fnum(x)
	}
	return fmt.Sprint(v)
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
