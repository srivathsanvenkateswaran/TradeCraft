package marketinfo

import (
	"math"
	"time"
)

// DateParse is JavaScript's Date.parse(s) as V8 does it: ES5 ISO strings, then V8's legacy
// parser for the rest ("Sun, 06 Dec 2026 10:40:00 +0000", "Dec 6, 2026", "12/6/2026 3:00 PM").
// It returns milliseconds since the epoch, or NaN. Dates without a zone are local time.
func DateParse(s string) float64 {
	var units []uint16
	for _, r := range s {
		if r > 0xFFFF {
			units = append(units, 0xD800, 0xDC00) // only ever read as "a letter or above"
		} else {
			units = append(units, uint16(r))
		}
	}
	out, ok := parseDate(units)
	if !ok {
		return math.NaN()
	}
	day := makeDay(out[0], out[1], out[2])
	t := day*864e5 + (out[3]*36e5 + out[4]*6e4 + out[5]*1e3 + out[6])
	if math.IsNaN(t) {
		return t
	}
	if math.IsNaN(out[7]) { // local time
		const maxBeforeUTC = 8.64e15 + 864e6
		if t < -maxBeforeUTC || t > maxBeforeUTC {
			return math.NaN()
		}
		t = localToUTC(t)
	} else {
		t -= out[7] * 1000
	}
	if math.Abs(t) > 8.64e15 {
		return math.NaN()
	}
	return t + 0
}

// makeDay is the spec's MakeDay(year, month, date): days since the epoch.
func makeDay(year, month, date float64) float64 {
	if math.Abs(year) > 1e6 || math.Abs(month) > 1e7 {
		return math.NaN()
	}
	y := int64(year) + int64(math.Floor(month/12))
	m := int64(month) - int64(math.Floor(month/12))*12
	return float64(daysFromCivil(y, m+1, 1)) + date - 1
}

// daysFromCivil is the number of days from 1970-01-01 to y-m-d (proleptic Gregorian).
func daysFromCivil(y, m, d int64) int64 {
	if m <= 2 {
		y--
	}
	era := y
	if era < 0 {
		era -= 399
	}
	era /= 400
	yoe := y - era*400
	mp := (m + 9) % 12
	doy := (153*mp+2)/5 + d - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}

// localToUTC reads ms-since-epoch t as a local wall-clock time and returns the UTC instant.
func localToUTC(t float64) float64 {
	ms := int64(t)
	days := ms / 864e5
	rem := ms % 864e5
	if rem < 0 {
		rem += 864e5
		days--
	}
	wall := time.Unix(days*86400, 0).UTC()
	local := time.Date(wall.Year(), wall.Month(), wall.Day(), 0, 0, 0, int(rem)*1e6, time.Local)
	return float64(local.UnixMilli())
}

// ---------- V8's DateParser ----------

const none = math.MinInt32

type tokKind int

const (
	tInvalid tokKind = iota
	tUnknown
	tNumber
	tSymbol
	tWhiteSpace
	tKeyword
	tEnd
)

type kwType int

const (
	kwInvalid kwType = iota
	kwMonth
	kwAMPM
	kwZone
	kwTimeSep
)

type dateToken struct {
	kind   tokKind
	value  int // number value, symbol char, keyword value
	length int
	kw     kwType
}

func (t dateToken) isNumber() bool              { return t.kind == tNumber }
func (t dateToken) isFixedNumber(n int) bool    { return t.kind == tNumber && t.length == n }
func (t dateToken) isSymbol(c byte) bool        { return t.kind == tSymbol && t.value == int(c) }
func (t dateToken) isSign() bool                { return t.isSymbol('+') || t.isSymbol('-') }
func (t dateToken) isKeywordType(k kwType) bool { return t.kind == tKeyword && t.kw == k }
func (t dateToken) isKeywordZ() bool {
	return t.kind == tKeyword && t.kw == kwZone && t.length == 1 && t.value == 0
}
func (t dateToken) sign() int {
	if t.value == '-' {
		return -1
	}
	return 1
}

