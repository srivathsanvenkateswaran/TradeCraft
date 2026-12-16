package shell

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/state"
)

// exportXShell is treeXShell with the user's files wired: a chart with an EMA and an RSI.
func exportXShell(t *testing.T, stateJSON string) (*testShell, *fakeFiles) {
	t.Helper()
	files := &fakeFiles{}
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.Files = files })
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	waitForStudies(t, ts)
	return ts, files
}

// menuXRow runs the registered row id of menu m, which must show.
func (ts *testShell) menuXRow(t *testing.T, m MenuID, id, label string) {
	t.Helper()
	r, ok := menuRowsOf(m).find(id)
	if !ok {
		t.Fatalf("the %s menu has no row %q", m, id)
	}
	it, shown := r.Row(ts.Shell, ts.chartCtx())
	if !shown || it.Label != label || it.Disabled {
		t.Fatalf("the row is %+v (shown %v), want %q", it, shown, label)
	}
	r.Act(ts.Shell, ts.chartCtx())
	ts.w.Frame()
}

// Manage layouts has "Export chart data…": its dialog exports the active chart as TradingView's CSV, a
// column of times, the prices, the volume and each study's plots, the time as a UNIX timestamp.
func TestExportChartDataIsTradingViewsCSV(t *testing.T) {
	ts, files := exportXShell(t, treeXState())
	ts.menuXRow(t, MenuLayouts, "exportdata", "Export chart data…")
	d := &ts.toolsOf().export
	if !d.dialog.IsOpen(&ts.host) || d.dialog.Title != "Export chart data" {
		t.Fatalf("the dialog is open %v, titled %q", d.dialog.IsOpen(&ts.host), d.dialog.Title)
	}
	if got := d.time.Options[:2]; got[0] != "UNIX timestamp" || got[1] != "ISO time" || d.time.Value != 0 {
		t.Errorf("the time formats start %q, picked %d", got, d.time.Value)
	}
	press(t, ts.w, "Export")
	ts.toolsXSettle(t)
	name, data := files.last()
	if name != "BTCUSDT-1h.csv" {
		t.Fatalf("the file is called %q", name)
	}
	lines := strings.Split(string(data), "\n")
	if lines[0] != "time,open,high,low,close,volume,EMA,RSI,RSI-based MA" {
		t.Fatalf("the head is %q", lines[0])
	}
	bars := ts.chart.Data().Bars
	if len(lines) != len(bars)+1 {
		t.Fatalf("%d lines for %d bars", len(lines), len(bars))
	}
	last := bars[len(bars)-1]
	cells := strings.Split(lines[len(lines)-1], ",")
	if len(cells) != 9 || cells[0] != fmt.Sprint(last.Time) || cells[4] != csvNumber(last.Close, csvOptions{}) || cells[6] == "" || cells[7] == "" {
		t.Errorf("the last line is %q for the bar %+v", lines[len(lines)-1], last)
	}
	// A study has no value before it has bars enough: the cell is empty.
	if first := strings.Split(lines[1], ","); first[6] != "" || first[1] == "" {
		t.Errorf("the first line is %q", lines[1])
	}
	if d.dialog.IsOpen(&ts.host) || !ts.saw("Downloads/BTCUSDT-1h.csv") {
		t.Error("the dialog stays open, or no toast names the file")
	}
}

