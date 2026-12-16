package shell

import (
	"context"
	"encoding/json"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/jsonx"
	"tradecraft/internal/state"
)

// Export chart data: a row of the Manage layouts menu, as on TradingView, which opens its dialog: the chart
// and the time's format, and Export, which saves the active chart's bars as a CSV file through Config.Files:
// a column of times, the prices, the volume and each study's plots (P until TradingView's own file is read:
// its dialog needs an account).
//
// Under TradingView's two rows are today's browser version's options, which give today's file: more time
// formats, a date pattern and its zone, the separator, the decimals and their mark, the head row and which
// columns. They are kept in settings.csv, where today's browser version keeps them, with the keys it has.
// A study's column is named by its plot, as TradingView's; today's browser version names it by the
// indicator's id and the output's key.
//
// The file has only the chart's data: no key, path or account name. In a replay it stops at the cut.

// csvOptions is settings.csv.
type csvOptions struct {
	Time         string // "unix", "iso", "unix+iso", "unixms" or "custom"
	Pattern      string // for "custom": YYYY YY MM DD HH mm ss
	UTC          bool   // the pattern's zone: UTC, else this computer's
	Delimiter    string
	Decimals     *int // nil: as is
	DecimalComma bool
	Header       bool
	Off          []string // the columns left out
}

// csvDefaults is what a chart exports before anything was picked: TradingView's UNIX timestamp, and
// today's browser version's other defaults.
func csvDefaults() csvOptions {
	return csvOptions{Time: "unix", Pattern: "YYYY-MM-DD HH:mm:ss", UTC: true, Delimiter: ",", Header: true}
}

// csvBar is a bar's row; csvColumn a study's plot, a value for each bar, NaN for none.
type csvBar struct {
	Time          int64
	O, H, L, C, V float64
}

type csvColumn struct {
	Name   string
	Values []float64
}

// csvNumber is a number as the file has it: as JavaScript prints it, or with Decimals, and "" for none.
func csvNumber(v float64, o csvOptions) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return ""
	}
	s := string(jsonx.Num(v))
	if o.Decimals != nil {
		s = strconv.FormatFloat(v, 'f', *o.Decimals, 64)
	}
	if o.DecimalComma {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}

// csvNames is the plots' column names, a repeated one with " (2)", " (3)" after it (P): two EMAs are two
// columns, and Off leaves out one of them.
func csvNames(extra []csvColumn) []string {
	names := make([]string, len(extra))
	seen := map[string]int{}
	for i, c := range extra {
		seen[c.Name]++
		names[i] = c.Name
		if n := seen[c.Name]; n > 1 {
			names[i] = c.Name + " (" + strconv.Itoa(n) + ")"
		}
	}
	return names
}

// csvQuote is a head's name as CSV has it: in quotes, with its quotes doubled, when it holds the separator, a
// quote or a line break.
func csvQuote(name, delim string) string {
	if strings.Contains(name, delim) || strings.ContainsAny(name, "\"\r\n") {
		return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
	}
	return name
}

// chartCSV is the file: toCsv of web/lib/series.js, with its options and its head.
func chartCSV(bars []csvBar, extra []csvColumn, o csvOptions) string {
	cols := append([]string{"open", "high", "low", "close", "volume"}, csvNames(extra)...)
	on := make([]bool, len(cols))
	for i, c := range cols {
		on[i] = !slices.Contains(o.Off, c)
	}
	pad := func(n int) string {
		if n < 10 {
			return "0" + strconv.Itoa(n)
		}
		return strconv.Itoa(n)
	}
	custom := func(t int64) string {
		at := time.Unix(t, 0).UTC()
		if !o.UTC {
			at = at.Local()
		}
		pattern := strings.NewReplacer("YYYY", strconv.Itoa(at.Year()), "YY", pad(at.Year()%100), "MM", pad(int(at.Month())), "DD", pad(at.Day()),
			"HH", pad(at.Hour()), "mm", pad(at.Minute()), "ss", pad(at.Second()))
		return pattern.Replace(o.Pattern)
	}
	iso := func(t int64) string { return time.Unix(t, 0).UTC().Format("2006-01-02T15:04:05.000Z") }
	head := []string{"time", "iso"}
	switch o.Time {
	case "unix", "unixms", "iso":
		head = []string{"time"}
	case "custom":
		head = []string{"time"}
		if len(strings.Split(o.Pattern, o.Delimiter)) == 2 {
			head = []string{"date", "time"}
		}
	}
	var b strings.Builder
	if o.Header {
		b.WriteString(strings.Join(head, o.Delimiter))
		for i, c := range cols {
			if on[i] {
				b.WriteString(o.Delimiter + csvQuote(c, o.Delimiter))
			}
		}
	}
	for k, bar := range bars {
		if k > 0 || o.Header {
			b.WriteByte('\n')
		}
		switch o.Time {
		case "unix":
			b.WriteString(strconv.FormatInt(bar.Time, 10))
		case "unixms":
			b.WriteString(strconv.FormatInt(bar.Time*1000, 10))
		case "iso":
			b.WriteString(iso(bar.Time))
		case "custom":
			b.WriteString(custom(bar.Time))
		default:
			b.WriteString(strconv.FormatInt(bar.Time, 10) + o.Delimiter + iso(bar.Time))
		}
		for i, v := range [...]float64{bar.O, bar.H, bar.L, bar.C, bar.V} {
			if on[i] {
				b.WriteString(o.Delimiter + csvNumber(v, o))
			}
		}
		for i, c := range extra {
			if on[5+i] {
				v := math.NaN()
				if k < len(c.Values) {
					v = c.Values[k]
				}
				b.WriteString(o.Delimiter + csvNumber(v, o))
			}
		}
	}
	return b.String()
}