var keywords = []struct {
	prefix string
	kw     kwType
	value  int
}{
	{"jan", kwMonth, 1}, {"feb", kwMonth, 2}, {"mar", kwMonth, 3}, {"apr", kwMonth, 4},
	{"may", kwMonth, 5}, {"jun", kwMonth, 6}, {"jul", kwMonth, 7}, {"aug", kwMonth, 8},
	{"sep", kwMonth, 9}, {"oct", kwMonth, 10}, {"nov", kwMonth, 11}, {"dec", kwMonth, 12},
	{"am\x00", kwAMPM, 0}, {"pm\x00", kwAMPM, 12},
	{"ut\x00", kwZone, 0}, {"utc", kwZone, 0}, {"z\x00\x00", kwZone, 0}, {"gmt", kwZone, 0},
	{"cdt", kwZone, -5}, {"cst", kwZone, -6}, {"edt", kwZone, -4}, {"est", kwZone, -5},
	{"mdt", kwZone, -6}, {"mst", kwZone, -7}, {"pdt", kwZone, -7}, {"pst", kwZone, -8},
	{"t\x00\x00", kwTimeSep, 0},
}

func jsSpaceUnit(c uint16) bool { return jsSpace(rune(c)) }

type dateScanner struct {
	s    []uint16
	pos  int
	next dateToken
}

func newDateScanner(s []uint16) *dateScanner {
	sc := &dateScanner{s: s}
	sc.next = sc.scan()
	return sc
}

func (sc *dateScanner) ch() uint16 {
	if sc.pos < len(sc.s) {
		return sc.s[sc.pos]
	}
	return 0
}

func (sc *dateScanner) Peek() dateToken { return sc.next }

func (sc *dateScanner) Next() dateToken {
	t := sc.next
	sc.next = sc.scan()
	return t
}

func (sc *dateScanner) SkipSymbol(c byte) bool {
	if sc.next.isSymbol(c) {
		sc.Next()
		return true
	}
	return false
}

func (sc *dateScanner) scan() dateToken {
	start := sc.pos
	if sc.pos >= len(sc.s) {
		return dateToken{kind: tEnd}
	}
	c := sc.ch()
	if c >= '0' && c <= '9' {
		n, i := 0, 0
		for sc.pos < len(sc.s) && sc.ch() == '0' {
			sc.pos++
		}
		for sc.pos < len(sc.s) && sc.ch() >= '0' && sc.ch() <= '9' {
			if i < 9 {
				n = n*10 + int(sc.ch()-'0')
			}
			i++
			sc.pos++
		}
		return dateToken{kind: tNumber, value: n, length: sc.pos - start}
	}
	switch c {
	case ':', '-', '+', '.', ')':
		sc.pos++
		return dateToken{kind: tSymbol, value: int(c)}
	}
	if c >= 'A' && !jsSpaceUnit(c) {
		var buf [3]uint16
		n := 0
		for sc.pos < len(sc.s) && sc.ch() >= 'A' && !jsSpaceUnit(sc.ch()) {
			if n < 3 {
				buf[n] = sc.ch() | 0x20
			}
			n++
			sc.pos++
		}
		for _, k := range keywords {
			if uint16(k.prefix[0]) == buf[0] && uint16(k.prefix[1]) == buf[1] && uint16(k.prefix[2]) == buf[2] &&
				(n <= 3 || k.kw == kwMonth) {
				return dateToken{kind: tKeyword, kw: k.kw, value: k.value, length: n}
			}
		}
		return dateToken{kind: tKeyword, kw: kwInvalid, length: n}
	}
	if jsSpaceUnit(c) {
		for sc.pos < len(sc.s) && jsSpaceUnit(sc.ch()) {
			sc.pos++
		}
		return dateToken{kind: tWhiteSpace, length: sc.pos - start}
	}
	if c == '(' {
		balance := 0
		for {
			switch sc.ch() {
			case ')':
				balance--
			case '(':
				balance++
			}
			sc.pos++
			if balance <= 0 || sc.ch() == 0 {
				break
			}
		}
		return dateToken{kind: tUnknown}
	}
	sc.pos++
	return dateToken{kind: tUnknown}
}

