package imports

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/jsonx"
	"tradecraft/internal/series"
	"tradecraft/internal/store"
)

// Ported from quant-terminal/test/imports.test.js. From a Skool comment: 1-minute bars
// exported from Alpaca, and a strategy written elsewhere.

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "tc-imports-")
	if err != nil {
		panic(err)
	}
	store.DataDir = dir
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

var t0 = time.Date(2026, 10, 14, 13, 30, 0, 0, time.UTC).Unix()

// minute is 600 1-minute bars.
var minute = func() []series.Candle {
	out := make([]series.Candle, 600)
	for i := range out {
		c := 60000 + 50*math.Sin(float64(i)/20) + float64(i)
		out[i] = series.Candle{Time: t0 + int64(i)*60, Open: c - 3, High: c + 10, Low: c - 10, Close: c, Volume: float64(1 + i%7)}
	}
	return out
}()

func num(f float64) string { return string(jsonx.Num(f)) }

// alpacaCSV is the bars the way alpaca-py's DataFrame.to_csv() writes them.
func alpacaCSV() string {
	var b strings.Builder
	b.WriteString("symbol,timestamp,open,high,low,close,volume,trade_count,vwap")
	for _, m := range minute {
		ts := time.Unix(m.Time, 0).UTC().Format("2006-01-02 15:04:05") + "+00:00"
		fmt.Fprintf(&b, "\nBTC/USD,%s,%s,%s,%s,%s,%s,12,%s", ts, num(m.Open), num(m.High), num(m.Low), num(m.Close), num(m.Volume), num(m.Close))
	}
	return b.String()
}

func mustMatch(t *testing.T, err error, pattern string) {
	t.Helper()
	if err == nil {
		t.Fatalf("no error, want one matching %q", pattern)
	}
	if !regexp.MustCompile(pattern).MatchString(err.Error()) {
		t.Fatalf("error %q doesn't match %q", err.Error(), pattern)
	}
}

func TestParseTime(t *testing.T) {
	want := time.Date(2026, 10, 14, 14, 30, 0, 0, time.UTC).Unix()
	for _, s := range []string{
		"2026-10-14 14:30:00",
		"2026-10-14T14:30:00Z",
		"2026-10-14T14:30:00.000Z",
		"2026-10-14 14:30:00+00:00",
		"2026-10-14T10:30:00-04:00",
		"2026-10-14T20:00:00+0530",
		"2026/10/14 14:30 UTC",
		"2026-10-14t14:30:00z",
		fmt.Sprint(want),
		fmt.Sprint(want * 1000),
		fmt.Sprint(want * 1000000),
		fmt.Sprint(want * 1000000000),
		fmt.Sprint(want) + ".75",
	} {
		if got, ok := ParseTime(s, ""); !ok || got != want {
			t.Errorf("ParseTime(%q) = %d, %v; want %d", s, got, ok, want)
		}
	}
	if got, ok := ParseTime("2026.10.14", "14:30"); !ok || got != want {
		t.Errorf("split date/time = %d, %v", got, ok)
	}
	if got, _ := ParseTime("2026-10-14", ""); got != time.Date(2026, 10, 14, 0, 0, 0, 0, time.UTC).Unix() {
		t.Errorf("date only = %d", got)
	}
	// Date.UTC rolls over out-of-range fields and reads years 0-99 as 1900-1999.
	if got, _ := ParseTime("2026-13-01", ""); got != time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC).Unix() {
		t.Errorf("month 13 = %d", got)
	}
	if got, _ := ParseTime("0099-01-01", ""); got != time.Date(1999, 1, 1, 0, 0, 0, 0, time.UTC).Unix() {
		t.Errorf("year 0099 = %d", got)
	}
	for _, s := range []string{"14/10/2026", "20261014", "abc", "", "1e9", "2026-10-14 14:30:00 PST"} {
		if _, ok := ParseTime(s, ""); ok {
			t.Errorf("ParseTime(%q) should fail", s)
		}
	}
}

