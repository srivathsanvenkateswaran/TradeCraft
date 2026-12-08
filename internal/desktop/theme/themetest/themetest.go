// Package themetest reads the "Colours" table of the measurements file, for the tests that compare the
// theme's and the chart's colours with it.
package themetest

import (
	"image/color"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"tradecraft/internal/desktop/theme"
)

// Row is a row of the table: a token's light and dark value as written there.
type Row struct{ Light, Dark string }

// Colours is the table by token, and the tokens in the table's order.
func Colours(t *testing.T) (rows map[string]Row, names []string) {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	path := filepath.Join(filepath.Dir(file), "../../../../docs/superpowers/specs/tradingview-ui-measurements.md")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(b), "\n## Colours\n")
	if !ok {
		t.Fatalf("%s has no section Colours", path)
	}
	section, _, _ = strings.Cut(section, "\n## ")
	rows = map[string]Row{}
	for _, line := range strings.Split(section, "\n") {
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		if !strings.HasPrefix(line, "|") || len(cells) != 5 {
			continue
		}
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		switch name := cells[0]; {
		case name == "Token":
			if cells[3] != "Light" || cells[4] != "Dark" {
				t.Fatalf("the table's columns aren't Token, …, Light, Dark: %v", cells)
			}
		case strings.HasPrefix(name, "---"):
		default:
			if _, twice := rows[name]; twice {
				t.Errorf("the table has two rows %s", name)
			}
			rows[name] = Row{cells[3], cells[4]}
			names = append(names, name)
		}
	}
	if len(rows) == 0 {
		t.Fatal("the table has no rows")
	}
	return rows, names
}

var (
	hex  = regexp.MustCompile(`^#[0-9a-f]{6}$`)
	rgba = regexp.MustCompile(`^rgba\((\d+), (\d+), (\d+), ([\d.]+)\)$`)
)

// Colour reads #rrggbb or rgba(r, g, b, a).
func Colour(s string) (color.NRGBA, bool) {
	if hex.MatchString(s) {
		return theme.Hex(s), true
	}
	m := rgba.FindStringSubmatch(s)
	if m == nil {
		return color.NRGBA{}, false
	}
	var v [3]uint8
	for i := range v {
		n, err := strconv.ParseUint(m[i+1], 10, 8)
		if err != nil {
			return color.NRGBA{}, false
		}
		v[i] = uint8(n)
	}
	a, err := strconv.ParseFloat(m[4], 64)
	return theme.RGBA(v[0], v[1], v[2], a), err == nil
}

// Check compares a value, a colour or a number, with what the table has for it.
func Check(t *testing.T, what string, got any, written string) {
	t.Helper()
	switch got := got.(type) {
	case color.NRGBA:
		if want, ok := Colour(written); !ok {
			t.Errorf("%s: the table's %q isn't a colour", what, written)
		} else if got != want {
			t.Errorf("%s = %v, the table says %s (%v)", what, got, written, want)
		}
	case float64:
		if want, err := strconv.ParseFloat(written, 64); err != nil {
			t.Errorf("%s: the table's %q isn't a number", what, written)
		} else if got != want {
			t.Errorf("%s = %v, the table says %v", what, got, want)
		}
	default:
		t.Errorf("%s is a %T, which can't be compared", what, got)
	}
}