type dayComposer struct {
	comp       [3]int
	index      int
	namedMonth int
	iso        bool
}

func (d *dayComposer) add(n int) bool {
	if d.index == 3 {
		return false
	}
	d.comp[d.index] = n
	d.index++
	return true
}

func between(x, lo, hi int) bool { return x >= lo && x <= hi }
func isMonth(x int) bool         { return between(x, 1, 12) }
func isDay(x int) bool           { return between(x, 1, 31) }
func isHour(x int) bool          { return between(x, 0, 23) }
func isMinute(x int) bool        { return between(x, 0, 59) }
func isHour12(x int) bool        { return between(x, 0, 12) }
func isMillisecond(x int) bool   { return between(x, 0, 999) }

func (d *dayComposer) write(out *[8]float64) bool {
	if d.index < 1 {
		return false
	}
	for d.index < 3 {
		d.comp[d.index] = 1
		d.index++
	}
	year, month, day := 0, none, none
	if d.namedMonth == none {
		if d.iso || (d.index == 3 && !isDay(d.comp[0])) {
			year, month, day = d.comp[0], d.comp[1], d.comp[2]
		} else {
			month, day = d.comp[0], d.comp[1]
			if d.index == 3 {
				year = d.comp[2]
			}
		}
	} else {
		month = d.namedMonth
		if d.index == 1 {
			day = d.comp[0]
		} else if !isDay(d.comp[0]) {
			year, day = d.comp[0], d.comp[1]
		} else {
			day, year = d.comp[0], d.comp[1]
		}
	}
	if !d.iso {
		if between(year, 0, 49) {
			year += 2000
		} else if between(year, 50, 99) {
			year += 1900
		}
	}
	if year < -(1<<30) || year > 1<<30-1 || !isMonth(month) || !isDay(day) {
		return false
	}
	out[0], out[1], out[2] = float64(year), float64(month-1), float64(day)
	return true
}

type timeComposer struct {
	comp       [4]int
	index      int
	hourOffset int
}

func (t *timeComposer) isEmpty() bool { return t.index == 0 }
func (t *timeComposer) isExpecting(n int) bool {
	return (t.index == 1 && isMinute(n)) || (t.index == 2 && isMinute(n)) || (t.index == 3 && isMillisecond(n))
}
func (t *timeComposer) add(n int) bool {
	if t.index < 4 {
		t.comp[t.index] = n
		t.index++
		return true
	}
	return false
}
func (t *timeComposer) addFinal(n int) bool {
	if !t.add(n) {
		return false
	}
	for t.index < 4 {
		t.comp[t.index] = 0
		t.index++
	}
	return true
}

func (t *timeComposer) write(out *[8]float64) bool {
	for t.index < 4 {
		t.comp[t.index] = 0
		t.index++
	}
	hour, minute, second, ms := t.comp[0], t.comp[1], t.comp[2], t.comp[3]
	if t.hourOffset != none {
		if !isHour12(hour) {
			return false
		}
		hour %= 12
		hour += t.hourOffset
	}
	if !isHour(hour) || !isMinute(minute) || !isMinute(second) || !isMillisecond(ms) {
		if hour != 24 || minute != 0 || second != 0 || ms != 0 {
			return false
		}
	}
	out[3], out[4], out[5], out[6] = float64(hour), float64(minute), float64(second), float64(ms)
	return true
}

type tzComposer struct{ sign, hour, minute int }

func (z *tzComposer) set(offsetHours int) {
	z.sign = 1
	if offsetHours < 0 {
		z.sign = -1
	}
	z.hour = offsetHours * z.sign
	z.minute = 0
}
func (z *tzComposer) setSign(s int) {
	z.sign = 1
	if s < 0 {
		z.sign = -1
	}
}
func (z *tzComposer) isExpecting(n int) bool {
	return z.hour != none && z.minute == none && isMinute(n)
}
func (z *tzComposer) isUTC() bool   { return z.hour == 0 && z.minute == 0 }
func (z *tzComposer) isEmpty() bool { return z.hour == none }

