package imports

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
)

// bad is a request error with its HTTP status (400 unless given).
func bad(status int, format string, a ...any) error {
	return &httpx.Error{Msg: fmt.Sprintf(format, a...), Status: status}
}

// ---------- CSV rows ----------

// A file can be 300 MB, so rows are read one line at a time instead of splitting the whole
// text up front. Lines split on \n or \r\n; blank lines and lines starting with # are skipped;
// cells are trimmed and lose one pair of surrounding double quotes.

// lineSource yields the file's lines without their line ending.
type lineSource func() (string, bool)

// stringLines walks text in place: every line is a substring, nothing is copied.
func stringLines(text string) lineSource {
	pos := 0
	return func() (string, bool) {
		if pos > len(text) {
			return "", false
		}
		rest := text[pos:]
		i := strings.IndexByte(rest, '\n')
		if i < 0 {
			pos = len(text) + 1
			return rest, true
		}
		pos += i + 1
		return strings.TrimSuffix(rest[:i], "\r"), true
	}
}

// readerLines reads lines from r as they are needed.
func readerLines(r io.Reader) lineSource {
	br := bufio.NewReaderSize(r, 1<<20)
	done := false
	return func() (string, bool) {
		if done {
			return "", false
		}
		line, err := br.ReadString('\n')
		if err != nil {
			done = true // the last line, with no line ending (possibly empty)
			return line, true
		}
		line = line[:len(line)-1]
		return strings.TrimSuffix(line, "\r"), true
	}
}

type rowReader struct {
	lines lineSource
	raw   int // raw lines read so far
	delim string
	cells []string
}

// nextLine is the next line that holds data.
func (rr *rowReader) nextLine() (string, bool) {
	for {
		l, ok := rr.lines()
		if !ok {
			return "", false
		}
		if rr.raw == 0 {
			l = strings.TrimPrefix(l, "\xef\xbb\xbf") // a UTF-8 byte order mark
		}
		rr.raw++
		if jsTrim(l) != "" && !strings.HasPrefix(l, "#") {
			return l, true
		}
	}
}

// split cuts a line into cells. The slice is reused by the next call.
func (rr *rowReader) split(l string) []string {
	rr.cells = rr.cells[:0]
	for {
		i := strings.Index(l, rr.delim)
		c := l
		if i >= 0 {
			c = l[:i]
		}
		rr.cells = append(rr.cells, unquote(jsTrim(c)))
		if i < 0 {
			return rr.cells
		}
		l = l[i+len(rr.delim):]
	}
}

// unquote drops one pair of surrounding quotes, as c.replace(/^"(.*)"$/, "$1") does.
func unquote(c string) string {
	if len(c) < 2 || c[0] != '"' || c[len(c)-1] != '"' {
		return c
	}
	mid := c[1 : len(c)-1]
	if strings.ContainsAny(mid, "\n\r\u2028\u2029") {
		return c // "." doesn't match line terminators
	}
	return mid
}

// next is the next row of cells (reused by the following call).
func (rr *rowReader) next() ([]string, bool) {
	l, ok := rr.nextLine()
	if !ok {
		return nil, false
	}
	return rr.split(l), true
}

// openRows finds the first row and the delimiter (whichever of , ; or tab splits it into the
// most cells, in that order on a tie). The header row is returned as its own copy.
func openRows(lines lineSource) (*rowReader, []string, error) {
	rr := &rowReader{lines: lines}
	first, ok := rr.nextLine()
	if !ok {
		return nil, nil, bad(400, "The file is empty")
	}
	rr.delim = ","
	best := strings.Count(first, ",")
	for _, d := range []string{";", "\t"} {
		if n := strings.Count(first, d); n > best {
			rr.delim, best = d, n
		}
	}
	header := append([]string(nil), rr.split(first)...)
	return rr, header, nil
}

// ---------- columns ----------

func norm(h string) string {
	h = strings.ToLower(h)
	var b strings.Builder
	for i := 0; i < len(h); i++ {
		c := h[i]
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			b.WriteByte(c)
		}
	}
	return b.String()
}

