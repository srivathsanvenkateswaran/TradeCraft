// Package imports reads your own data files, kept in data/imports/ on this computer. Port of
// quant-terminal/lib/imports.js.
//
//   - Bars: an OHLCV CSV (1-minute bars exported from Alpaca, a broker, anywhere). It charts as
//     CSV:<NAME> on its own timeframe and any longer one (built from its bars), and backtests
//     like any other symbol.
//   - Signals: a CSV of time and position (+1 long, 0 flat, -1 short). It becomes an indicator
//     (custom/signal-<name>.js), so the strategy tester and the quant checks run on your
//     strategy exactly as your own code decided it.
package imports

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/jsonx"
	"tradecraft/internal/series"
	"tradecraft/internal/store"
)

// Dir is the folder imported files live in (data/imports).
func Dir() string { return filepath.Join(store.DataDir, "imports") }

var (
	extRe     = regexp.MustCompile(`\.(?:[cC][sS][vV]|[tT][xX][tT])$`)
	nonNameRe = regexp.MustCompile(`[^A-Z0-9]+`)
)

// CleanName turns a file name into a name that is safe as a file name and as a ticker:
// "btc 1m (Alpaca).csv" -> "BTC_1M_ALPACA".
func CleanName(raw string) (string, error) {
	n := nonNameRe.ReplaceAllString(jsUpper(extRe.ReplaceAllString(raw, "")), "_")
	n = strings.Trim(n, "_")
	if len(n) > 30 {
		n = n[:30]
	}
	if n == "" {
		return "", bad(400, "Give the file a name made of letters or digits")
	}
	return n, nil
}

// ---------- bars: store, list, chart ----------

// Summary describes one imported bar file (GET /api/imports, POST /api/import/bars). A file
// that can't be read has only Name, Symbol and Error.
type Summary struct {
	Name    string `json:"name"`
	Symbol  string `json:"symbol"`
	Bars    int    `json:"bars"`
	Tf      string `json:"tf"`
	From    int64  `json:"from"`
	To      int64  `json:"to"`
	Skipped int    `json:"skipped"`
	Error   string `json:"error,omitempty"`
}

// MarshalJSON writes the two shapes the Node app sends: the full summary, or name, symbol
// and error for a file that can't be read.
func (s Summary) MarshalJSON() ([]byte, error) {
	if s.Error != "" {
		return json.Marshal(struct {
			Name   string `json:"name"`
			Symbol string `json:"symbol"`
			Error  string `json:"error"`
		}{s.Name, s.Symbol, s.Error})
	}
	type full Summary
	return json.Marshal(full(s))
}

func summary(name string, p *Bars) Summary {
	return Summary{
		Name:    name,
		Symbol:  "CSV:" + name,
		Bars:    len(p.Bars),
		Tf:      TfLabel(p.BaseSeconds),
		From:    p.Bars[0].Time,
		To:      p.Bars[len(p.Bars)-1].Time,
		Skipped: p.Skipped,
	}
}

// cached is a parsed file, with the timeframes built from it.
type cached struct {
	mtime time.Time
	size  int64
	*Bars
	byTf map[series.TF]*built
	used int64 // the number of the last use, not before that of any of its timeframes
}

type built struct {
	bars []series.Candle
	used int64
}

// listed is what the list says of a file for as long as the file doesn't change. It stays when the file's
// bars are forgotten.
type listed struct {
	mtime time.Time
	size  int64
	Summary
}

// maxCached is how many bars are kept in memory, of all files and timeframes together: 8 million take
// about 400 MB. What is being used is kept whatever its size.
var maxCached = 8_000_000

// entryCost is what a file or a timeframe counts for besides its bars, so that many short ones end too.
const entryCost = 64

var (
	mu     sync.Mutex
	parsed = map[string]*cached{}
	lists  = map[string]listed{}
	uses   int64
)

// remember keeps a parsed file. The caller holds mu.
func remember(name string, st os.FileInfo, p *Bars) *cached {
	if n := len(p.Bars); cap(p.Bars) > n+n/8 { // a file with many lines that aren't bars
		p.Bars = series.Exact(p.Bars)
	}
	c := &cached{mtime: st.ModTime(), size: st.Size(), Bars: p, byTf: map[series.TF]*built{}}
	parsed[name] = c
	lists[name] = listed{c.mtime, c.size, summary(name, p)}
	trim(c, nil)
	return c
}