func (z *tzComposer) write(out *[8]float64) bool {
	if z.sign != none {
		if z.hour == none {
			z.hour = 0
		}
		if z.minute == none {
			z.minute = 0
		}
		total := uint32(z.hour)*3600 + uint32(z.minute)*60 // unsigned 32-bit, as in V8
		if total > 1<<30-1 {
			return false
		}
		secs := float64(total)
		if z.sign < 0 {
			secs = -secs
		}
		out[7] = secs
	} else {
		out[7] = math.NaN()
	}
	return true
}

func readMilliseconds(t dateToken) int {
	n, length := t.value, t.length
	switch {
	case length == 1:
		n *= 100
	case length == 2:
		n *= 10
	case length > 3:
		if length > 9 {
			length = 9
		}
		factor := 1
		for length > 3 {
			factor *= 10
			length--
		}
		n /= factor
	}
	return n
}

// parseES5 reads as much of an ES5 date-time string as it can. It returns the first token it
// didn't handle (tEnd when the whole string was ES5) or a tInvalid token.
func parseES5(sc *dateScanner, day *dayComposer, tm *timeComposer, tz *tzComposer) dateToken {
	if sc.Peek().isSign() {
		signTok := sc.Next()
		if !sc.Peek().isFixedNumber(6) {
			return signTok
		}
		year := sc.Next().value
		if signTok.sign() < 0 && year == 0 {
			return signTok
		}
		day.add(signTok.sign() * year)
	} else if sc.Peek().isFixedNumber(4) {
		day.add(sc.Next().value)
	} else {
		return sc.Next()
	}
	if sc.SkipSymbol('-') {
		if !sc.Peek().isFixedNumber(2) || !isMonth(sc.Peek().value) {
			return sc.Next()
		}
		day.add(sc.Next().value)
		if sc.SkipSymbol('-') {
			if !sc.Peek().isFixedNumber(2) || !isDay(sc.Peek().value) {
				return sc.Next()
			}
			day.add(sc.Next().value)
		}
	}
	if !sc.Peek().isKeywordType(kwTimeSep) {
		if sc.Peek().kind != tEnd {
			return sc.Next()
		}
	} else {
		sc.Next()
		if !sc.Peek().isFixedNumber(2) || !between(sc.Peek().value, 0, 24) {
			return dateToken{kind: tInvalid}
		}
		hourIs24 := sc.Peek().value == 24
		tm.add(sc.Next().value)
		if !sc.SkipSymbol(':') {
			return dateToken{kind: tInvalid}
		}
		if !sc.Peek().isFixedNumber(2) || !isMinute(sc.Peek().value) || (hourIs24 && sc.Peek().value > 0) {
			return dateToken{kind: tInvalid}
		}
		tm.add(sc.Next().value)
		if sc.SkipSymbol(':') {
			if !sc.Peek().isFixedNumber(2) || !isMinute(sc.Peek().value) || (hourIs24 && sc.Peek().value > 0) {
				return dateToken{kind: tInvalid}
			}
			tm.add(sc.Next().value)
			if sc.SkipSymbol('.') {
				if !sc.Peek().isNumber() || (hourIs24 && sc.Peek().value > 0) {
					return dateToken{kind: tInvalid}
				}
				tm.add(readMilliseconds(sc.Next()))
			}
		}
		if sc.Peek().isKeywordZ() {
			sc.Next()
			tz.set(0)
		} else if sc.Peek().isSign() {
			tz.setSign(sc.Next().sign())
			if sc.Peek().isFixedNumber(4) {
				hm := sc.Next().value
				h, m := hm/100, hm%100
				if !isHour(h) || !isMinute(m) {
					return dateToken{kind: tInvalid}
				}
				tz.hour, tz.minute = h, m
			} else {
				if !sc.Peek().isFixedNumber(2) || !isHour(sc.Peek().value) {
					return dateToken{kind: tInvalid}
				}
				tz.hour = sc.Next().value
				if !sc.SkipSymbol(':') {
					return dateToken{kind: tInvalid}
				}
				if !sc.Peek().isFixedNumber(2) || !isMinute(sc.Peek().value) {
					return dateToken{kind: tInvalid}
				}
				tz.minute = sc.Next().value
			}
		}
		if sc.Peek().kind != tEnd {
			return dateToken{kind: tInvalid}
		}
	}
	// Date-only forms without a zone are UTC; date-time forms are local.
	if tz.isEmpty() && tm.isEmpty() {
		tz.set(0)
	}
	day.iso = true
	return dateToken{kind: tEnd}
}