var aliases = struct {
	time, open, high, low, close, volume, position, symbol []string
}{
	time:     []string{"time", "timestamp", "datetime", "date", "t", "opentime", "datetimeutc", "dateutc", "timeutc", "ts", "unix", "barstart"},
	open:     []string{"open", "o", "openprice"},
	high:     []string{"high", "h", "highprice"},
	low:      []string{"low", "l", "lowprice"},
	close:    []string{"close", "c", "closeprice", "last", "price"},
	volume:   []string{"volume", "v", "vol", "basevolume"},
	position: []string{"position", "pos", "signal", "side", "target", "direction", "value"},
	symbol:   []string{"symbol", "ticker"},
}

// cols holds column indexes; -1 means the file has no such column.
type cols struct {
	time, timeOfDay, open, high, low, close, volume, position, symbol int
}

func indexOf(h []string, name string) int {
	for i, x := range h {
		if x == name {
			return i
		}
	}
	return -1
}

func columns(header []string) cols {
	h := make([]string, len(header))
	for i, x := range header {
		h[i] = norm(x)
	}
	find := func(names []string) int {
		for _, n := range names {
			if i := indexOf(h, n); i >= 0 {
				return i
			}
		}
		return -1
	}
	c := cols{
		time: find(aliases.time), timeOfDay: -1,
		open: find(aliases.open), high: find(aliases.high), low: find(aliases.low),
		close: find(aliases.close), volume: find(aliases.volume),
		position: find(aliases.position), symbol: find(aliases.symbol),
	}
	// MetaTrader-style exports: a date column and a separate time-of-day column.
	if d, t := indexOf(h, "date"), indexOf(h, "time"); d >= 0 && t >= 0 {
		c.time, c.timeOfDay = d, t
	}
	return c
}

// ---------- times ----------

// The time patterns run for every row of a file that can be 300 MB, so they are matched by
// hand rather than with regexp. dateRe is the pattern they implement, kept for the tests.
var dateRe = regexp.MustCompile(`(?i)^(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})(?:[T ]+(\d{1,2}):(\d{2})(?::(\d{2})(?:\.\d+)?)?)?` + jsWS + `*(Z|[+-]\d{2}:?\d{2}|UTC)?$`)

// isUnsigned matches /^\d+(\.\d+)?$/.
func isUnsigned(s string) bool {
	i := skipDigits(s, 0)
	if i == 0 {
		return false
	}
	if i < len(s) && s[i] == '.' {
		j := skipDigits(s, i+1)
		if j == i+1 {
			return false
		}
		i = j
	}
	return i == len(s)
}

func skipDigits(s string, i int) int {
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return i
}

// digitsAt reads between min and max digits at s[i:] (greedy) and returns the value and the
// index after them, or ok false.
func digitsAt(s string, i, min, max int) (v, next int, ok bool) {
	j := i
	for j < len(s) && j-i < max && s[j] >= '0' && s[j] <= '9' {
		v = v*10 + int(s[j]-'0')
		j++
	}
	return v, j, j-i >= min
}

// dateParts is a match of dateRe.
type dateParts struct {
	y, mo, d, hh, mi, ss int
	zone                 string // "" when absent
}

// matchDate matches s against dateRe.
func matchDate(s string) (p dateParts, ok bool) {
	i := 0
	sep := func() bool {
		if i < len(s) && (s[i] == '-' || s[i] == '/' || s[i] == '.') {
			i++
			return true
		}
		return false
	}
	if p.y, i, ok = digitsAt(s, i, 4, 4); !ok || !sep() {
		return p, false
	}
	if p.mo, i, ok = digitsAt(s, i, 1, 2); !ok || !sep() {
		return p, false
	}
	if p.d, i, ok = digitsAt(s, i, 1, 2); !ok {
		return p, false
	}
	// The optional time of day; if what follows it doesn't match, the regex backtracks and
	// tries without it.
	if q, j, ok := timeOfDay(s, i); ok {
		if zone, ok := zoneTail(s, j); ok {
			q.y, q.mo, q.d, q.zone = p.y, p.mo, p.d, zone
			return q, true
		}
	}
	zone, ok := zoneTail(s, i)
	p.zone = zone
	return p, ok
}