// csvSettings reads settings.csv over the defaults, and writeCSVSettings writes o into it, keeping the keys
// it doesn't know.
func csvSettings(st *state.State) csvOptions {
	o := csvDefaults()
	if st.Settings == nil || len(st.Settings.Extra["csv"]) == 0 {
		return o
	}
	var raw struct {
		Time         *string  `json:"time"`
		Pattern      *string  `json:"pattern"`
		UTC          *bool    `json:"utc"`
		Delimiter    *string  `json:"delimiter"`
		Decimals     *float64 `json:"decimals"`
		DecimalComma *bool    `json:"decimalComma"`
		Header       *bool    `json:"header"`
		Off          []string `json:"off"`
	}
	if json.Unmarshal(st.Settings.Extra["csv"], &raw) != nil {
		return o
	}
	if raw.Time != nil {
		o.Time = *raw.Time
	}
	if raw.Pattern != nil && *raw.Pattern != "" {
		o.Pattern = *raw.Pattern
	}
	if raw.UTC != nil {
		o.UTC = *raw.UTC
	}
	if raw.Delimiter != nil && *raw.Delimiter != "" {
		o.Delimiter = *raw.Delimiter
	}
	if raw.Decimals != nil {
		d := int(min(max(*raw.Decimals, 0), 12))
		o.Decimals = &d
	}
	if raw.DecimalComma != nil {
		o.DecimalComma = *raw.DecimalComma
	}
	if raw.Header != nil {
		o.Header = *raw.Header
	}
	o.Off = raw.Off
	return o
}

func writeCSVSettings(st *state.State, o csvOptions) {
	if st.Settings == nil {
		st.Settings = &state.Settings{}
	}
	kept := map[string]json.RawMessage{}
	json.Unmarshal(st.Settings.Extra["csv"], &kept)
	set := func(k string, v any) {
		if b, err := json.Marshal(v); err == nil {
			kept[k] = b
		}
	}
	set("time", o.Time)
	set("pattern", o.Pattern)
	set("utc", o.UTC)
	set("delimiter", o.Delimiter)
	set("decimals", o.Decimals)
	set("decimalComma", o.DecimalComma)
	set("header", o.Header)
	off := o.Off
	if off == nil {
		off = []string{}
	}
	set("off", off)
	b, err := json.Marshal(kept)
	if err != nil {
		return
	}
	if st.Settings.Extra == nil {
		st.Settings.Extra = map[string]json.RawMessage{}
	}
	st.Settings.Extra["csv"] = b
}

// The dialog's choices, in their order: TradingView's two time formats first.
var (
	csvTimes      = []string{"unix", "iso", "unix+iso", "unixms", "custom"}
	csvTimeNames  = []string{"UNIX timestamp", "ISO time", "Unix seconds and ISO", "Unix milliseconds", "My own pattern"}
	csvDelims     = []string{",", ";", "\t", "|"}
	csvDelimNames = []string{"Comma ,", "Semicolon ;", "Tab", "Pipe |"}
)

// exportData is the dialog.
type exportData struct {
	dialog                         kit.Dialog
	slot                           uint64 // the chart it was opened for
	cancel, export                 kit.Button
	time, zone, delim, mark, heads kit.Select
	pattern, decimals              kit.TextField
	cols                           []kit.Checkbox
	bars                           []csvBar
	extra                          []csvColumn
	title                          string
}