// Today's options are kept, and give today's file: the columns picked, the separator, a date pattern, the
// decimals and the decimal mark, with or without the head. They are read from settings.csv, where today's
// browser version keeps them, and written there.
func TestTodaysExportOptionsStay(t *testing.T) {
	st := strings.Replace(drawingsState(), `"active":0,`, `"active":0,"settings":{"csv":{"time":"custom","pattern":"DD/MM/YYYY;HH:mm","utc":true,"delimiter":";","decimals":1,"decimalComma":true,"header":true,"off":["volume","open"],"kept":7}},`, 1)
	ts, files := exportXShell(t, st)
	ts.menuXRow(t, MenuLayouts, "exportdata", "Export chart data…")
	press(t, ts.w, "Export")
	ts.toolsXSettle(t)
	_, data := files.last()
	lines := strings.Split(string(data), "\n")
	b := ts.chart.Data().Bars[0]
	at := time.Unix(b.Time, 0).UTC()
	want := fmt.Sprintf("%02d/%02d/%04d;%02d:%02d;%s;%s;%s", at.Day(), int(at.Month()), at.Year(), at.Hour(), at.Minute(),
		strings.Replace(fmt.Sprintf("%.1f", b.High), ".", ",", 1), strings.Replace(fmt.Sprintf("%.1f", b.Low), ".", ",", 1), strings.Replace(fmt.Sprintf("%.1f", b.Close), ".", ",", 1))
	if lines[0] != "date;time;high;low;close" || lines[1] != want {
		t.Fatalf("the file starts\n%s\n%s\nwant\ndate;time;high;low;close\n%s", lines[0], lines[1], want)
	}
	// The pure function, on today's defaults: the time twice, as Unix seconds and as ISO.
	got := chartCSV([]csvBar{{Time: 1700000000, O: 1.5, H: 2, L: 1, C: 1.25, V: 10}}, nil, csvOptions{Time: "unix+iso", Pattern: "YYYY-MM-DD HH:mm:ss", UTC: true, Delimiter: ",", Header: true})
	if want := "time,iso,open,high,low,close,volume\n1700000000,2023-11-14T22:13:20.000Z,1.5,2,1,1.25,10"; got != want {
		t.Errorf("today's default file is\n%s\nwant\n%s", got, want)
	}
	// Another pick is written to settings.csv, and what the window doesn't know stays.
	ts.menuXRow(t, MenuLayouts, "exportdata", "Export chart data…")
	d := &ts.toolsOf().export
	if !d.dialog.IsOpen(&ts.host) {
		t.Fatal("the dialog doesn't open a second time")
	}
	d.time.Value = 1 // ISO time
	ts.w.Frame()     // the pattern's fields go, and the foot moves up
	press(t, ts.w, "Export")
	ts.toolsXSettle(t)
	var saved string
	ts.store.View(func(st *state.State) { saved = string(st.Settings.Extra["csv"]) })
	if !strings.Contains(saved, `"time":"iso"`) || !strings.Contains(saved, `"kept":7`) || !strings.Contains(saved, `"off":["open","volume"]`) {
		t.Errorf("settings.csv is %s", saved)
	}
}

// In a replay the file stops at the cut.
func TestExportStopsAtTheCut(t *testing.T) {
	files := &fakeFiles{}
	ts := openTestShellWith(t, oneHourly, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, c *Config) {
		f.tfBars = replayBars()
		c.Files = files
	})
	waitForAll(t, ts)
	ts.startAt(0, 300)
	waitReplay(t, ts)
	ts.menuXRow(t, MenuLayouts, "exportdata", "Export chart data…")
	press(t, ts.w, "Export")
	ts.toolsXSettle(t)
	_, data := files.last()
	lines := strings.Split(string(data), "\n")
	if want := fmt.Sprint(ts.chart.Data().Bars[300].Time); len(lines) != 302 || !strings.HasPrefix(lines[301], want+",") {
		t.Errorf("the file has %d lines and ends %q, want 302 ending at %s", len(lines), lines[len(lines)-1], want)
	}
}

// snapXImports takes a bars file and names its symbol.
type snapXImports struct {
	name string
	csv  string
}

func (f *snapXImports) Bars(_ context.Context, name string, csv []byte) (string, error) {
	f.name, f.csv = name, string(csv)
	return "CSV:ALPACA-SPY", nil
}

func (f *snapXImports) Signal(context.Context, string, []byte) (json.RawMessage, error) {
	return nil, nil
}