// timeOfDay matches (?:[T ]+(\d{1,2}):(\d{2})(?::(\d{2})(?:\.\d+)?)?) at s[i:].
func timeOfDay(s string, i int) (p dateParts, next int, ok bool) {
	j := i
	for j < len(s) && (s[j] == 'T' || s[j] == 't' || s[j] == ' ') {
		j++
	}
	if j == i {
		return p, i, false
	}
	if p.hh, j, ok = digitsAt(s, j, 1, 2); !ok || j >= len(s) || s[j] != ':' {
		return p, i, false
	}
	if p.mi, j, ok = digitsAt(s, j+1, 2, 2); !ok {
		return p, i, false
	}
	if j < len(s) && s[j] == ':' {
		if ss, k, ok := digitsAt(s, j+1, 2, 2); ok {
			p.ss, j = ss, k
			if j < len(s) && s[j] == '.' {
				if k := skipDigits(s, j+1); k > j+1 {
					j = k
				}
			}
		}
	}
	return p, j, true
}

// zoneTail matches \s*(Z|[+-]\d{2}:?\d{2}|UTC)?$ at s[i:] and returns the zone.
func zoneTail(s string, i int) (string, bool) {
	for i < len(s) {
		r, w := utf8.DecodeRuneInString(s[i:])
		if !jsSpace(r) {
			break
		}
		i += w
	}
	z := s[i:]
	switch {
	case z == "", strings.EqualFold(z, "Z"), strings.EqualFold(z, "UTC"):
		return z, true
	case z[0] == '+' || z[0] == '-':
		_, j, ok := digitsAt(z, 1, 2, 2)
		if ok && j < len(z) && z[j] == ':' {
			j++
		}
		if ok {
			_, j, ok = digitsAt(z, j, 2, 2)
		}
		return z, ok && j == len(z)
	}
	return "", false
}

// ParseTime reads a time as seconds since 1970 (UTC): Unix seconds, milliseconds,
// microseconds or nanoseconds; ISO 8601 with or without a zone (no zone means UTC); dates
// with -, / or . between year, month and day. timeOfDay is a separate time column ("" for
// none). ok is false when the cell isn't a time.
func ParseTime(c, timeOfDay string) (t int64, ok bool) {
	s := jsTrim(c)
	if timeOfDay == "" && isUnsigned(s) {
		n, _ := strconv.ParseFloat(s, 64)
		switch {
		case n > 1e17:
			return floorTime(n / 1e9)
		case n > 1e14:
			return floorTime(n / 1e6)
		case n > 1e11:
			return floorTime(n / 1e3)
		case n > 1e8:
			return floorTime(n)
		}
	}
	if timeOfDay != "" {
		s = s + " " + jsTrim(timeOfDay)
	}
	m, ok := matchDate(s)
	if !ok {
		return 0, false
	}
	y := m.y
	if y <= 99 {
		y += 1900 // Date.UTC reads years 0-99 as 1900-1999
	}
	t = time.Date(y, time.Month(m.mo), m.d, m.hh, m.mi, m.ss, 0, time.UTC).Unix()
	if z := m.zone; len(z) > 1 && (z[0] == '+' || z[0] == '-') {
		hh, j, _ := digitsAt(z, 1, 2, 2)
		if z[j] == ':' {
			j++
		}
		mm, _, _ := digitsAt(z, j, 2, 2)
		off := int64(hh*3600 + mm*60)
		if z[0] == '-' {
			t += off
		} else {
			t -= off
		}
	}
	return t, true
}

// floorTime is Math.floor(f) as int64. A time past what int64 holds (over 292 billion years)
// counts as unreadable; JavaScript would take it as a time.
func floorTime(f float64) (int64, bool) {
	if math.IsNaN(f) || f >= 9.2e18 {
		return 0, false
	}
	return int64(math.Floor(f)), true
}

// rowTime reads the time of one row.
func rowTime(row []string, c cols) (int64, bool) {
	tod := ""
	if c.timeOfDay >= 0 {
		tod, _ = cell(row, c.timeOfDay)
	}
	if v, ok := cell(row, c.time); ok {
		return ParseTime(v, tod)
	}
	return ParseTime("undefined", tod)
}

