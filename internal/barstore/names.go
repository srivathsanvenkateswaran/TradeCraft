package barstore

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// Key names one series of bars: who sent them, for what, and how long each is. A stand-in's bars are kept
// under the stand-in's source and its own symbol.
type Key struct{ Source, Symbol, Interval string } // Interval: "1s", "1m", "1h", "1D"

// seconds is the length of a stored interval; every other interval is built from these or left to its source.
var seconds = map[string]int64{"1s": 1, "1m": 60, "1h": 3600, "1D": 86400}

// place is a Key's place in the store.
type place struct {
	dir string // below the store's folder
	id  [16]byte
	sec int64
	// apart is the least time between two bars' opens: the interval, but 22 hours for days, whose open
	// moves with the exchange's summer time.
	apart int64
}

func (k Key) place() (place, error) {
	sec, ok := seconds[k.Interval]
	switch {
	case !ok:
		return place{}, fmt.Errorf("the bar store keeps 1s, 1m, 1h and 1D bars, not %q", k.Interval)
	case k.Source == "" || k.Symbol == "":
		return place{}, errors.New("the bar store needs a source and a symbol")
	}
	p := place{dir: filepath.Join(sourceDir(k.Source), symbolDir(k.Symbol), k.Interval), sec: sec, apart: sec}
	if sec == 86400 {
		p.apart = 22 * 3600
	}
	// Lengths keep ("a", "bc") and ("ab", "c") apart.
	sum := sha256.Sum256(fmt.Appendf(nil, "%d:%s%d:%s%s", len(k.Source), k.Source, len(k.Symbol), k.Symbol, k.Interval))
	copy(p.id[:], sum[:])
	return p, nil
}

func sourceDir(source string) string { return safeName(source, 'a') }
func symbolDir(symbol string) string { return safeName(symbol, 'A') }

// longestName is how long a folder's name may get before a hash stands for its end. Disks allow 255 bytes.
const longestName = 100

// safeName is s as a file name on every system. Digits, '-', '_', inner dots and the letters of one case stay
// (first is 'a' or 'A', the case's first letter: sources are written small, symbols in capitals), and every
// other byte is %XX. Names that differ only in case are therefore never both made. Windows' device names get
// their first letter escaped. A long name ends in "~" and a hash of s, and "~" is in no other name.
func safeName(s string, first byte) string {
	const hexDigits = "0123456789ABCDEF"
	device := isDevice(s)
	var b strings.Builder
	for i := range len(s) {
		c := s[i]
		keep := c >= first && c < first+26 || c >= '0' && c <= '9' || c == '-' || c == '_' ||
			c == '.' && i > 0 && i < len(s)-1
		if keep && !(device && i == 0) {
			b.WriteByte(c)
		} else {
			b.Write([]byte{'%', hexDigits[c>>4], hexDigits[c&15]})
		}
	}
	if b.Len() <= longestName {
		return b.String()
	}
	sum := sha256.Sum256([]byte(s))
	return b.String()[:longestName-33] + "~" + strings.ToUpper(hex.EncodeToString(sum[:16]))
}

// isDevice is whether Windows takes s for a device, which it does with any ending too ("CON.X").
func isDevice(s string) bool {
	base, _, _ := strings.Cut(strings.ToUpper(s), ".")
	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	return len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '0' && base[3] <= '9'
}

// month is a calendar month in UTC, counted from year 0.
type month int32

func monthOf(t int64) month {
	y, m, _ := time.Unix(t, 0).UTC().Date()
	return month(y*12 + int(m) - 1)
}

// start is the month's first second, and the end of the one before.
func (m month) start() int64 {
	return time.Date(int(m)/12, time.Month(int(m)%12+1), 1, 0, 0, 0, 0, time.UTC).Unix()
}

func (m month) String() string { return fmt.Sprintf("%04d-%02d", int(m)/12, int(m)%12+1) }

// The endings of a month's files. Both can be there: the raw one then has what was written since the other was.
const (
	rawExt = ".bin"
	gzExt  = ".bin.gz"
)

// parseFile is the month and the ending of a file that the store made.
func parseFile(name string) (m month, ext string, ok bool) {
	stem, ext, _ := strings.Cut(name, ".")
	ext = "." + ext
	t, err := time.Parse("2006-01", stem)
	if err != nil || len(stem) != 7 {
		return 0, "", false
	}
	return monthOf(t.Unix()), ext, true
}