// The main menu's "Import bars (CSV)…" asks for a file, hands it to the import, and charts the symbol it
// became.
func TestImportBarsChartsTheFile(t *testing.T) {
	// A recorded Alpaca export's first lines.
	const alpaca = "timestamp,open,high,low,close,volume,trade_count,vwap\n2024-01-02 09:00:00+00:00,472.16,472.8,471.9,472.5,10432,211,472.31\n2024-01-02 10:00:00+00:00,472.5,473.1,472.2,472.9,8120,190,472.66\n"
	imp := &snapXImports{}
	files := &fakeFiles{open: func(exts []string) (string, []byte, error) {
		if len(exts) == 0 || exts[0] != ".csv" {
			t.Errorf("the dialog asks for %q", exts)
		}
		return "alpaca-spy.csv", []byte(alpaca), nil
	}}
	ts := openTestShellWith(t, drawingsState(), &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.Files, c.Imports = files, imp })
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.menuXRow(t, MenuMain, "importbars", "Import bars (CSV)…")
	ts.toolsXSettle(t)
	if imp.name != "alpaca-spy.csv" || imp.csv != alpaca {
		t.Fatalf("the import got %q with %d bytes", imp.name, len(imp.csv))
	}
	if ts.shown.Symbol != "CSV:ALPACA-SPY" {
		t.Errorf("the chart shows %q", ts.shown.Symbol)
	}
	if !ts.saw("CSV:ALPACA-SPY") {
		t.Error("no toast names the symbol")
	}
}

// A column's name that holds the separator, a quote or a line break is quoted as CSV quotes it, and two plots
// of one name (two EMAs) are told apart, so the head has as many names as the rows have values and Off
// leaves out one column alone.
func TestExportColumnNamesAreQuotedAndDistinct(t *testing.T) {
	bars := []csvBar{{Time: 60, O: 1, H: 2, L: 0.5, C: 1.5, V: 10}}
	extra := []csvColumn{{Name: "BB, upper", Values: []float64{3}}, {Name: `say "hi"`, Values: []float64{4}}, {Name: "EMA", Values: []float64{5}}, {Name: "EMA", Values: []float64{6}}}
	o := csvDefaults()
	got := chartCSV(bars, extra, o)
	want := "time,open,high,low,close,volume,\"BB, upper\",\"say \"\"hi\"\"\",EMA,EMA (2)\n60,1,2,0.5,1.5,10,3,4,5,6"
	if got != want {
		t.Errorf("the file is\n%s\nwant\n%s", got, want)
	}
	o.Off = []string{"EMA (2)"}
	if got, want := chartCSV(bars, extra, o), "time,open,high,low,close,volume,\"BB, upper\",\"say \"\"hi\"\"\",EMA\n60,1,2,0.5,1.5,10,3,4,5"; got != want {
		t.Errorf("with the second EMA off the file is\n%s\nwant\n%s", got, want)
	}
	o = csvDefaults()
	o.Delimiter = ";"
	if got, want := chartCSV(bars, extra[:1], o), "time;open;high;low;close;volume;BB, upper\n60;1;2;0.5;1.5;10;3"; got != want {
		t.Errorf("with ; the file is\n%s\nwant\n%s", got, want)
	}
}

// On "My own pattern" every label of the dialog is whole: the pattern's label had the letters in it,
// "Pattern (YYYY YY MM DD HH mm ss)", which half the dialog's width cut to "Pattern (YYYY YY MM DD HH…". The
// label is "Pattern" and the letters are a line under the fields.
func TestExportPatternLabelIsWhole(t *testing.T) {
	st := strings.Replace(drawingsState(), `"active":0,`, `"active":0,"settings":{"csv":{"time":"custom","pattern":"DD/MM/YYYY HH:mm"}},`, 1)
	ts, _ := exportXShell(t, st)
	ts.menuXRow(t, MenuLayouts, "exportdata", "Export chart data…")
	ts.w.Frame()
	for _, x := range ts.w.Texts() {
		if strings.HasSuffix(x.Text, "…") && strings.HasPrefix(x.Text, "Pattern") {
			t.Errorf("a label is cut: %q", x.Text)
		}
	}
	label, ok := ts.w.Find("Pattern")
	if !ok {
		t.Fatal("no Pattern label")
	}
	hint, ok := ts.w.Find(exportPatternHint)
	if !ok || hint.Min.Y <= label.Max.Y {
		t.Errorf("the letters' line is at %v (%v), the label at %v", hint, ok, label)
	}
	// With another time format the line goes with the field.
	ts.toolsOf().export.time.Value = 0
	ts.w.Frame()
	if _, ok := ts.w.Find(exportPatternHint); ok {
		t.Error("the letters' line shows without the pattern's field")
	}
}