func init() {
	addMenuRow(MenuLayouts, menuRow{ID: "exportdata", Order: 45, Group: 1,
		Row: func(s *Shell, _ menuCtx) (kit.MenuItem, bool) {
			return kit.MenuItem{Label: "Export chart data…"}, s.hasFiles()
		},
		Act: func(s *Shell, _ menuCtx) { s.openExportData() },
	})
}

// exportRows is the active chart's bars and its studies' plots, up to a replay's cut.
func (s *Shell) exportRows() ([]csvBar, []csvColumn) {
	c := s.cur().chart
	d := c.Data()
	if d == nil {
		return nil, nil
	}
	last, ok := c.LastBarTime()
	var bars []csvBar
	for _, b := range d.Bars {
		if ok && b.Time > last {
			break
		}
		bars = append(bars, csvBar{b.Time, b.Open, b.High, b.Low, b.Close, b.Volume})
	}
	var extra []csvColumn
	for _, st := range c.Studies() {
		if st.Hidden || st.Err != "" || st.Pending {
			continue
		}
		for _, sr := range st.Series {
			name := sr.Label
			if name == "" {
				name = st.Name
			}
			if short := st.Name; len(st.Series) == 1 && short != "" {
				name = short // a study of one plot is named by itself: "EMA"
			}
			extra = append(extra, csvColumn{Name: name, Values: sr.Values})
		}
	}
	for i, n := range csvNames(extra) {
		extra[i].Name = n // the dialog's columns as the file names them
	}
	return bars, extra
}

// openExportData opens the dialog for the active chart, on the options settings.csv has.
func (s *Shell) openExportData() {
	d := &s.toolsOf().export
	if d.dialog.Body == nil {
		d.cancel = kit.Button{Label: "Cancel"}
		d.export = kit.Button{Label: "Export", Kind: kit.Primary}
		d.dialog = kit.Dialog{Title: "Export chart data", Body: s.layoutExportData, Foot: []*kit.Button{&d.cancel, &d.export}, Default: &d.export}
		d.time.Options, d.delim.Options = csvTimeNames, csvDelimNames
		d.zone.Options = []string{"UTC", "This computer's time"}
		d.mark.Options = []string{"Point 1234.5", "Comma 1234,5"}
		d.heads.Options = []string{"Yes", "No"}
		d.decimals.Numeric, d.decimals.Whole, d.decimals.Placeholder = true, true, "As is"
		d.pattern.Placeholder = "DD/MM/YYYY HH:mm"
	}
	var o csvOptions
	s.cfg.State.View(func(st *state.State) { o = csvSettings(st) })
	sl := s.cur()
	d.slot = sl.id
	d.title = seriesTitle(sl.shown.Symbol, sl.shown.TF)
	d.bars, d.extra = s.exportRows()
	d.time.Value = max(slices.Index(csvTimes, o.Time), 0)
	d.delim.Value = max(slices.Index(csvDelims, o.Delimiter), 0)
	d.zone.Value, d.mark.Value, d.heads.Value = 0, 0, 0
	if !o.UTC {
		d.zone.Value = 1
	}
	if o.DecimalComma {
		d.mark.Value = 1
	}
	if !o.Header {
		d.heads.Value = 1
	}
	d.pattern.SetText(o.Pattern)
	d.decimals.SetText("")
	if o.Decimals != nil {
		d.decimals.SetText(strconv.Itoa(*o.Decimals))
	}
	names := []string{"open", "high", "low", "close", "volume"}
	for _, c := range d.extra {
		names = append(names, c.Name)
	}
	d.cols = make([]kit.Checkbox, len(names))
	for i, n := range names {
		d.cols[i] = kit.Checkbox{Label: n, Value: !slices.Contains(o.Off, n)}
	}
	// A column that settings.csv leaves out and this chart doesn't have stays left out.
	d.dialog.Open(&s.host, nil)
}

// exportOptions is what the dialog's controls say, over what settings.csv leaves out of other charts.
func (s *Shell) exportOptions() csvOptions {
	d := &s.toolsOf().export
	var was csvOptions
	s.cfg.State.View(func(st *state.State) { was = csvSettings(st) })
	o := csvOptions{Time: csvTimes[d.time.Value], Delimiter: csvDelims[d.delim.Value], UTC: d.zone.Value == 0,
		DecimalComma: d.mark.Value == 1, Header: d.heads.Value == 0, Pattern: d.pattern.Text()}
	if o.Pattern == "" {
		o.Pattern = csvDefaults().Pattern
	}
	if n, err := strconv.Atoi(strings.TrimSpace(d.decimals.Text())); err == nil {
		n = min(max(n, 0), 12)
		o.Decimals = &n
	}
	here := map[string]bool{}
	for i := range d.cols {
		here[d.cols[i].Label] = true
		if !d.cols[i].Value {
			o.Off = append(o.Off, d.cols[i].Label)
		}
	}
	for _, c := range was.Off {
		if !here[c] {
			o.Off = append(o.Off, c)
		}
	}
	return o
}

