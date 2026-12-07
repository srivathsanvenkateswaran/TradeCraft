package theme

import (
	"image/color"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const measurements = "../../../docs/superpowers/specs/tradingview-ui-measurements.md"

// measuredColours is the "Colours" table of the measurements file: for each token, its light and its
// dark value as written there.
func measuredColours(t *testing.T) map[string][2]string {
	t.Helper()
	b, err := os.ReadFile(measurements)
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(b), "\n## Colours\n")
	if !ok {
		t.Fatalf("%s has no section Colours", measurements)
	}
	section, _, _ = strings.Cut(section, "\n## ")
	rows := map[string][2]string{}
	for _, line := range strings.Split(section, "\n") {
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		if !strings.HasPrefix(line, "|") || len(cells) != 5 {
			continue
		}
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		rows[cells[0]] = [2]string{cells[3], cells[4]}
	}
	if rows["Token"] != [2]string{"Light", "Dark"} {
		t.Fatalf("the table's columns aren't Token, …, Light, Dark: %v", rows["Token"])
	}
	return rows
}

// measuredColour reads #rrggbb or rgba(r, g, b, a).
func measuredColour(s string) (color.NRGBA, bool) {
	if regexp.MustCompile(`^#[0-9a-f]{6}$`).MatchString(s) {
		return Hex(s), true
	}
	m := regexp.MustCompile(`^rgba\((\d+), (\d+), (\d+), ([\d.]+)\)$`).FindStringSubmatch(s)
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
	return RGBA(v[0], v[1], v[2], a), err == nil
}

// Every token is a row of the measurements file's "Colours" table, with that row's values. So a colour
// can't be changed without saying where on tradingview.com the new one was read.
func TestTokensAreTheMeasuredOnes(t *testing.T) {
	rows := measuredColours(t)
	for column, tk := range []Tokens{Light, Dark} {
		for v, i := reflect.ValueOf(tk), 0; i < v.NumField(); i++ {
			name := v.Type().Field(i).Name
			if name == "Name" {
				continue
			}
			row, ok := rows[name]
			if !ok {
				t.Errorf("%s: the table has no row %s", tk.Name, name)
				continue
			}
			switch got := v.Field(i).Interface().(type) {
			case color.NRGBA:
				if want, ok := measuredColour(row[column]); !ok {
					t.Errorf("%s %s: the table's %q isn't a colour", tk.Name, name, row[column])
				} else if got != want {
					t.Errorf("%s %s = %v, the table says %s (%v)", tk.Name, name, got, row[column], want)
				}
			case float64:
				if want, err := strconv.ParseFloat(row[column], 64); err != nil {
					t.Errorf("%s %s: the table's %q isn't a number", tk.Name, name, row[column])
				} else if got != want {
					t.Errorf("%s %s = %v, the table says %v", tk.Name, name, got, want)
				}
			default:
				t.Errorf("%s is a %T, which this test can't compare", name, got)
			}
		}
	}
}