func TestTfLabel(t *testing.T) {
	for sec, want := range map[int64]string{1: "1s", 30: "30s", 60: "1m", 300: "5m", 3600: "1h", 14400: "4h", 86400: "1D", 604800: "1W", 2592000: "1M", 90: "90s"} {
		if got := TfLabel(sec); got != want {
			t.Errorf("TfLabel(%d) = %q, want %q", sec, got, want)
		}
	}
}

func TestCleanName(t *testing.T) {
	for raw, want := range map[string]string{
		"btc 1m (Alpaca).csv":                  "BTC_1M_ALPACA",
		"long-history.csv":                     "LONG_HISTORY",
		"test v10":                             "TEST_V10",
		"eth.TXT":                              "ETH",
		"__a__":                                "A",
		"a\nb\rc\u2028d\u2029e.csv":            "A_B_C_D_E",
		"straße.csv":                           "STRASSE",
		"abcdefghijklmnopqrstuvwxyz0123456789": "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123",
	} {
		if got, err := CleanName(raw); err != nil || got != want {
			t.Errorf("CleanName(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{"", ".csv", "!!!", "日本"} {
		_, err := CleanName(raw)
		mustMatch(t, err, `^Give the file a name made of letters or digits$`)
	}
}

func TestJSNumber(t *testing.T) {
	for s, want := range map[string]float64{
		"": 0, "  ": 0, "1": 1, " 2.5 ": 2.5, "+3": 3, "-4": -4, ".5": 0.5, "5.": 5, "1e3": 1000,
		"0x1A": 26, "0b101": 5, "0o17": 15,
	} {
		if got := jsNumber(s); got != want {
			t.Errorf("jsNumber(%q) = %v, want %v", s, got, want)
		}
	}
	if !math.IsInf(jsNumber("-Infinity"), -1) || !math.IsInf(jsNumber("1e999"), 1) {
		t.Error("Infinity")
	}
	for _, s := range []string{"abc", "1,5", "1_000", "inf", "NaN", "-0x1", "0x", "1e", "--1"} {
		if got := jsNumber(s); !math.IsNaN(got) {
			t.Errorf("jsNumber(%q) = %v, want NaN", s, got)
		}
	}
}

func TestAlpacaExport(t *testing.T) {
	p, err := ParseBars(alpacaCSV())
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Bars) != 600 || p.BaseSeconds != 60 {
		t.Fatalf("bars %d, base %d", len(p.Bars), p.BaseSeconds)
	}
	if p.Bars[0] != minute[0] {
		t.Fatalf("first bar %+v, want %+v", p.Bars[0], minute[0])
	}
	// Streaming a file gives the same bars as parsing the text.
	q, err := parseBars(readerLines(strings.NewReader("\xef\xbb\xbf"+alpacaCSV()+"\r\n")), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(q.Bars) != 600 || q.Bars[599] != p.Bars[599] {
		t.Fatal("reader and string parse differ")
	}
}

func TestHeaderlessAndMetaTrader(t *testing.T) {
	var tv, mt strings.Builder
	mt.WriteString("Date;Time;Open;High;Low;Close;Volume")
	for i, b := range minute[:20] {
		if i > 0 {
			tv.WriteString("\n")
		}
		fmt.Fprintf(&tv, "%d,%s,%s,%s,%s,%s", b.Time, num(b.Open), num(b.High), num(b.Low), num(b.Close), num(b.Volume))
		d := time.Unix(b.Time, 0).UTC()
		fmt.Fprintf(&mt, "\n%s;%s;%s;%s;%s;%s;%s", d.Format("2006.01.02"), d.Format("15:04"), num(b.Open), num(b.High), num(b.Low), num(b.Close), num(b.Volume))
	}
	p, err := ParseBars(tv.String())
	if err != nil || len(p.Bars) != 20 {
		t.Fatalf("TradingView rows: %v", err)
	}
	p, err = ParseBars(mt.String())
	if err != nil {
		t.Fatal(err)
	}
	if p.Bars[5].Time != minute[5].Time {
		t.Fatalf("MetaTrader time %d, want %d", p.Bars[5].Time, minute[5].Time)
	}
	// Tabs, quotes, comments and blank lines.
	var tab strings.Builder
	tab.WriteString("# exported\n\"time\"\t\"close\"\n\n")
	for _, b := range minute[:12] {
		fmt.Fprintf(&tab, "\"%d\"\t%s\r\n", b.Time, num(b.Close))
	}
	p, err = ParseBars(tab.String())
	if err != nil || len(p.Bars) != 12 || p.Bars[0].Open != minute[0].Close || p.Bars[0].High != minute[0].Close {
		t.Fatalf("tab file: %v %+v", err, p)
	}
}

func TestRefusals(t *testing.T) {
	_, err := ParseBars("time,open,high,low,close\n14/10/2026,1,2,0,1\n")
	mustMatch(t, err, `^Row 2: couldn't read the time "14/10/2026"\. Use a time like 2026-10-14 14:30:00 \(UTC\), an ISO time like 2026-10-14T14:30:00Z, or Unix seconds\.$`)
	_, err = ParseBars(strings.Replace(alpacaCSV(), "\nBTC/USD,", "\nETH/USD,", 1))
	mustMatch(t, err, `^The file has 2 symbols \(ETH/USD, BTC/USD\.\.\.\)\. Import one symbol per file\.$`)
	_, err = ParseBars(strings.Join(strings.Split(alpacaCSV(), "\n")[:5], "\n"))
	mustMatch(t, err, `^Only 4 usable bars in the file\. It needs at least 10\.$`)
	_, err = ParseBars("a,b\n1,2")
	mustMatch(t, err, `^Couldn't find the time and close columns`)
	_, err = ParseBars("\n# only a comment\n  \n")
	mustMatch(t, err, `^The file is empty$`)
	// A short row reads its missing time cell as "undefined", as JS does.
	_, err = ParseBars("close,time\n1")
	mustMatch(t, err, `^Row 2: couldn't read the time "undefined"\.`)
	// Rows without a close are skipped and counted.
	var b strings.Builder
	b.WriteString("time,close")
	for i, m := range minute[:15] {
		c := num(m.Close)
		if i%5 == 0 {
			c = ""
		}
		fmt.Fprintf(&b, "\n%d,%s", m.Time, c)
	}
	p, err := ParseBars(b.String())
	if err != nil || p.Skipped != 3 || len(p.Bars) != 12 {
		t.Fatalf("skipped rows: %v %+v", err, p)
	}
}

func TestImportedBarsChart(t *testing.T) {
	s, err := ImportBars("btc 1m (alpaca).csv", alpacaCSV())
	if err != nil {
		t.Fatal(err)
	}
	if s.Symbol != "CSV:BTC_1M_ALPACA" || s.Tf != "1m" || s.Bars != 600 {
		t.Fatalf("summary %+v", s)
	}
	j, _ := json.Marshal(s)
	if want := fmt.Sprintf(`{"name":"BTC_1M_ALPACA","symbol":"CSV:BTC_1M_ALPACA","bars":600,"tf":"1m","from":%d,"to":%d,"skipped":0}`, minute[0].Time, minute[599].Time); string(j) != want {
		t.Fatalf("summary JSON\n got %s\nwant %s", j, want)
	}
	m1, err := CSVCandles("BTC_1M_ALPACA", "1m", 1000)
	if err != nil || len(m1.Candles) != 600 || m1.Provider != "Your file BTC_1M_ALPACA.csv" {
		t.Fatalf("1m: %v %d %q", err, len(m1.Candles), m1.Provider)
	}
	if m1.Notes[0] != "Your own bars from BTC_1M_ALPACA.csv." {
		t.Fatalf("1m note %q", m1.Notes[0])
	}
	m5, err := CSVCandles("BTC_1M_ALPACA", "5m", 1000)
	if err != nil || len(m5.Candles) != 120 {
		t.Fatalf("5m: %v %d", err, len(m5.Candles))
	}
	want := series.Candle{Time: minute[0].Time, Open: minute[0].Open, Close: minute[4].Close, Low: math.Inf(1), High: math.Inf(-1)}
	for _, b := range minute[:5] {
		want.High = math.Max(want.High, b.High)
		want.Low = math.Min(want.Low, b.Low)
		want.Volume += b.Volume
	}
	if m5.Candles[0] != want {
		t.Fatalf("5m bar %+v, want %+v", m5.Candles[0], want)
	}
	if !strings.Contains(m5.Notes[0], "built from its 1m bars") {
		t.Fatalf("5m note %q", m5.Notes[0])
	}
	last, _ := CSVCandles("BTC_1M_ALPACA", "1m", 10)
	if len(last.Candles) != 10 || last.Candles[9] != minute[599] {
		t.Fatal("limit keeps the most recent bars")
	}
	if all, _ := CSVCandles("BTC_1M_ALPACA", "1m", 0); len(all.Candles) != 600 {
		t.Fatal("limit 0 is slice(-0): every bar")
	}
	_, err = CSVCandles("BTC_1M_ALPACA", "30s", 0)
	mustMatch(t, err, `^BTC_1M_ALPACA has 1m bars, so it charts at 1m and longer\.$`)
	if st := errStatus(err); st != 400 {
		t.Fatalf("status %d", st)
	}
	_, err = CSVCandles("NOPE", "1m", 0)
	mustMatch(t, err, `^There's no imported file called NOPE\. Import it from the strategy tester's "Your own data" row\.$`)
	if st := errStatus(err); st != 404 {
		t.Fatalf("status %d", st)
	}
	_, err = CSVCandles("../imports/BTC_1M_ALPACA", "1m", 0)
	mustMatch(t, err, `^There's no imported file called`)

	found := false
	for _, x := range ListImports() {
		if x.Symbol == "CSV:BTC_1M_ALPACA" && x.Bars == 600 {
			found = true
		}
	}
	if !found {
		t.Fatal("not listed")
	}
	// The cache notices a file changed on disk.
	file := filepath.Join(Dir(), "BTC_1M_ALPACA.csv")
	short := strings.Join(strings.Split(alpacaCSV(), "\n")[:101], "\n")
	os.WriteFile(file, []byte(short), 0o644)
	future := time.Now().Add(time.Hour)
	os.Chtimes(file, future, future)
	if c, _ := CSVCandles("BTC_1M_ALPACA", "1m", 0); len(c.Candles) != 100 {
		t.Fatalf("after rewrite: %d bars", len(c.Candles))
	}
	os.Remove(file)
}

func TestListShowsUnreadableFiles(t *testing.T) {
	os.MkdirAll(Dir(), 0o755)
	file := filepath.Join(Dir(), "BROKEN.csv")
	os.WriteFile(file, []byte("a,b\n1,2"), 0o644)
	defer os.Remove(file)
	var hit *Summary
	list := ListImports()
	for i := range list {
		if list[i].Name == "BROKEN" {
			hit = &list[i]
		}
	}
	if hit == nil {
		t.Fatal("not listed")
	}
	j, _ := json.Marshal(hit)
	if string(j) != `{"name":"BROKEN","symbol":"CSV:BROKEN","error":"Couldn't find the time and close columns. Name them time, open, high, low, close and volume in the first row."}` {
		t.Fatalf("got %s", j)
	}
}

func TestEmptyListIsArray(t *testing.T) {
	saved := store.DataDir
	store.DataDir = filepath.Join(t.TempDir(), "none")
	defer func() { store.DataDir = saved }()
	j, _ := json.Marshal(ListImports())
	if string(j) != "[]" {
		t.Fatalf("got %s", j)
	}
}

func TestSignals(t *testing.T) {
	s, err := ParseSignals("time,position\n2026-10-14 13:30,0\n2026-10-14 13:31,1\n2026-10-14 13:32,1\n2026-10-14 13:33,short\n2026-10-14 13:34,flat\n")
	if err != nil {
		t.Fatal(err)
	}
	if s.Rows != 5 {
		t.Fatalf("rows %d", s.Rows)
	}
	var pos []float64
	for _, c := range s.Changes {
		pos = append(pos, c.Pos)
	}
	if fmt.Sprint(pos) != "[0 1 -1 0]" {
		t.Fatalf("changes %v", pos)
	}
	_, err = ParseSignals("time,position\n2026-10-14 13:30,2\n")
	mustMatch(t, err, `^Row 2: the position "2" isn't one of 1 \(long\), 0 \(flat\) or -1 \(short\)\.$`)
	_, err = ParseSignals("time,position\n")
	mustMatch(t, err, `^The file has no rows$`)
	_, err = ParseSignals("foo,bar\nx,y\n")
	mustMatch(t, err, `^Couldn't find the time and position columns\. Name them time and position in the first row\.$`)
	// Headerless: time first, position last; an empty position is flat (Number("") is 0).
	s, err = ParseSignals(fmt.Sprintf("%d,x,1\n%d,x,\n%d,x,SELL", t0, t0+60, t0+120))
	if err != nil || s.Rows != 3 || len(s.Changes) != 3 || s.Changes[1].Pos != 0 || s.Changes[2].Pos != -1 {
		t.Fatalf("headerless: %v %+v", err, s)
	}
}

func TestSignalIndicatorSource(t *testing.T) {
	s, err := ParseSignals(fmt.Sprintf("time,position\n%d,0\n%d,1\n%d,-1\n%d,0", minute[0].Time, minute[10].Time, minute[17].Time, minute[22].Time))
	if err != nil {
		t.Fatal(err)
	}
	src, err := SignalIndicatorSource("test.csv", s)
	if err != nil {
		t.Fatal(err)
	}
	head := fmt.Sprintf("// Position signal imported from TEST on %s.\n// +1 long, 0 flat, -1 short, each holding until the next change. Import the CSV again to replace it.\nconst T = [%d,%d,%d,%d];\nconst P = [0,1,-1,0];\n\nexport default {\n  name: \"Signal: TEST\",\n",
		time.Now().UTC().Format("2006-01-02"), minute[0].Time, minute[10].Time, minute[17].Time, minute[22].Time)
	if !strings.HasPrefix(src, head) {
		t.Fatalf("source starts\n%s", src[:300])
	}
	if !strings.HasSuffix(src, "    return { position, colors };\n  },\n};\n") {
		t.Fatal("source ending")
	}
	if _, err := SignalIndicatorSource("...", s); err == nil {
		t.Fatal("a name with no letter or digit")
	}
}

func TestSignalStrategy(t *testing.T) {
	var buf strings.Builder
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.Encode(SignalStrategy("custom:signal-test_v10"))
	j := strings.TrimSpace(buf.String())
	want := `{"indicators":{"signal":{"id":"custom:signal-test_v10"}},"entryLong":[{"left":"signal","op":">","right":0}],"exitLong":[{"left":"signal","op":"<=","right":0}],"entryShort":[{"left":"signal","op":"<","right":0}],"exitShort":[{"left":"signal","op":">=","right":0}]}`
	if string(j) != want {
		t.Fatalf("got %s", j)
	}
}

// From a YouTube comment: "does it allow more than 20000 chart history".
func TestLongHistory(t *testing.T) {
	var b strings.Builder
	b.WriteString("time,open,high,low,close,volume")
	for i := 0; i < 30000; i++ {
		c := 100 + i%50
		fmt.Fprintf(&b, "\n%s,%d,%d,%d,%d,1", time.Unix(t0+int64(i)*60, 0).UTC().Format("2006-01-02T15:04:05.000Z"), c, c+1, c-1, c)
	}
	s, err := ImportBars("long-history.csv", b.String())
	if err != nil || s.Bars != 30000 {
		t.Fatalf("%v %+v", err, s)
	}
	got, err := CSVCandles("LONG_HISTORY", "1m", series.MaxBars+5000)
	if err != nil || len(got.Candles) != 30000 {
		t.Fatalf("%v %d", err, len(got.Candles))
	}
	// Read back from disk, not from the cache the import filled.
	mu.Lock()
	delete(parsed, "LONG_HISTORY")
	mu.Unlock()
	again, err := CSVCandles("LONG_HISTORY", "1h", 0)
	if err != nil || len(again.Candles) != 501 { // 13:30 to 13:29 500 hours later, from the 13:00 bucket
		t.Fatalf("%v %d", err, len(again.Candles))
	}
}

func errStatus(err error) int { return httpx.StatusOf(err) }

// An import's bars before a time, for replay and compare: the last limit of them, and Reached at the file's
// first bar.
func TestCSVCandlesBefore(t *testing.T) {
	if _, err := ImportBars("before 1m.csv", alpacaCSV()); err != nil {
		t.Fatal(err)
	}
	end := minute[300].Time
	ch, err := CSVCandlesBefore("BEFORE_1M", "1m", end, 100)
	if err != nil || len(ch.Candles) != 100 || ch.Candles[99] != minute[299] || ch.Candles[0] != minute[200] || ch.Reached {
		t.Fatalf("%d bars, reached %v, %v", len(ch.Candles), ch.Reached, err)
	}
	ch, err = CSVCandlesBefore("BEFORE_1M", "5m", end, 1000)
	if err != nil || len(ch.Candles) != 60 || !ch.Reached || ch.Candles[59].Time >= end {
		t.Fatalf("5m: %d bars, reached %v, %v", len(ch.Candles), ch.Reached, err)
	}
	ch, err = CSVCandlesBefore("BEFORE_1M", "1m", minute[0].Time, 100)
	if err != nil || len(ch.Candles) != 0 || !ch.Reached || ch.Candles == nil {
		t.Fatalf("before the first bar: %v bars, reached %v, %v", ch.Candles, ch.Reached, err)
	}
}

// An import's newest bars say when they begin with the file's first, so that an alert on them knows there are
// no more to load.
func TestCSVCandlesSayWhenTheyHaveTheFirst(t *testing.T) {
	if _, err := ImportBars("reach 1m.csv", alpacaCSV()); err != nil {
		t.Fatal(err)
	}
	if ch, err := CSVCandles("REACH_1M", "1m", 100); err != nil || len(ch.Candles) != 100 || ch.Reached {
		t.Errorf("the newest 100: %d bars, reached %v, %v", len(ch.Candles), ch.Reached, err)
	}
	if ch, err := CSVCandles("REACH_1M", "1m", 50000); err != nil || ch.Candles[0] != minute[0] || !ch.Reached {
		t.Errorf("all of them: %d bars, reached %v, %v", len(ch.Candles), ch.Reached, err)
	}
}

// A file of 1h bars may end with the bar that was open when it was written, at the time of its last trade.
func TestAFilesNewestBarAtItsLastTradeIsntLate(t *testing.T) {
	var b strings.Builder
	b.WriteString("time,open,high,low,close,volume")
	from := time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)
	for i := range 64 { // to 15:00 on the third day
		fmt.Fprintf(&b, "\n%s,1,2,1,2,5", from.Add(time.Duration(i)*time.Hour).Format(time.RFC3339))
	}
	fmt.Fprintf(&b, "\n%s,1,2,1,2,5", from.Add(63*time.Hour+42*time.Minute).Format(time.RFC3339))
	if _, err := ImportBars("last trade.csv", b.String()); err != nil {
		t.Fatal(err)
	}
	ch, err := CSVCandles("LAST_TRADE", "4h", 0)
	if err != nil || ch.Late != 0 {
		t.Errorf("%d s late, %v", ch.Late, err)
	}
}