// trim notes that c, and b of its timeframes, are in use, and forgets what was used the longest ago until
// at most maxCached bars are left: a file's timeframes go before the file does. The caller holds mu.
func trim(c *cached, b *built) {
	uses++
	c.used = uses
	if b != nil {
		b.used = uses
	}
	total := 0
	for _, c := range parsed {
		total += c.cost()
		for _, b := range c.byTf {
			total += b.cost()
		}
	}
	for total > maxCached {
		oldest, cost, forget := uses, 0, func() {}
		for name, c := range parsed {
			if c.used < oldest && len(c.byTf) == 0 {
				oldest, cost, forget = c.used, c.cost(), func() { delete(parsed, name) }
			}
			for tf, b := range c.byTf {
				if b.used < oldest {
					oldest, cost, forget = b.used, b.cost(), func() { delete(c.byTf, tf) }
				}
			}
		}
		if cost == 0 {
			return // only what is in use is left
		}
		forget()
		total -= cost
	}
}

// A cost is the room that is held, also where no bar is.
func (c *cached) cost() int { return entryCost + cap(c.Bars.Bars) }
func (b *built) cost() int  { return entryCost + cap(b.bars) }

func notFound(name string) error {
	return bad(404, "There's no imported file called %s. Import it from the strategy tester's \"Your own data\" row.", name)
}

