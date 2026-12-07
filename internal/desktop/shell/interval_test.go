package shell

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
)

// boxShell is a shell on stateJSON with its first chart on screen, at scale in a 1280 × 800 dp window.
func boxShell(t *testing.T, stateJSON string, scale int) *testShell {
	t.Helper()
	ts := openTestShell(t, stateJSON, &memPrefs{}, image.Pt(1280, 800).Mul(scale), float32(scale))
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	return ts
}

// boxOpen is whether the change-interval box is open.
func (ts *testShell) boxOpen() bool { return ts.host.IsOpen(&ts.box.popup) }

// hint is the text under the box's field, or "" when there is none.
func (ts *testShell) hint() string {
	for _, x := range ts.w.Texts() {
		r := ts.box.popup.Rect()
		if x.Bounds.In(r) && x.Bounds.Min.Y > r.Min.Y+r.Dy()/2 {
			return x.Text
		}
	}
	return ""
}

// The intervals and limits of tradingview.com's change-interval box (measurements file, section 4.1), as
// typed: the box writes letters as capitals. Ticks and ranges are TradeCraft's difference.
func TestMeasuredLimits(t *testing.T) {
	for _, tc := range []struct {
		typed, tf, hint string
	}{
		{"1", "1m", "1 minute"}, {"90", "90m", "90 minutes"}, {"120", "2h", "2 hours"}, {"60", "1h", "1 hour"},
		{"100", "100m", "100 minutes"}, {"240", "4h", "4 hours"}, {"1440", "24h", "24 hours"}, {"05", "5m", "5 minutes"},
		{"1H", "1h", "1 hour"}, {"24H", "24h", "24 hours"}, {"H", "1h", "1 hour"},
		{"1D", "1D", "1 day"}, {"D", "1D", "1 day"}, {"01D", "1D", "1 day"}, {"365D", "365D", "365 days"},
		{"1W", "1W", "1 week"}, {"W", "1W", "1 week"}, {"52W", "52W", "52 weeks"},
		{"1M", "1M", "1 month"}, {"M", "1M", "1 month"}, {"12M", "12M", "12 months"},
		{"30S", "30s", "30 seconds"}, {"1S", "1s", "1 second"}, {"S", "1s", "1 second"}, {"60S", "60s", "60 seconds"},
		{"299S", "299s", "299 seconds"},
		{"1441", "", notApplicable}, {"0", "", notApplicable}, {"00", "", notApplicable}, {"", "", notApplicable},
		{"25H", "", notApplicable}, {"0H", "", notApplicable}, {"366D", "", notApplicable}, {"400D", "", notApplicable},
		{"53W", "", notApplicable}, {"13M", "", notApplicable}, {"0M", "", notApplicable}, {"300S", "", notApplicable},
		{"0S", "", notApplicable}, {"1440M", "", notApplicable}, {"1X", "", notApplicable}, {"4X", "", notApplicable},
		{" 5", "", notApplicable}, {"5 ", "", notApplicable}, {"1.5", "", notApplicable}, {"-1", "", notApplicable},
		{"+5", "", notApplicable}, {"1E2", "", notApplicable}, {"1H1", "", notApplicable}, {"H1", "", notApplicable},
		{"1DD", "", notApplicable}, {"DD", "", notApplicable}, {"１", "", notApplicable},
		// tradingview.com has ticks and ranges ("1 tick", "10 ranges"); TradeCraft doesn't.
		{"1T", "", notApplicable}, {"10R", "", notApplicable},
	} {
		tf, ok := boxInterval(tc.typed)
		hint := notApplicable
		if ok {
			hint = tfName(tf)
		}
		if tf != tc.tf || ok != (tc.tf != "") || hint != tc.hint {
			t.Errorf("%q: %q, %v, %q; want %q, %q", tc.typed, tf, ok, hint, tc.tf, tc.hint)
		}
	}
}

// The interval in words is the interval menu's: "4h" is "4 hours".
func TestTfWords(t *testing.T) {
	for tf, words := range map[string]string{
		"4h": "4 hours", "1D": "1 day", "30s": "30 seconds", "1M": "1 month", "1m": "1 minute", "2W": "2 weeks",
	} {
		if got := tfName(tf); got != words {
			t.Errorf("tfName(%q) = %q, want %q", tf, got, words)
		}
	}
}

