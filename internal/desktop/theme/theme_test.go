package theme

import (
	"fmt"
	"image/color"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// cssBlock returns the declarations of the [data-theme="name"] rule in app.css, by custom property.
func cssBlock(t *testing.T, css, name string) map[string]string {
	t.Helper()
	i := strings.Index(css, `[data-theme="`+name+`"]`)
	if i < 0 {
		t.Fatalf("app.css has no [data-theme=%q] block", name)
	}
	rest := css[i:]
	rest = rest[strings.Index(rest, "{")+1:]
	rest = rest[:strings.Index(rest, "}")]
	out := map[string]string{}
	for _, m := range regexp.MustCompile(`--([a-z0-9-]+):\s*([^;]+);`).FindAllStringSubmatch(rest, -1) {
		out[m[1]] = strings.TrimSpace(m[2])
	}
	return out
}

// parseColor reads #rrggbb or rgba(r, g, b, a) the way a browser would.
func parseColor(t *testing.T, s string) color.NRGBA {
	t.Helper()
	if strings.HasPrefix(s, "#") {
		return Hex(s)
	}
	m := regexp.MustCompile(`^rgba\((\d+),\s*(\d+),\s*(\d+),\s*([\d.]+)\)$`).FindStringSubmatch(s)
	if m == nil {
		t.Fatalf("unsupported colour %q", s)
	}
	n := func(x string) uint8 { v, _ := strconv.Atoi(x); return uint8(v) }
	a, _ := strconv.ParseFloat(m[4], 64)
	return RGBA(n(m[1]), n(m[2]), n(m[3]), a)
}

// The tokens are app.css's, so the two UIs can't drift apart.
func TestTokensMatchAppCSS(t *testing.T) {
	b, err := os.ReadFile("../../../web/css/app.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, tk := range []Tokens{Dark, Light} {
		css := cssBlock(t, string(b), tk.Name)
		for name, got := range map[string]color.NRGBA{
			"bg": tk.Bg, "panel": tk.Panel, "panel-2": tk.Panel2, "border": tk.Border, "text": tk.Text,
			"muted": tk.Muted, "accent": tk.Accent, "accent-soft": tk.AccentSoft, "up": tk.Up, "down": tk.Down,
			"hover": tk.Hover, "grid": tk.Grid, "input": tk.Input, "scroll": tk.Scroll,
		} {
			v, ok := css[name]
			if !ok {
				t.Errorf("%s: app.css has no --%s", tk.Name, name)
				continue
			}
			if want := parseColor(t, v); got != want {
				t.Errorf("%s --%s = %v, app.css says %s (%v)", tk.Name, name, got, v, want)
			}
		}
		if want := fmt.Sprintf("0 8px 32px rgba(0, 0, 0, %v)", tk.ShadowAlpha); css["shadow"] != want {
			t.Errorf("%s --shadow would be %q, app.css says %q", tk.Name, want, css["shadow"])
		}
	}
}

// Every token has a value in both themes, so that a new one can't be left out of one of them. Those that
// app.css doesn't have are TradingView's. The dark ones stand in for colours still to be sampled.
func TestThemesHaveEveryToken(t *testing.T) {
	for _, tc := range []struct {
		tokens                                                  Tokens
		menuBg, toggleOnBg, toggleOnText, tooltipBg, tooltipTxt string
		shadowAlpha                                             float64
	}{
		{Dark, "#1e222d", "#d1d4dc", "#131722", "#363a45", "#d1d4dc", 0.45},
		{Light, "#ffffff", "#131722", "#ffffff", "#131722", "#ffffff", 0.15},
	} {
		tk := tc.tokens
		for v, i := reflect.ValueOf(tk), 0; i < v.NumField(); i++ {
			if v.Field(i).IsZero() {
				t.Errorf("%s has no %s", tk.Name, v.Type().Field(i).Name)
			}
		}
		for _, c := range []struct {
			name string
			got  color.NRGBA
			want string
		}{
			{"MenuBg", tk.MenuBg, tc.menuBg}, {"ToggleOnBg", tk.ToggleOnBg, tc.toggleOnBg},
			{"ToggleOnText", tk.ToggleOnText, tc.toggleOnText}, {"TooltipBg", tk.TooltipBg, tc.tooltipBg},
			{"TooltipText", tk.TooltipText, tc.tooltipTxt},
		} {
			if c.got != Hex(c.want) {
				t.Errorf("%s %s = %v, want %s", tk.Name, c.name, c.got, c.want)
			}
		}
		if tk.ShadowAlpha != tc.shadowAlpha {
			t.Errorf("%s ShadowAlpha = %v, want %v", tk.Name, tk.ShadowAlpha, tc.shadowAlpha)
		}
	}
	// TradingView's rgba(26, 26, 26, 0.4) and rgba(209, 209, 209, 0.3).
	if Dark.Scrim != (color.NRGBA{26, 26, 26, 102}) || Light.Scrim != (color.NRGBA{209, 209, 209, 77}) {
		t.Errorf("the scrims are %v and %v", Dark.Scrim, Light.Scrim)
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
