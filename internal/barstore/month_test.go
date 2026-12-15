package barstore

import (
	"bytes"
	"compress/gzip"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/series"
)

func monthFile(s *Store, k Key, name string) string {
	p, err := k.place()
	if err != nil {
		panic(err)
	}
	return filepath.Join(s.dir, p.dir, name)
}

func readFile(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRecordsAre48Bytes(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	bars := walk(at("2026-12-01 00:00"), 5000, 60, 1)
	if err := s.Write(btc, bars[:4999], series.Freshness{}); err != nil {
		t.Fatal(err)
	}
	name := monthFile(s, btc, "2026-12.bin")
	b := readFile(t, name)
	// A header and the heads of two blocks (4,096 bars and the rest), then a head a write.
	if want := (3 + 4999) * 48; len(b) != want {
		t.Fatalf("%d bytes, want %d", len(b), want)
	}
	if err := s.Write(btc, bars[4999:], series.Freshness{}); err != nil {
		t.Fatal(err)
	}
	more := readFile(t, name)
	if len(more) != len(b)+96 || !bytes.Equal(more[:len(b)], b) {
		t.Error("a bar wasn't appended as a head and a record")
	}
	last, c := more[len(more)-48:], bars[4999]
	if int64(le.Uint64(last)) != c.Time || math.Float64frombits(le.Uint64(last[32:])) != c.Close || number(last[40:]) != c.Volume {
		t.Error("a record isn't its bar's time and five numbers")
	}
}

// What gzip is given has every bit of the numbers, odd ones too.
func TestPackedBarsAreTheSame(t *testing.T) {
	bars := walk(at("2026-11-01 00:00"), blockBars, 60, 1)
	bars[3].Open, bars[4].Close, bars[5].Volume = math.Copysign(0, -1), -37.63, math.SmallestNonzeroFloat64
	bars[0].Time, bars[9].High = -5364662400, math.MaxFloat64
	for _, n := range []int{0, 1, 2, 7, blockBars} {
		for packed, fn := range map[bool]func([]series.Candle, []byte){
			true:  func(cs []series.Candle, b []byte) { fromPacked(cs, b, make([]uint64, 6*len(cs))) },
			false: fromRows,
		} {
			b := appendRows([]byte("x"), bars[:n])
			if packed {
				b = appendPacked([]byte("x"), bars[:n])
			}
			got := make([]series.Candle, n)
			fn(got, b[1:])
			if len(b) != 1+48*n || !bytes.Equal(appendRows(nil, got), appendRows(nil, bars[:n])) {
				t.Errorf("%d bars, packed %v: %d bytes, or other bars", n, packed, len(b))
			}
		}
	}
}

// A .bin.gz unpacked by hand isn't taken for a .bin.
func TestTheKindsOfFileAreToldApart(t *testing.T) {
	p, _ := btc.place()
	m := monthOf(at("2026-11-01 00:00"))
	b := appendBlocks(header(p, m, true, 1), blockSeed(p, m, true), true, m.start(), m.start()+60, walk(m.start(), 1, 60, 1), nil)
	var d stored
	if err := d.read(bytes.NewReader(b), false, p, m, wholeMonth); err != errForeign {
		t.Error(err)
	}
}

// A crash in the middle of an append leaves the file short. It is cut at every byte of the last write: what
// was there before is all there, nothing of the cut one is shown, its time is a hole, and the next write goes
// on from there.
func TestAShortTailIsDropped(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	bars := walk(at("2026-12-01 00:00"), 8, 60, 1)
	put(t, s, btc, bars[:5])
	name := monthFile(s, btc, "2026-12.bin")
	whole := len(readFile(t, name))
	put(t, s, btc, bars[5:7])
	b := readFile(t, name)
	from, to := bars[0].Time, bars[0].Time+480
	for cut := whole; cut < len(b); cut++ {
		// The rest is gone, or the disk has zeros or something else in its place.
		for _, fill := range []string{"", "\x00", "\xa5", string(b[:48])} {
			c := slices.Clone(b[:cut])
			for fill != "" && len(c) < len(b) {
				c = append(c, fill...)
			}
			if fill != "" {
				c = c[:len(b)]
				if bytes.Equal(c, b) {
					continue
				}
			}
			if err := os.WriteFile(name, c, 0o600); err != nil {
				t.Fatal(err)
			}
			again, _ := openAt(t, s.dir, 0, "2026-12-15 12:00")
			check(t, again, btc, from, to, bars[:5], [2]int64{bars[5].Time, to})
			if cut%7 == 0 { // each is a wait for the disk
				again.disk = newTestDisk(t)
				put(t, again, btc, bars[5:])
				check(t, again, btc, from, to, bars)
			}
		}
	}
}

// A bit that a disk lost costs the block it is in and no other bar, and never shows another number.
func TestADamagedBlockIsAHole(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	bars := walk(at("2026-12-01 00:00"), 9, 60, 1)
	for i := range 3 {
		put(t, s, btc, bars[3*i:3*i+3])
	}
	name := monthFile(s, btc, "2026-12.bin")
	b := readFile(t, name)
	size := 4 * 48 // of the last two blocks, a head and three bars; the first has the freshness too
	for i := len(b) - 2*size; i < len(b)-size; i++ {
		c := slices.Clone(b)
		c[i] ^= 0x10
		os.WriteFile(name, c, 0o600)
		check(t, s, btc, bars[0].Time, bars[0].Time+540, slices.Concat(bars[:3], bars[6:]), [2]int64{bars[3].Time, bars[6].Time})
	}
}

// Of a compressed month cut at any byte, or with a byte changed, only bars that were written are shown, and
// what is missing is a hole.
func TestADamagedCompressedMonth(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	k := Key{"tiingo", "US:AAPL", "1h"}
	bars := walk(at("2026-11-01 00:00"), 720, 3600, 1)
	put(t, s, k, bars)
	name := monthFile(s, k, "2026-11.bin.gz")
	b := readFile(t, name)
	from, to := bars[0].Time, at("2026-12-01 00:00")
	for i := 0; i < len(b); i += 29 {
		changed := slices.Clone(b)
		changed[i] ^= 0x41
		for _, c := range [][]byte{b[:i], changed} {
			os.WriteFile(name, c, 0o600)
			got, holes, err := s.Read(k, from, to)
			if err != nil {
				t.Fatal(err)
			}
			if slices.Equal(got, bars) && holes == nil {
				continue // the byte was gzip's own (its time, its length at the end)
			}
			if len(got) != 0 || !slices.Equal(holes, [][2]int64{{from, to}}) {
				t.Fatalf("at %d: %d bars, holes %v", i, len(got), holes)
			}
		}
	}
}

func TestAMonthThatIsNotOursIsSetAside(t *testing.T) {
	k := Key{"binance", "BINANCE:BTCUSDT", "1h"}
	p, _ := k.place()
	nov := monthOf(at("2026-11-01 00:00"))
	bars := walk(at("2026-10-01 00:00"), 92*24-24*16, 3600, 1) // to December 15th
	newer := header(p, nov, false, 0)
	newer[8] = 2
	other, _ := Key{"binance", "BINANCE:ETHUSDT", "1h"}.place()
	zipped := func(b []byte) []byte {
		var out bytes.Buffer
		z := gzip.NewWriter(&out)
		z.Write(b)
		z.Close()
		return out.Bytes()
	}
	for what, b := range map[string][]byte{
		"empty": {}, "text": []byte(strings.Repeat("not bars\n", 40)), "a later version": newer,
		"another symbol's":  appendBlocks(header(other, nov, false, 0), blockSeed(other, nov, false), false, nov.start(), nov.start()+60, nil, nil),
		"another month's":   header(p, nov+1, false, 0),
		"a zip of rubbish":  zipped(bytes.Repeat([]byte("x"), 500)),
		"a later version's": zipped(newer),
	} {
		for _, ext := range []string{rawExt, gzExt} {
			t.Run(what+ext, func(t *testing.T) {
				s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
				put(t, s, k, bars)
				os.Remove(monthFile(s, k, "2026-11.bin.gz"))
				name := monthFile(s, k, "2026-11"+ext)
				if err := os.WriteFile(name, b, 0o600); err != nil {
					t.Fatal(err)
				}
				s, _ = openAt(t, s.dir, 0, "2026-12-15 12:00")
				from, dec := at("2026-11-01 00:00"), at("2026-12-01 00:00")
				i, j := 31*24, 61*24
				end := bars[len(bars)-1].Time + 1
				check(t, s, k, bars[0].Time, end, slices.Concat(bars[:i], bars[j:]), [2]int64{from, dec})
				if !bytes.Equal(readFile(t, name), b) {
					t.Fatal("reading changed the file")
				}
				put(t, s, k, bars[i:j])
				check(t, s, k, bars[0].Time, end, bars)
				kept, _ := filepath.Glob(name + badMark + "*")
				if len(kept) != 1 || !bytes.Equal(readFile(t, kept[0]), b) {
					t.Errorf("the file was kept as %v", kept)
				}
				sizeIsRight(t, s)
			})
		}
	}
}

// A folder or something the disk doesn't give in a month's place is a hole too, and doesn't stop the other
// months from being read or written.
func TestAMonthThatTheDiskDoesNotGive(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	k := Key{"binance", "BINANCE:BTCUSDT", "1h"}
	bars := walk(at("2026-11-20 00:00"), 15*24, 3600, 1)
	put(t, s, k, bars)
	if err := os.Remove(monthFile(s, k, "2026-11.bin")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(monthFile(s, k, "2026-11.bin"), 0o700); err != nil {
		t.Fatal(err)
	}
	dec := at("2026-12-01 00:00")
	end := bars[len(bars)-1].Time + 1
	check(t, s, k, bars[0].Time, end, bars[11*24:], [2]int64{bars[0].Time, dec})
	if err := s.Write(k, bars[:24], live); err == nil {
		t.Error("a folder was written to")
	}
	put(t, s, k, bars[12*24:])
	check(t, s, k, bars[0].Time, end, bars[11*24:], [2]int64{bars[0].Time, dec})
}

func TestAFailedAppendIsTakenBack(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	bars := walk(at("2026-12-01 00:00"), 20, 60, 1)
	put(t, s, btc, bars[:10])
	d := newTestDisk(t)
	s.disk = d
	d.fullAt = 100 // bytes
	if err := s.Write(btc, bars[10:], live); !errors.Is(err, errFull) {
		t.Fatal(err)
	}
	end := bars[0].Time + 1200
	check(t, s, btc, bars[0].Time, end, bars[:10], [2]int64{bars[10].Time, end})
	d.fullAt = 0
	put(t, s, btc, bars[10:])
	check(t, s, btc, bars[0].Time, end, bars)
}

// A disk can show a file's new end with what another file had there. Its blocks are whole, and not ours.
func TestAnotherFilesBlockIsNotRead(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	eth := Key{"binance", "BINANCE:ETHUSDT", "1m"}
	bars := walk(at("2026-12-01 00:00"), 10, 60, 1)
	put(t, s, btc, bars[:5])
	put(t, s, eth, walk(bars[5].Time, 5, 60, 2))
	name := monthFile(s, btc, "2026-12.bin")
	b := append(readFile(t, name), readFile(t, monthFile(s, eth, "2026-12.bin"))[48:]...)
	if err := os.WriteFile(name, b, 0o600); err != nil {
		t.Fatal(err)
	}
	end := bars[0].Time + 600
	check(t, s, btc, bars[0].Time, end, bars[:5], [2]int64{bars[5].Time, end})
}