const timeHelp = "Use a time like 2026-10-14 14:30:00 (UTC), an ISO time like 2026-10-14T14:30:00Z, or Unix seconds."

func timeErr(r int, row []string, c cols) error {
	return bad(400, "Row %d: couldn't read the time \"%s\". %s", r+1, slice16(cellString(row, c.time), 40), timeHelp)
}

// TfLabel names a bar length in seconds: 60 -> "1m", 86400 -> "1D".
func TfLabel(sec int64) string {
	switch {
	case sec%2592000 == 0:
		return fmt.Sprintf("%dM", sec/2592000)
	case sec%604800 == 0:
		return fmt.Sprintf("%dW", sec/604800)
	case sec%86400 == 0:
		return fmt.Sprintf("%dD", sec/86400)
	case sec%3600 == 0:
		return fmt.Sprintf("%dh", sec/3600)
	case sec%60 == 0:
		return fmt.Sprintf("%dm", sec/60)
	}
	return fmt.Sprintf("%ds", sec)
}

// ---------- bars ----------

// Bars is a parsed bar file.
type Bars struct {
	Bars        []series.Candle
	BaseSeconds int64 // the file's own timeframe: the most common gap between bars
	Skipped     int   // rows without usable prices
}

// ParseBars reads bars from CSV text. It fails with the row number and what to change when
// a row can't be read.
func ParseBars(text string) (*Bars, error) {
	return parseBars(stringLines(text), min(strings.Count(text, "\n"), len(text)/minLine)+1)
}

// minLine is about the fewest bytes in a bar's line: a time and a price. A file with shorter lines has
// empty ones, and no room is reserved for those.
const minLine = 12

// parseBars reads bars line by line. rowsHint is about how many rows there are, so a big
// file's bars are allocated once instead of being regrown.
func parseBars(lines lineSource, rowsHint int) (*Bars, error) {
	rr, header, err := openRows(lines)
	if err != nil {
		return nil, err
	}
	c := columns(header)
	start := 1
	if c.time < 0 || c.close < 0 {
		if _, ok := ParseTime(header[0], ""); ok && len(header) >= 5 {
			c = cols{time: 0, timeOfDay: -1, open: 1, high: 2, low: 3, close: 4, volume: -1, position: -1, symbol: -1}
			if len(header) > 5 {
				c.volume = 5
			}
			start = 0
		} else {
			return nil, bad(400, "Couldn't find the time and close columns. Name them time, open, high, low, close and volume in the first row.")
		}
	}
	var symbols []string
	seen := map[string]bool{}
	bars := make([]series.Candle, 0, max(rowsHint, 0))
	skipped := 0
	row := func(r int, row []string) error {
		t, ok := rowTime(row, c)
		if !ok {
			return timeErr(r, row, c)
		}
		cl := cellNumber(row, c.close)
		op := cl
		if c.open >= 0 {
			op = cellNumber(row, c.open)
		}
		hi := math.Max(op, cl)
		if c.high >= 0 {
			hi = cellNumber(row, c.high)
		}
		lo := math.Min(op, cl)
		if c.low >= 0 {
			lo = cellNumber(row, c.low)
		}
		if closeCell, present := cell(row, c.close); !finite(op, hi, lo, cl) || (present && closeCell == "") {
			skipped++
			return nil
		}
		if c.symbol >= 0 {
			if s, ok := cell(row, c.symbol); ok && s != "" && !seen[s] {
				s = strings.Clone(s)
				seen[s] = true
				symbols = append(symbols, s)
			}
		}
		vol := 0.0
		if c.volume >= 0 {
			if v := cellNumber(row, c.volume); !math.IsNaN(v) {
				vol = noNegZero(v) // Number(x) || 0
			}
		}
		bars = append(bars, series.Candle{
			Time:   t,
			Open:   noNegZero(op),
			High:   noNegZero(math.Max(hi, math.Max(op, cl))),
			Low:    noNegZero(math.Min(lo, math.Min(op, cl))),
			Close:  noNegZero(cl),
			Volume: vol,
		})
		return nil
	}
	if start == 0 {
		if err := row(0, header); err != nil {
			return nil, err
		}
	}
	for r := 1; ; r++ {
		cells, ok := rr.next()
		if !ok {
			break
		}
		if err := row(r, cells); err != nil {
			return nil, err
		}
	}
	if len(symbols) > 1 {
		shown := symbols
		if len(shown) > 3 {
			shown = shown[:3]
		}
		return nil, bad(400, "The file has %d symbols (%s...). Import one symbol per file.", len(symbols), strings.Join(shown, ", "))
	}
	sort.SliceStable(bars, func(i, j int) bool { return bars[i].Time < bars[j].Time })
	out := bars[:0]
	for _, b := range bars {
		if len(out) > 0 && b.Time == out[len(out)-1].Time {
			out[len(out)-1] = b
		} else {
			out = append(out, b)
		}
	}
	if len(out) < 10 {
		return nil, bad(400, "Only %d usable bars in the file. It needs at least 10.", len(out))
	}
	gaps := map[int64]int{}
	for i := 1; i < min(len(out), 5000); i++ {
		gaps[out[i].Time-out[i-1].Time]++
	}
	var base int64
	most := 0
	for g, n := range gaps {
		if n > most || n == most && g < base {
			base, most = g, n
		}
	}
	return &Bars{Bars: out, BaseSeconds: base, Skipped: skipped}, nil
}

