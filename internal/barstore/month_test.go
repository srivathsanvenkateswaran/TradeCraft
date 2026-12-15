package barstore

import (
	"bytes"
	"compress/gzip"
	"errors"
	"hash/crc32"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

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
	if err := keep(s, btc, bars[:4999], series.Freshness{}); err != nil {
		t.Fatal(err)
	}
	name := monthFile(s, btc, "2026-12.bin")
	b := readFile(t, name)
	// A header and the heads of two blocks (4,096 bars and the rest), then a head a write.
	if want := (3 + 4999) * 48; len(b) != want {
		t.Fatalf("%d bytes, want %d", len(b), want)
	}
	if err := keep(s, btc, bars[4999:], series.Freshness{}); err != nil {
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

// The compressed file is a raw one in gzip, for whoever wants to look: unzipped it takes the .bin's place.
func TestACompressedMonthIsARawOne(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	bars := walk(at("2026-11-01 00:00"), 720, 3600, 1)
	k := Key{"binance", "BINANCE:BTCUSDT", "1h"}
	put(t, s, k, bars)
	gz := monthFile(s, k, "2026-11.bin.gz")
	z, err := gzip.NewReader(bytes.NewReader(readFile(t, gz)))
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(z)
	if err != nil || len(b) != 48*(3+720) { // a header, a head, the freshness
		t.Fatal(len(b), err)
	}
	os.Remove(gz)
	if err := os.WriteFile(monthFile(s, k, "2026-11.bin"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	check(t, s, k, bars[0].Time, at("2026-12-01 00:00"), bars)
	if s.Freshness(k, bars[0].Time, at("2026-12-01 00:00")) != live {
		t.Error("the freshness is gone")
	}
	put(t, s, k, bars[:9])
	check(t, s, k, bars[0].Time, at("2026-12-01 00:00"), bars)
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

// A bit that a disk lost costs the block it is in, and never shows another number. In a block's head it costs
// the file's earlier bars too: nothing says which of them the block was to replace.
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
		if i < len(b)-2*size+48 {
			check(t, s, btc, bars[0].Time, bars[0].Time+540, bars[6:], [2]int64{bars[0].Time, bars[6].Time})
		} else {
			check(t, s, btc, bars[0].Time, bars[0].Time+540, slices.Concat(bars[:3], bars[6:]), [2]int64{bars[3].Time, bars[6].Time})
		}
	}
}

// The bars that a block replaced don't come back when it is damaged, in the .bin nor from under it in the
// .bin.gz, and not through the next compression either.
func TestDamageDoesNotShowOlderBars(t *testing.T) {
	for _, zipped := range []bool{false, true} {
		for at48 := range 2 { // the head, and the bars
			s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
			s.disk = newTestDisk(t)
			nov, dec := at("2026-11-01 00:00"), at("2026-12-01 00:00")
			k := Key{"binance", "BINANCE:BTCUSDT", "1h"}
			older := walk(nov, 720, 3600, 1)
			if zipped {
				put(t, s, k, older)
			} else {
				put(t, s, k, older[:700])
			}
			put(t, s, k, walk(nov+36000, 10, 3600, 2))
			name := monthFile(s, k, "2026-11.bin")
			b := readFile(t, name)
			put(t, s, k, walk(nov+360000, 10, 3600, 3))
			after := readFile(t, name)
			after[len(b)-10*48-20+at48*100] ^= 1
			os.WriteFile(name, after, 0o600)
			for i := range 3 {
				found, err := s.Read(k, nov, dec)
				if err != nil {
					t.Fatal(err)
				}
				for _, c := range found.Bars {
					if c.Time >= nov+36000 && c.Time < nov+72000 {
						t.Fatalf("zipped %v, head %v: the bar at %d came back", zipped, at48 == 0, c.Time)
					}
				}
				if !slices.ContainsFunc(found.Holes, func(h [2]int64) bool { return h[0] <= nov+36000 && h[1] >= nov+72000 }) {
					t.Fatalf("holes %v", found.Holes)
				}
				if i == 0 {
					put(t, s, k, walk(nov+400000/3600*3600, 1, 3600, 4))
				} else if err := s.Evict(); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

// What a later version wrote is neither shown nor changed, and no error: the symbol's chart asks its source.
func TestALaterVersionsFileIsLeftAlone(t *testing.T) {
	k := Key{"binance", "BINANCE:BTCUSDT", "1h"}
	p, _ := k.place()
	nov, dec := at("2026-11-01 00:00"), at("2026-12-01 00:00")
	raw := header(p, p.partOf(nov), 0)
	raw[8]++
	le.PutUint32(raw[44:], crc32.Checksum(raw[:44], castagnoli))
	raw = append(raw, "something else from here"...)
	var gz bytes.Buffer
	z := gzip.NewWriter(&gz)
	z.Write(raw)
	z.Close()
	for ext, b := range map[string][]byte{rawExt: raw, gzExt: gz.Bytes()} {
		s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
		bars := walk(nov, 34*24, 3600, 1)
		put(t, s, k, bars)
		name := monthFile(s, k, "2026-11"+ext)
		os.Remove(monthFile(s, k, "2026-11.bin.gz"))
		if err := os.WriteFile(name, b, 0o600); err != nil {
			t.Fatal(err)
		}
		s, _ = openAt(t, s.dir, 0, "2026-12-15 12:00")
		for range 2 {
			check(t, s, k, nov, bars[len(bars)-1].Time+1, bars[720:], [2]int64{nov, dec})
			put(t, s, k, bars[700:])
			put(t, s, k, bars[:720])
			if err := s.Evict(); err != nil {
				t.Fatal(err)
			}
		}
		if got := files(t, filepath.Dir(name)); len(got) != 2 || !bytes.Equal(readFile(t, name), b) {
			t.Errorf("%s: the files are %v", ext, got)
		}
		sizeIsRight(t, s)
	}
}

// A damaged version number is damage, and not a later version: the time is a hole that is filled.
func TestADamagedVersionIsNoLaterOne(t *testing.T) {
	bars := walk(at("2026-12-01 00:00"), 9, 3600, 1)
	for bit := range 16 {
		s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
		s.disk = newTestDisk(t)
		put(t, s, hour, bars)
		name := monthFile(s, hour, "2026-12.bin")
		b := readFile(t, name)
		b[8+bit/8] ^= 1 << (bit % 8)
		st, err := os.Stat(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, b, 0o600); err != nil {
			t.Fatal(err)
		}
		// A disk that loses a bit doesn't tell the file's time, and Windows' clock can stand still between two
		// writes: the size and the time are those that the store knows.
		if err := os.Chtimes(name, st.ModTime(), st.ModTime()); err != nil {
			t.Fatal(err)
		}
		check(t, s, hour, bars[0].Time, bars[8].Time+3600, nil, [2]int64{bars[0].Time, bars[8].Time + 3600})
		put(t, s, hour, bars)
		if found, _ := s.Read(hour, bars[0].Time, bars[8].Time+3600); !slices.Equal(found.Bars, bars) || found.Holes != nil {
			now, err := os.Stat(name)
			t.Fatalf("bit %d: %d bars, holes %v; the file had %d bytes at %v and has %v at %v (%v), among %v", bit, len(found.Bars), found.Holes,
				st.Size(), st.ModTime(), now.Size(), now.ModTime(), err, files(t, s.dir))
		}
	}
}

// A store that runs on while its disk damages a file, without a new time on it, must not go by what it
// remembers of the file: what Keep says is stored can be read, wherever the damage is.
func TestDamageUnderARunningStore(t *testing.T) {
	bars := walk(at("2026-12-01 00:00"), 9, 3600, 1)
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	s.disk = newTestDisk(t)
	put(t, s, hour, bars[:3])
	put(t, s, hour, bars[3:6])
	name := monthFile(s, hour, "2026-12.bin")
	whole := readFile(t, name)
	for i := range whole {
		if err := s.Forget(hour.Source); err != nil {
			t.Fatal(err)
		}
		put(t, s, hour, bars[:3])
		put(t, s, hour, bars[3:6])
		st, err := os.Stat(name)
		if err != nil {
			t.Fatal(err)
		}
		b := slices.Clone(whole)
		b[i] ^= 4
		if err := errors.Join(os.WriteFile(name, b, 0o600), os.Chtimes(name, st.ModTime(), st.ModTime())); err != nil {
			t.Fatal(err)
		}
		put(t, s, hour, bars[6:])
		found, err := s.Read(hour, bars[6].Time, bars[8].Time+3600)
		if err != nil || !slices.Equal(found.Bars, bars[6:]) || found.Holes != nil {
			t.Fatalf("byte %d of %d damaged: %d of the 3 bars kept after it, holes %v, %v; files %v", i, len(b), len(found.Bars), found.Holes, err, files(t, s.dir))
		}
		put(t, s, hour, bars)
		check(t, s, hour, bars[0].Time, bars[8].Time+3600, bars)
	}
}

// The names in the stored freshness are part of the format: files that have them must stay readable.
func TestTheFreshnessKeepsItsNames(t *testing.T) {
	f := series.Freshness{Kind: "delayed", DelayMin: 15, Venue: "IEX", Source: "Alpaca", Reason: "why", Fix: "alpaca"}
	b, err := freshRows(f)
	if want := `{"kind":"delayed","delayMin":15,"venue":"IEX","source":"Alpaca","reason":"why","fix":"alpaca"}`; err != nil || strings.TrimSpace(string(b)) != want {
		t.Errorf("stored as %s, %v. Files that are there already have %s", b, err, want)
	}
}

// A small file that unpacks to gigabytes is read as far as its first block that isn't one.
func TestAFileThatUnpacksToGigabytes(t *testing.T) {
	k := Key{"binance", "BINANCE:BTCUSDT", "1h"}
	p, _ := k.place()
	nov := at("2026-11-01 00:00")
	var gz bytes.Buffer
	z, _ := gzip.NewWriterLevel(&gz, gzip.BestSpeed)
	z.Write(header(p, p.partOf(nov), 0))
	for range 2 << 10 {
		z.Write(make([]byte, 1<<20))
	}
	z.Close()
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	put(t, s, k, walk(nov, 720, 3600, 1))
	if err := os.WriteFile(monthFile(s, k, "2026-11.bin.gz"), gz.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	check(t, s, k, nov, nov+720*3600, nil, [2]int64{nov, nov + 720*3600})
	took := time.Since(start)
	runtime.ReadMemStats(&after)
	if n := after.TotalAlloc - before.TotalAlloc; n > 20<<20 || took > time.Second {
		t.Errorf("read %d MB in %v", n>>20, took)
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
			found, err := s.Read(k, from, to)
			if err != nil {
				t.Fatal(err)
			}
			got, holes := found.Bars, found.Holes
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
	nov := p.partOf(at("2026-11-01 00:00"))
	bars := walk(at("2026-10-01 00:00"), 92*24-24*17, 3600, 1) // to December 14th
	other, _ := Key{"binance", "BINANCE:ETHUSDT", "1h"}.place()
	zipped := func(b []byte) []byte {
		var out bytes.Buffer
		z := gzip.NewWriter(&out)
		z.Write(b)
		z.Close()
		return out.Bytes()
	}
	for what, b := range map[string][]byte{
		"empty": {}, "text": []byte(strings.Repeat("not bars\n", 40)),
		"another symbol's": appendBlocks(header(other, nov, 0), blockSeed(other, nov), 48, p.start(nov), p.start(nov)+60, nil, nil),
		"another month's":  header(p, nov+1, 0),
		"a zip of rubbish": zipped(bytes.Repeat([]byte("x"), 500)),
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
	if err := keep(s, k, bars[:24], live); err == nil {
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
	if err := keep(s, btc, bars[10:], live); !errors.Is(err, errFull) {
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
