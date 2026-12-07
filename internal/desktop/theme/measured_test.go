package theme_test

import (
	"reflect"
	"testing"

	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/desktop/theme/themetest"
)

// Every token is a row of the measurements file's "Colours" table, with that row's values. So a colour
// can't be changed without saying where on tradingview.com the new one was read. The chart's test of the
// same name has the rows that aren't tokens.
func TestTokensAreTheMeasuredOnes(t *testing.T) {
	rows, _ := themetest.Colours(t)
	for _, tk := range []theme.Tokens{theme.Light, theme.Dark} {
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
			written := row.Light
			if tk.Name == "dark" {
				written = row.Dark
			}
			themetest.Check(t, tk.Name+" "+name, v.Field(i).Interface(), written)
		}
	}
}