// Enter shows the chart on 1D for 1440 minutes and on 1 minute for 60S, as tradingview.com does.
func TestChosenTf(t *testing.T) {
	for tf, want := range map[string]string{"24h": "1D", "60s": "1m", "120s": "2m", "4h": "4h", "30s": "30s", "1D": "1D", "90m": "90m"} {
		if got := chosenTf(tf); got != want {
			t.Errorf("chosenTf(%q) = %q, want %q", tf, got, want)
		}
	}
}

// "," opens the box with the interval on screen as tradingview.com writes it: hours in minutes.
func TestBoxText(t *testing.T) {
	for tf, want := range map[string]string{"5m": "5", "4h": "240", "1D": "1D", "1W": "1W", "3M": "3M", "30s": "30S", "bad": ""} {
		if got := boxText(tf); got != want {
			t.Errorf("boxText(%q) = %q, want %q", tf, got, want)
		}
	}
}

func TestADigitOpensTheBox(t *testing.T) {
	ts := boxShell(t, `{"panes":[{"tf":"1D"}]}`, 1)
	ts.w.Press("4", 0)
	if !ts.boxOpen() {
		t.Fatal("4 didn't open the box")
	}
	if got := ts.box.field.Text(); got != "4" {
		t.Errorf("the field has %q", got)
	}
	if _, ok := ts.w.Find("Change interval"); !ok {
		t.Error("no title")
	}
	if got := ts.hint(); got != "4 minutes" {
		t.Errorf("the hint is %q", got)
	}
	if ts.box.field.Invalid {
		t.Error("4 is drawn as invalid")
	}
	// The info icon says how to type an interval, above it.
	info := button(t, ts.w, "About intervals")
	ts.w.Move(float32(info.Min.X+info.Max.X)/2, float32(info.Min.Y+info.Max.Y)/2)
	ts.w.Advance(time.Second)
	var tip []string
	for _, x := range ts.w.Texts() {
		if x.Bounds.Max.Y <= info.Min.Y && strings.Contains(intervalInfo, x.Text) {
			tip = append(tip, x.Text)
		}
	}
	if len(tip) == 0 {
		t.Errorf("no tooltip above the info icon: %v", ts.w.Texts())
	}
}

// The field has the keyboard: what is typed goes into it, in capitals.
func TestTypeAndEnter(t *testing.T) {
	ts := boxShell(t, `{"panes":[{"tf":"1D"}]}`, 1)
	ts.w.Press("4", 0)
	ts.w.Type("h")
	if got := ts.box.field.Text(); got != "4H" {
		t.Errorf("the field has %q, want capitals", got)
	}
	if got := ts.hint(); got != "4 hours" {
		t.Errorf("the hint is %q", got)
	}
	drainWakes(ts)
	ts.w.Press(key.NameReturn, 0)
	if ts.boxOpen() {
		t.Error("Enter left the box open")
	}
	if got := ts.stateTf(); got != "4h" {
		t.Errorf("the state's tf is %q", got)
	}
	waitForCall(t, ts, candleCall{"BINANCE:BTCUSDT", "4h", defaultBars})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if got := ts.onTfs(); len(got) != 1 || got[0] != "4h" {
		t.Errorf("the header shows %v", got)
	}
	// The keys are the window's again.
	ts.w.Press("5", 0)
	if !ts.boxOpen() || ts.box.field.Text() != "5" {
		t.Errorf("the next digit: open %v, %q", ts.boxOpen(), ts.box.field.Text())
	}
}