// exportPatternHint is the line under the fields while the time format is "My own pattern": its letters.
const exportPatternHint = "Pattern letters: YYYY YY MM DD HH mm ss"

// layoutExportData is the dialog's body, and its buttons' clicks.
func (s *Shell) layoutExportData(gtx layout.Context) layout.Dimensions {
	d, th, dp := &s.toolsOf().export, s.th, gtx.Dp
	switch {
	case d.cancel.Clicked(gtx):
		d.dialog.Close(&s.host)
	case d.export.Clicked(gtx):
		o := s.exportOptions()
		s.update(func(st *state.State) { writeCSVSettings(st, o) })
		ext := ".csv"
		if o.Delimiter == "\t" {
			ext = ".tsv"
		}
		sym, tf := s.cur().shown.Symbol, s.cur().shown.TF
		if sl := s.slotByID(d.slot); sl != nil {
			sym, tf = sl.shown.Symbol, sl.shown.TF
		}
		name, text := strings.ReplaceAll(ticker(sym), "/", "-")+"-"+tf+ext, chartCSV(d.bars, d.extra, o)
		d.dialog.Close(&s.host)
		s.toolsGo(func(ctx context.Context) func(*Shell) {
			where, err := s.cfg.Files.Save(ctx, name, []byte(text))
			return func(s *Shell) {
				if err != nil {
					s.host.Toast("Couldn't save the chart's data: "+err.Error(), kit.Failure)
					return
				}
				s.host.Toast("Chart data saved: "+where, kit.Info)
			}
		})
	}
	for _, sel := range []*kit.Select{&d.time, &d.zone, &d.delim, &d.mark, &d.heads} {
		sel.Kind = kit.Plain
	}
	width := gtx.Constraints.Max.X
	y := 0
	row := func(w layout.Widget) {
		rgtx := gtx
		rgtx.Constraints = layout.Constraints{Max: image.Pt(width, 1<<20)}
		rgtx.Constraints.Min.X = width
		at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		y += w(rgtx).Size.Y + dp(12)
		at.Pop()
	}
	field := func(label string, w layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return kit.Field(gtx, th, label, w) }
	}
	sel := func(s *kit.Select) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return s.Layout(gtx, th) }
	}
	row(field("Chart", func(gtx layout.Context) layout.Dimensions { return th.Label(gtx, d.title, kit.Roomy, th.Text) }))
	row(field("Time format", sel(&d.time)))
	custom := csvTimes[d.time.Value] == "custom"
	row(func(gtx layout.Context) layout.Dimensions {
		fields := []layout.Widget{
			field("Separator", sel(&d.delim)),
			field("Decimals", func(gtx layout.Context) layout.Dimensions { return d.decimals.Layout(gtx, th, &s.focus) }),
			field("Decimal mark", sel(&d.mark)),
			field("Header row", sel(&d.heads)),
		}
		if custom {
			fields = append(fields,
				field("Pattern", func(gtx layout.Context) layout.Dimensions { return d.pattern.Layout(gtx, th, &s.focus) }),
				field("Pattern time zone", sel(&d.zone)))
		}
		return kit.Grid(gtx, fields...)
	})
	if custom {
		// The pattern's letters, on a line of their own: in the field's label they were cut off.
		row(func(gtx layout.Context) layout.Dimensions {
			return th.Label(gtx, exportPatternHint, kit.Small, th.Muted)
		})
	}
	row(field("Columns", func(gtx layout.Context) layout.Dimensions {
		x, yy, line := 0, 0, 0
		for i := range d.cols {
			m := op.Record(gtx.Ops)
			cgtx := gtx
			cgtx.Constraints.Min = image.Point{}
			size := d.cols[i].Layout(cgtx, th).Size
			c := m.Stop()
			if x > 0 && x+size.X > gtx.Constraints.Max.X {
				x, yy, line = 0, yy+line+dp(8), 0
			}
			at := op.Offset(image.Pt(x, yy)).Push(gtx.Ops)
			c.Add(gtx.Ops)
			at.Pop()
			x, line = x+size.X+dp(16), max(line, size.Y)
		}
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, yy+line)}
	}))
	return layout.Dimensions{Size: image.Pt(width, max(0, y-dp(12)))}
}