// parseDate fills year, month (0-based), day, hour, minute, second, ms and the UTC offset in
// seconds (NaN: local time).
func parseDate(s []uint16) ([8]float64, bool) {
	var out [8]float64
	sc := newDateScanner(s)
	day := &dayComposer{namedMonth: none}
	tm := &timeComposer{hourOffset: none}
	tz := &tzComposer{sign: none, hour: none, minute: none}

	tok := parseES5(sc, day, tm, tz)
	if tok.kind == tInvalid {
		return out, false
	}
	hasReadNumber := day.index > 0
	for ; tok.kind != tEnd; tok = sc.Next() {
		switch {
		case tok.isNumber():
			hasReadNumber = true
			n := tok.value
			if sc.SkipSymbol(':') {
				if sc.SkipSymbol(':') {
					if !tm.isEmpty() {
						return out, false
					}
					tm.add(n)
					tm.add(0)
				} else {
					if !tm.add(n) {
						return out, false
					}
					if sc.Peek().isSymbol('.') {
						sc.Next()
					}
				}
			} else if sc.SkipSymbol('.') && tm.isExpecting(n) { // the '.' is used up either way, as in V8
				tm.add(n)
				if !sc.Peek().isNumber() {
					return out, false
				}
				ms := readMilliseconds(sc.Next())
				if ms < 0 {
					return out, false
				}
				tm.addFinal(ms)
			} else if tz.isExpecting(n) {
				tz.minute = n
			} else if tm.isExpecting(n) {
				tm.addFinal(n)
				p := sc.Peek()
				if p.kind != tEnd && p.kind != tWhiteSpace && !p.isKeywordZ() && !p.isSign() {
					return out, false
				}
			} else {
				if !day.add(n) {
					return out, false
				}
				sc.SkipSymbol('-')
			}
		case tok.kind == tKeyword:
			switch {
			case tok.kw == kwAMPM && !tm.isEmpty():
				tm.hourOffset = tok.value
			case tok.kw == kwMonth:
				day.namedMonth = tok.value
				sc.SkipSymbol('-')
			case tok.kw == kwZone && hasReadNumber:
				tz.set(tok.value)
			default:
				if hasReadNumber {
					return out, false
				}
				if sc.Peek().isNumber() {
					return out, false
				}
			}
		case tok.isSign() && (tz.isUTC() || !tm.isEmpty()):
			tz.setSign(tok.sign())
			n, length := 0, 0
			if sc.Peek().isNumber() {
				nt := sc.Next()
				n, length = nt.value, nt.length
			}
			hasReadNumber = true
			switch {
			case sc.Peek().isSymbol(':'):
				tz.hour, tz.minute = n, none
			case length == 1 || length == 2:
				tz.hour, tz.minute = n, 0
			case length == 3 || length == 4:
				tz.hour, tz.minute = n/100, n%100
			default:
				return out, false
			}
		case (tok.isSign() || tok.isSymbol(')')) && hasReadNumber:
			return out, false
		}
	}
	ok := day.write(&out) && tm.write(&out) && tz.write(&out)
	return out, ok
}
