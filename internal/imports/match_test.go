package imports

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The hand-written time and number matchers agree with the regexes they replace.
func TestMatchersAgreeWithRegexes(t *testing.T) {
	decimalRe := regexp.MustCompile(`^[+-]?(?:Infinity|\d+\.?\d*(?:[eE][+-]?\d+)?|\.\d+(?:[eE][+-]?\d+)?)$`)
	unsignedRe := regexp.MustCompile(`^\d+(\.\d+)?$`)
	nbsp := "\xc2\xa0"
	toks := []string{"2026", "-", "/", ".", "10", "1", "4", "T", "t", " ", ":", "30", "00", "5", "Z", "z", "UTC", "utc", "+", "05", ":30", "-0400", ".123", "1791984600", "e", "E", "Infinity", nbsp, "\t", "x", "0099"}
	seed := uint32(1)
	rnd := func(n int) int {
		seed ^= seed << 13
		seed ^= seed >> 17
		seed ^= seed << 5
		return int(seed % uint32(n))
	}
	num := func(x string) int { v, _ := strconv.Atoi(x); return v }
	for i := 0; i < 200000; i++ {
		var b strings.Builder
		for j, n := 0, 1+rnd(9); j < n; j++ {
			b.WriteString(toks[rnd(len(toks))])
		}
		s := b.String()
		if got, want := isDecimal(s), decimalRe.MatchString(s); got != want {
			t.Fatalf("isDecimal(%q) = %v, regex %v", s, got, want)
		}
		if got, want := isUnsigned(s), unsignedRe.MatchString(s); got != want {
			t.Fatalf("isUnsigned(%q) = %v, regex %v", s, got, want)
		}
		m := dateRe.FindStringSubmatch(s)
		p, ok := matchDate(s)
		if ok != (m != nil) {
			t.Fatalf("matchDate(%q) = %v, regex %v", s, ok, m != nil)
		}
		if ok && (p.y != num(m[1]) || p.mo != num(m[2]) || p.d != num(m[3]) || p.hh != num(m[4]) || p.mi != num(m[5]) || p.ss != num(m[6]) || p.zone != m[7]) {
			t.Fatalf("matchDate(%q) = %+v, regex %q", s, p, m)
		}
	}
}