// The info icon shows its tooltip under the pointer and takes nothing else: a click on it, Tab and
// Shift+Tab leave the keyboard with the field, as on tradingview.com, where the icon isn't a button.
func TestTheFieldKeepsTheKeyboard(t *testing.T) {
	ts := boxShell(t, `{"panes":[{"tf":"1D"}]}`, 1)
	ts.w.Press("4", 0)
	info := button(t, ts.w, "About intervals")
	ts.w.Click(float32(info.Min.X+info.Max.X)/2, float32(info.Min.Y+info.Max.Y)/2)
	ts.w.Type("h")
	if got := ts.box.field.Text(); got != "4H" || !ts.boxOpen() {
		t.Fatalf("after a click on the info icon: %q, open %v", got, ts.boxOpen())
	}
	for _, mods := range []key.Modifiers{0, key.ModShift} {
		ts.w.Press(key.NameTab, mods)
		ts.w.Press(key.NameDeleteBackward, 0)
		ts.w.Type("d")
		if got := ts.box.field.Text(); got != "4D" {
			t.Errorf("after Tab with %v: %q", mods, got)
		}
	}
	// Enter still reaches the field.
	ts.w.Press(key.NameReturn, 0)
	if got := ts.stateTf(); got != "4D" || ts.boxOpen() {
		t.Errorf("Enter: tf %q, open %v", got, ts.boxOpen())
	}
}

// 1440 minutes is "24 hours" in the box and the chart is on 1D, as on tradingview.com.
func TestEnterOn1440ChoosesADay(t *testing.T) {
	ts := boxShell(t, `{"panes":[{"tf":"1h"}]}`, 1)
	ts.w.Send(key.Event{Name: "1"}, key.Event{Name: "4"}, key.Event{Name: "4"}, key.Event{Name: "0"})
	if got := ts.hint(); got != "24 hours" {
		t.Errorf("the hint is %q", got)
	}
	ts.w.Press(key.NameReturn, 0)
	if got := ts.stateTf(); got != "1D" {
		t.Errorf("the state's tf is %q", got)
	}
}

// What isn't an interval says so in the Down colour; Enter closes the box without a change, as on
// tradingview.com.
func TestInvalidInterval(t *testing.T) {
	ts := boxShell(t, `{"panes":[{"tf":"1D"}]}`, 1)
	calls := len(ts.data.calls())
	ts.w.Press("4", 0)
	ts.w.Type("x")
	if got := ts.box.field.Text(); got != "4X" {
		t.Errorf("the field has %q", got)
	}
	if got := ts.hint(); got != notApplicable {
		t.Errorf("the hint is %q", got)
	}
	if !ts.box.field.Invalid {
		t.Error("the field isn't Invalid")
	}
	ts.w.Press(key.NameReturn, 0)
	if ts.boxOpen() {
		t.Error("Enter left the box open")
	}
	if got := ts.stateTf(); got != "1D" {
		t.Errorf("the state's tf is %q", got)
	}
	if len(ts.data.calls()) != calls {
		t.Error("a load ran")
	}
	// Emptied, the field is invalid too.
	ts.w.Press("4", 0)
	ts.w.Press(key.NameDeleteBackward, 0)
	if got := ts.hint(); got != notApplicable || !ts.box.field.Invalid {
		t.Errorf("an empty field: %q, invalid %v", got, ts.box.field.Invalid)
	}
}

// Esc and a press outside close the box without a change. The press reaches what it was on: there is no
// scrim, as on tradingview.com.
func TestEscCancels(t *testing.T) {
	ts := boxShell(t, `{"panes":[{"tf":"1D"}]}`, 1)
	ts.w.Press("4", 0)
	ts.w.Type("h")
	ts.w.Press(key.NameEscape, 0)
	if ts.boxOpen() {
		t.Fatal("Esc left the box open")
	}
	if got := ts.stateTf(); got != "1D" {
		t.Errorf("the state's tf is %q", got)
	}
	// The keys are the window's again: the next digit opens it afresh.
	ts.w.Press("7", 0)
	if !ts.boxOpen() || ts.box.field.Text() != "7" {
		t.Fatalf("after Esc, 7: open %v, %q", ts.boxOpen(), ts.box.field.Text())
	}
	// A click on the header's 1h closes the box and chooses 1h.
	press(t, ts.w, "1h")
	if ts.boxOpen() {
		t.Error("a click outside left the box open")
	}
	if got := ts.stateTf(); got != "1h" {
		t.Errorf("the click outside didn't reach the header: tf %q", got)
	}
}