func finite(xs ...float64) bool {
	for _, x := range xs {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return false
		}
	}
	return true
}

// ---------- signals ----------

var positionWords = map[string]float64{
	"long": 1, "buy": 1, "short": -1, "sell": -1, "flat": 0, "none": 0, "exit": 0, "close": 0,
}

// Change is a position change: from Time on, the position is Pos (+1 long, 0 flat, -1 short).
type Change struct {
	Time int64
	Pos  float64
}

// Signal is a parsed position signal: the rows read and the changes kept.
type Signal struct {
	Rows    int
	Changes []Change
	From    int64
	To      int64
}

// ParseSignals reads time and position per row and keeps only the changes (the position
// holds until the next one).
func ParseSignals(text string) (*Signal, error) {
	rr, header, err := openRows(stringLines(text))
	if err != nil {
		return nil, err
	}
	c := columns(header)
	start := 1
	if c.time < 0 || c.position < 0 {
		if _, ok := ParseTime(header[0], ""); ok && len(header) >= 2 {
			c = cols{time: 0, timeOfDay: -1, position: len(header) - 1, open: -1, high: -1, low: -1, close: -1, volume: -1, symbol: -1}
			start = 0
		} else {
			return nil, bad(400, "Couldn't find the time and position columns. Name them time and position in the first row.")
		}
	}
	var pts []Change
	row := func(r int, row []string) error {
		t, ok := rowTime(row, c)
		if !ok {
			return timeErr(r, row, c)
		}
		v, _ := cell(row, c.position) // a missing cell reads as "" (flat)
		v = strings.ToLower(jsTrim(v))
		pos, word := positionWords[v]
		if !word {
			pos = jsNumber(v)
		}
		if math.IsNaN(pos) || math.IsInf(pos, 0) || pos < -1 || pos > 1 {
			return bad(400, "Row %d: the position \"%s\" isn't one of 1 (long), 0 (flat) or -1 (short).", r+1, slice16(cellString(row, c.position), 20))
		}
		pts = append(pts, Change{t, noNegZero(pos)})
		return nil
	}
	if start == 0 {
		if err := row(0, header); err != nil {
			return nil, err
		}
	}
	for r := 1; ; r++ {
		cells, ok := rr.next()
		if !ok {
			break
		}
		if err := row(r, cells); err != nil {
			return nil, err
		}
	}
	sort.SliceStable(pts, func(i, j int) bool { return pts[i].Time < pts[j].Time })
	var changes []Change
	for _, p := range pts {
		if len(changes) == 0 || changes[len(changes)-1].Pos != p.Pos {
			changes = append(changes, p)
		}
	}
	if len(pts) == 0 {
		return nil, bad(400, "The file has no rows")
	}
	return &Signal{Rows: len(pts), Changes: changes, From: pts[0].Time, To: pts[len(pts)-1].Time}, nil
}
