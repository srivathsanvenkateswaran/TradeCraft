package theme

import (
	"image/color"
	"reflect"
	"testing"
)

// Every token has a value in both themes, so that a new one can't be left out of one of them.
// TestTokensAreTheMeasuredOnes checks the values.
func TestThemesHaveEveryToken(t *testing.T) {
	for _, tk := range []Tokens{Dark, Light} {
		for v, i := reflect.ValueOf(tk), 0; i < v.NumField(); i++ {
			if v.Field(i).IsZero() {
				t.Errorf("%s has no %s", tk.Name, v.Type().Field(i).Name)
			}
		}
	}
}

func TestRGBARounding(t *testing.T) {
	for _, c := range []struct {
		a    float64
		want uint8
	}{{0, 0}, {0.02, 5}, {0.18, 46}, {0.6, 153}, {0.7, 179}, {1, 255}} {
		if got := RGBA(1, 2, 3, c.a); got != (color.NRGBA{1, 2, 3, c.want}) {
			t.Errorf("RGBA alpha %v = %v, want A=%d", c.a, got, c.want)
		}
	}
}

func TestByName(t *testing.T) {
	for _, n := range []string{"dark", "light"} {
		tk, ok := ByName(n)
		if !ok || tk.Name != n {
			t.Errorf("ByName(%q) = %q, %v", n, tk.Name, ok)
		}
	}
	for _, n := range []string{"", "blue"} {
		if _, ok := ByName(n); ok {
			t.Errorf("ByName(%q) found a theme", n)
		}
	}
}