// Digits typed faster than a frame all reach the field.
func TestDigitsTypedFastAreKept(t *testing.T) {
	ts := boxShell(t, `{"panes":[{"tf":"1D"}]}`, 1)
	ts.w.Send(key.Event{Name: "2"}, key.Event{Name: "4"}, key.Event{Name: "0"})
	if got := ts.box.field.Text(); got != "240" {
		t.Errorf("the field has %q", got)
	}
	if got := ts.hint(); got != "4 hours" {
		t.Errorf("the hint is %q", got)
	}
	// A letter in the same frame stays in the box.
	ts.w.Press(key.NameEscape, 0)
	ts.w.Send(key.Event{Name: "1"}, key.Event{Name: "D"})
	if got := ts.box.field.Text(); got != "1D" {
		t.Errorf("1 and D in one frame: the field has %q", got)
	}
}

// "," opens the box with the interval on screen selected, so that typing replaces it.
func TestCommaOpensTheBox(t *testing.T) {
	ts := boxShell(t, `{"panes":[{"tf":"4h"}]}`, 1)
	ts.w.Press(",", 0)
	if !ts.boxOpen() {
		t.Fatal(", didn't open the box")
	}
	if got := ts.box.field.Text(); got != "240" {
		t.Errorf("the field has %q", got)
	}
	if got := ts.hint(); got != "4 hours" {
		t.Errorf("the hint is %q", got)
	}
	ts.w.Frame()
	ts.w.Type("d")
	if got := ts.box.field.Text(); got != "D" {
		t.Errorf("typing didn't replace the interval: %q", got)
	}
	ts.w.Press(key.NameReturn, 0)
	if got := ts.stateTf(); got != "1D" {
		t.Errorf("the state's tf is %q", got)
	}
}

// The box's place and parts, in dp, as tradingview.com measures them (section 4.1): 273 × 193 in the middle of
// the window; the title's line 40 from the top, the field 193 × 48 16 under it, and the hint's line 3 under
// the field.
func TestBoxSizes(t *testing.T) {
	for _, scale := range []int{1, 2} {
		ts := boxShell(t, `{"panes":[{"tf":"1D"}]}`, scale)
		ts.w.Press("4", 0)
		dp := func(v int) int { return v * scale }
		r := ts.box.popup.Rect()
		// At 1× it is at 504, 304, as measured: the odd pixel is before the box.
		want := image.Rectangle{Min: image.Pt(dp(1280)-dp(273)+1, dp(800)-dp(193)+1).Div(2)}
		want.Max = want.Min.Add(image.Pt(dp(273), dp(193)))
		if r != want {
			t.Errorf("at %d×: the box is at %v, want %v", scale, r, want)
		}
		title, ok := ts.w.Find("Change interval")
		if !ok {
			t.Fatalf("at %d×: no title", scale)
		}
		if title.Min.Y != r.Min.Y+dp(40) || title.Dy() != dp(28) {
			t.Errorf("at %d×: the title is at %v in the box at %v", scale, title, r)
		}
		info := button(t, ts.w, "About intervals")
		if info.Dx() != dp(18) || info.Dy() != dp(18) || info.Min.X-title.Max.X != dp(8) || info.Min.Y != title.Min.Y+dp(5) {
			t.Errorf("at %d×: the info icon is at %v, the title at %v", scale, info, title)
		}
		// The title and the icon are in the middle together.
		if d := (title.Min.X - r.Min.X) - (r.Max.X - info.Max.X); d < -1 || d > 1 {
			t.Errorf("at %d×: the title's row is off the middle by %d px", scale, d)
		}
		field, ok := ts.w.FindDescribed(intervalField)
		if want := image.Rect(dp(40), dp(84), dp(40+193), dp(84+48)).Add(r.Min); !ok || field != want {
			t.Errorf("at %d×: the field is at %v, want %v", scale, field, want)
		}
		hint, _ := ts.w.Find("4 minutes")
		line := r.Min.Y + dp(40+28+16+48+3)
		if mid := (hint.Min.Y + hint.Max.Y) / 2; mid < line+dp(18)/2-1 || mid > line+dp(18)/2+1 {
			t.Errorf("at %d×: the hint is at %v, its line at %d", scale, hint, line)
		}
		if d := (hint.Min.X - r.Min.X) - (r.Max.X - hint.Max.X); d < -1 || d > 1 {
			t.Errorf("at %d×: the hint is off the middle by %d px", scale, d)
		}
	}
}