// load returns the parsed file for name (caller holds mu).
func load(name string) (*cached, error) {
	if strings.ContainsAny(name, `/\`) || name == ".." {
		return nil, notFound(name) // never read outside the imports folder
	}
	file := filepath.Join(Dir(), name+".csv")
	st, err := os.Stat(file)
	if err != nil {
		return nil, notFound(name)
	}
	if hit := parsed[name]; hit != nil && hit.mtime.Equal(st.ModTime()) && hit.size == st.Size() {
		trim(hit, nil)
		return hit, nil
	}
	if st.IsDir() {
		return nil, errors.New("EISDIR: illegal operation on a directory, read")
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, withoutPath(err)
	}
	defer f.Close()
	p, err := parseBars(readerLines(f), estimateLines(f, st.Size()))
	if err != nil {
		return nil, withoutPath(err)
	}
	return remember(name, st, p), nil
}

// estimateLines guesses a file's line count from the lines in its first 64 KB.
func estimateLines(f *os.File, size int64) int {
	buf := make([]byte, 64<<10)
	n, _ := f.ReadAt(buf, 0)
	if n == 0 {
		return 0
	}
	lines := int64(bytes.Count(buf[:n], []byte{'\n'})) + 1
	return int(min(lines*size/int64(n)*11/10, size/minLine)) + 1
}

// ImportBars checks CSV text is a bar file, then saves it as data/imports/<NAME>.csv.
func ImportBars(rawName, text string) (Summary, error) {
	name, err := CleanName(rawName)
	if err != nil {
		return Summary{}, err
	}
	text = validUTF8(text)
	p, err := ParseBars(text)
	if err != nil {
		return Summary{}, err
	}
	mu.Lock()
	defer mu.Unlock()
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		return Summary{}, withoutPath(err)
	}
	if err := hasRoom(name+".csv", int64(len(text))); err != nil {
		return Summary{}, err
	}
	file := filepath.Join(Dir(), name+".csv")
	if err := writeText(file, text); err != nil {
		return Summary{}, withoutPath(err)
	}
	delete(parsed, name)
	if st, err := os.Stat(file); err == nil {
		// The file holds exactly the text just parsed, so keep the result instead of reading it again.
		remember(name, st, p)
	}
	return summary(name, p), nil
}

// The folder holds at most maxFiles files of maxBytes together. A file that is put there by hand isn't
// refused, but counts.
var (
	maxBytes int64 = 2_000_000_000
	maxFiles       = 500
)

// tempPrefix begins the name of a file that is being written.
const tempPrefix = ".import-"

// hasRoom reports whether the folder can take file with size bytes, in place of the one it may have. The
// caller holds mu.
func hasRoom(file string, size int64) error {
	entries, err := os.ReadDir(Dir())
	if err != nil {
		return withoutPath(err)
	}
	files := 1
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), tempPrefix) {
			os.Remove(filepath.Join(Dir(), e.Name())) // left by a crash: mu is held, so nobody writes it
			continue
		}
		if info, err := e.Info(); err == nil && !e.IsDir() && e.Name() != file {
			size += info.Size()
			files++
		}
	}
	if size > maxBytes || files > maxFiles {
		return bad(413, "Your imported files would be over %d files or %s GB. Delete some from data/imports first", maxFiles, strconv.FormatFloat(float64(maxBytes)/1e9, 'f', -1, 64))
	}
	return nil
}

// writeText saves text as file, for its owner only. The file that was there stays until all of it is
// written.
func writeText(file, text string) error {
	f, err := os.CreateTemp(filepath.Dir(file), tempPrefix+"*.tmp") // 0600
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), file)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

// withoutPath is err without the folder it happened in, which a browser on another machine has no use for.
func withoutPath(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	var le *os.LinkError
	if errors.As(err, &le) {
		return le.Err
	}
	return err
}

// ListImports lists data/imports/*.csv. A file that can't be read is listed with its error.
func ListImports() []Summary {
	out := []Summary{}
	entries, err := os.ReadDir(Dir())
	if err != nil {
		return out
	}
	mu.Lock()
	defer mu.Unlock()
	there := map[string]bool{}
	for _, e := range entries {
		f := e.Name()
		if !strings.HasSuffix(f, ".csv") {
			continue
		}
		name := strings.TrimSuffix(f, ".csv")
		there[name] = true
		if known, ok := lists[name]; ok {
			if st, err := e.Info(); err == nil && known.mtime.Equal(st.ModTime()) && known.size == st.Size() {
				out = append(out, known.Summary)
				continue
			}
		}
		p, err := load(name)
		if err != nil {
			out = append(out, Summary{Name: name, Symbol: "CSV:" + name, Error: err.Error()})
			continue
		}
		out = append(out, summary(name, p.Bars))
	}
	maps.DeleteFunc(lists, func(name string, _ listed) bool { return !there[name] })
	maps.DeleteFunc(parsed, func(name string, _ *cached) bool { return !there[name] })
	return out
}

// CSVCandles charts CSV:<name> at tf: the most recent limit bars, as slice(-limit) does (0
// means all of them), with Reached when they begin with the file's first. It refuses a timeframe shorter than
// the file's own.
func CSVCandles(name, tf string, limit int) (series.Chart, error) {
	mu.Lock()
	defer mu.Unlock()
	bars, ch, err := csvChart(name, tf)
	if err != nil {
		return series.Chart{}, err
	}
	start := 0
	if limit > 0 {
		start = max(0, len(bars)-limit)
	} else if limit < 0 {
		start = min(len(bars), -limit)
	}
	ch.Candles, ch.Reached = append([]series.Candle{}, bars[start:]...), start == 0
	return ch, nil
}

// CSVCandlesBefore is CSVCandles cut to the bars that opened before end, the last limit of them, for replay
// and compare. Reached is true when the file has no more before them. Only those bars are copied.
func CSVCandlesBefore(name, tf string, end int64, limit int) (series.Chart, error) {
	mu.Lock()
	defer mu.Unlock()
	bars, ch, err := csvChart(name, tf)
	if err != nil {
		return series.Chart{}, err
	}
	i := sort.Search(len(bars), func(i int) bool { return bars[i].Time >= end })
	start := max(0, i-limit)
	ch.Candles, ch.Reached = append([]series.Candle{}, bars[start:i]...), start == 0
	return ch, nil
}

// csvChart is the import's bars at tf, which are the cache's and mustn't be changed, and a chart without
// them. The caller holds mu.
func csvChart(name, tf string) ([]series.Candle, series.Chart, error) {
	p, err := load(name)
	if err != nil {
		return nil, series.Chart{}, err
	}
	want, err := series.ParseTf(tf)
	if err != nil {
		return nil, series.Chart{}, err
	}
	if want.Seconds < p.BaseSeconds {
		base := TfLabel(p.BaseSeconds)
		return nil, series.Chart{}, bad(400, "%s has %s bars, so it charts at %s and longer.", name, base, base)
	}
	b := p.byTf[want]
	if b == nil {
		b = &built{bars: series.Exact(series.Resample(p.Bars.Bars, want))}
		p.byTf[want] = b
	}
	trim(p, b)
	note := fmt.Sprintf("Your own bars from %s.csv.", name)
	if want.Seconds > p.BaseSeconds {
		note = fmt.Sprintf("Your own bars from %s.csv, built from its %s bars.", name, TfLabel(p.BaseSeconds))
	}
	base := series.TF{N: p.BaseSeconds, Unit: "s", Seconds: p.BaseSeconds}
	return b.bars, series.Chart{
		Late:     series.Late(p.Bars.Bars, base, want),
		Symbol:   "CSV:" + name,
		Tf:       tf,
		Provider: fmt.Sprintf("Your file %s.csv", name),
		Notes:    []string{note},
	}, nil
}

// ---------- signals ----------

// SignalIndicatorSource is the indicator file a signal becomes (custom/signal-<name>.js).
// Each bar takes the last position set before the next bar starts, so on a longer timeframe
// it's the position at the bar's close. The file is a program, so of the name it has only what
// CleanName leaves.
func SignalIndicatorSource(name string, s *Signal) (string, error) {
	name, err := CleanName(name)
	if err != nil {
		return "", err
	}
	ts := make([]byte, 0, len(s.Changes)*12)
	ps := make([]byte, 0, len(s.Changes)*3)
	ts, ps = append(ts, '['), append(ps, '[')
	for i, c := range s.Changes {
		if i > 0 {
			ts, ps = append(ts, ','), append(ps, ',')
		}
		ts = append(ts, jsonx.Num(float64(c.Time))...)
		ps = append(ps, jsonx.Num(c.Pos)...)
	}
	ts, ps = append(ts, ']'), append(ps, ']')
	return "// Position signal imported from " + name + " on " + time.Now().UTC().Format("2006-01-02") + `.
// +1 long, 0 flat, -1 short, each holding until the next change. Import the CSV again to replace it.
const T = ` + string(ts) + `;
const P = ` + string(ps) + `;

export default {
  name: ` + jsonString("Signal: "+name) + `,
  overlay: false,
  inputs: [],
  outputs: [{ key: "position", label: "Position", kind: "histogram", color: "#2962ff" }],
  levels: [0],
  calc(bars) {
    const position = new Array(bars.length).fill(NaN);
    const colors = new Array(bars.length).fill("#787b86");
    let k = -1;
    for (let i = 0; i < bars.length; i++) {
      const end = i + 1 < bars.length ? bars[i + 1].time : bars[i].time + (i ? bars[i].time - bars[i - 1].time : 86400);
      while (k + 1 < T.length && T[k + 1] < end) k++;
      if (k < 0) continue;
      position[i] = P[k];
      colors[i] = P[k] > 0 ? "#089981" : P[k] < 0 ? "#f23645" : "#787b86";
    }
    return { position, colors };
  },
};
`, nil
}

// jsonString is JSON.stringify for a string.
func jsonString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// Rule is one strategy tester condition.
type Rule struct {
	Left  string `json:"left"`
	Op    string `json:"op"`
	Right int    `json:"right"`
}

// Strategy is the strategy tester rules that trade a signal.
type Strategy struct {
	Indicators struct {
		Signal struct {
			ID string `json:"id"`
		} `json:"signal"`
	} `json:"indicators"`
	EntryLong  []Rule `json:"entryLong"`
	ExitLong   []Rule `json:"exitLong"`
	EntryShort []Rule `json:"entryShort"`
	ExitShort  []Rule `json:"exitShort"`
}

// SignalStrategy is the tester rules that trade a signal exactly: long while it's above 0,
// short while it's below.
func SignalStrategy(id string) Strategy {
	var s Strategy
	s.Indicators.Signal.ID = id
	s.EntryLong = []Rule{{"signal", ">", 0}}
	s.ExitLong = []Rule{{"signal", "<=", 0}}
	s.EntryShort = []Rule{{"signal", "<", 0}}
	s.ExitShort = []Rule{{"signal", ">=", 0}}
	return s
}
