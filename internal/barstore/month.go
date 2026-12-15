package barstore

import (
	"bufio"
	"cmp"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"math"
	"os"
	"slices"

	"tradecraft/internal/series"
)

// A file is a row of 48-byte records, little-endian: a header, then blocks. A block is what one answer of the
// source brought (cut at blockBars): a head, the freshness in JSON when it changed, and the bars, each its
// time and five float64s. A block answers for the whole span in its head: its bars are all there are in it,
// and they replace what an earlier block has there. So a weekend without bars is known from a hole. The head
// also has checksums of itself and of what follows it, so that a block that isn't whole is told from one that
// is. <part>.bin is appended to; <part>.bin.gz is the same in gzip, with its blocks in order of time. Where
// both answer for a time, the .bin is the newer one. Unzipped, a .bin.gz is a .bin.
//
//	header: magic[8] version:u16 record:u16 interval:u32 start:i64 key[16] bars:u32 crc:u32
//	head:   magic[4] bars:u32 from:i64 to:i64 fresh:u32 crcOfRest:u32 append:i64 zero:u32 crc:u32
//
// append is where in the file the write began that the block is of. All blocks of one were on the disk before
// the next began.
//
// What has to stay, whatever else a later version changes: the header's magic, its version and its checksum are
// where they are, and the checksum is of the 44 bytes before it. An earlier version tells by them a later one's
// file, which it leaves alone, from a damaged one, which it sets aside.
//
// A day's bar is stamped with midnight, UTC, of its trading date. The store takes what it is given, as a file
// can't say otherwise, so stamping days in another way needs another version.
//
// The freshness is series.Freshness in JSON, by the names that its fields have there ("kind", "delayMin",
// "venue", "source", "reason", "fix"). Renamed, they would be lost from every file there is, without an error.
//
// Damage is seen, and makes a hole, with one exception. When the last write to a .bin is lost (the file ends
// where it began) or its head is damaged, the file shows the state before that write, as after a crash: nothing
// in it tells the two apart.
const (
	recordLen = 48
	version   = 1
	blockBars = 4096
	freshMax  = 85 * recordLen
)

var (
	fileMagic  = [8]byte{'T', 'C', 'B', 'A', 'R', 'S', '\r', '\n'}
	blockMagic = [4]byte{'B', 'L', 'K', '\n'}
	castagnoli = crc32.MakeTable(crc32.Castagnoli)
	le         = binary.LittleEndian
)

var (
	// errForeign is a file that isn't one of ours for this time and key. Its time is a hole until bars are
	// written to it, and the file is then set aside.
	errForeign = errors.New("it isn't a file of these bars")
	// errNewer is a file of a later version's. Its time is a hole, and the file is left as it is.
	errNewer = errors.New("a later version of TradeCraft wrote it")
)

// header is the first record. n is how many bars follow where that is known (a .bin.gz), a hint only.
func header(p place, x part, n int) []byte {
	b := make([]byte, recordLen)
	copy(b, fileMagic[:])
	le.PutUint16(b[8:], version)
	le.PutUint16(b[10:], recordLen)
	le.PutUint32(b[12:], uint32(p.sec))
	le.PutUint64(b[16:], uint64(p.start(x)))
	copy(b[24:40], p.id[:])
	le.PutUint32(b[40:], uint32(n))
	le.PutUint32(b[44:], crc32.Checksum(b[:44], castagnoli))
	return b
}

// checkHeader is how many bars row says follow, or why its file isn't read.
func checkHeader(row []byte, p place, x part) (n int, err error) {
	n = int(le.Uint32(row[40:]))
	switch {
	case [8]byte(row) != fileMagic:
		return 0, errForeign
	case crc32.Checksum(row[:44], castagnoli) != le.Uint32(row[44:]):
		return 0, errForeign // also one whose damage looks like a later version
	case le.Uint16(row[8:]) > version:
		return 0, errNewer
	case string(row) != string(header(p, x, n)):
		return 0, errForeign
	}
	return n, nil
}

// blockSeed starts the checksum of a file's block heads, so that a block of another file isn't taken for one
// of this: a disk can show a file's new end with what was in that place before.
func blockSeed(p place, x part) uint32 { return crc32.Checksum(header(p, x, 0)[:40], castagnoli) }

// freshRows is f as it stands in a block: JSON, filled up with spaces to whole records.
func freshRows(f series.Freshness) ([]byte, error) {
	b, err := json.Marshal(f)
	if err == nil && len(b) > freshMax {
		f.Reason = ""
		b, err = json.Marshal(f)
	}
	if err != nil {
		return nil, err
	}
	if len(b) > freshMax {
		return nil, errors.New("the bars' freshness is too long to keep")
	}
	for len(b)%recordLen != 0 {
		b = append(b, ' ')
	}
	return b, nil
}

// appendBlocks adds the blocks that answer for [from, to) with cs, which are in order and inside it. fresh is
// freshRows or nil, and start where in the file the write begins.
func appendBlocks(b []byte, seed uint32, start, from, to int64, cs []series.Candle, fresh []byte) []byte {
	for {
		now, end := cs, to
		if len(cs) > blockBars {
			now, end = cs[:blockBars], cs[blockBars].Time
		}
		at := len(b)
		b = append(b, make([]byte, recordLen)...)
		b = append(b, fresh...)
		for _, c := range now {
			b = le.AppendUint64(b, uint64(c.Time))
			for _, v := range [...]float64{c.Open, c.High, c.Low, c.Close, c.Volume} {
				b = le.AppendUint64(b, math.Float64bits(v))
			}
		}
		h := b[at : at+recordLen]
		copy(h, blockMagic[:])
		le.PutUint32(h[4:], uint32(len(now)))
		le.PutUint64(h[8:], uint64(from))
		le.PutUint64(h[16:], uint64(end))
		le.PutUint32(h[24:], uint32(len(fresh)))
		le.PutUint32(h[28:], crc32.Checksum(b[at+recordLen:], castagnoli))
		le.PutUint64(h[32:], uint64(start))
		le.PutUint32(h[44:], crc32.Update(seed, castagnoli, h[:44]))
		if cs = cs[len(now):]; len(cs) == 0 {
			return b
		}
		from, fresh = end, nil
	}
}

type span struct{ from, to int64 }

// join is the spans in order, with those that touch made one.
func join(s []span) []span {
	slices.SortFunc(s, func(a, b span) int { return cmp.Or(cmp.Compare(a.from, b.from), cmp.Compare(a.to, b.to)) })
	out := s[:0]
	for _, x := range s {
		if n := len(out); n > 0 && x.from <= out[n-1].to {
			out[n-1].to = max(out[n-1].to, x.to)
		} else {
			out = append(out, x)
		}
	}
	return out
}

// minus is what of x the spans in by, joined, don't have.
func minus(x span, by []span) (out []span) {
	i, _ := slices.BinarySearchFunc(by, x.from, func(s span, t int64) int { return cmp.Compare(s.to, t) })
	for ; i < len(by) && by[i].from < x.to; i++ {
		if by[i].from > x.from {
			out = append(out, span{x.from, by[i].from})
		}
		x.from = max(x.from, by[i].to)
	}
	if x.from < x.to {
		out = append(out, x)
	}
	return out
}

// within is the bars of cs, which are in order, that s has.
func (s span) within(cs []series.Candle) []series.Candle {
	after := func(c series.Candle, t int64) int { return cmp.Compare(c.Time, t) }
	i, _ := slices.BinarySearchFunc(cs, s.from, after)
	j, _ := slices.BinarySearchFunc(cs, s.to, after)
	return cs[i:max(i, j)]
}

// stored is what a part's files have.
type stored struct {
	bars  []series.Candle
	spans []span // what the bars are all of; until settle, one for each block
	fresh series.Freshness

	layers []layer // the blocks read so far, the newest last
	mixed  bool    // a block answers for a time that an earlier one is at or after
	blocks int     // how many blocks and bars the last file has
	n      int
	good   int64 // where the last file's last block ends
	// doubt is whether the last file's last write is there in part. A crash leaves it so, and so may damage:
	// nothing is appended to such a file, as what comes after would say that the write was whole.
	doubt bool
}

// layer is a block read: its span, its bars among stored.bars, and whether they are known. A damaged block's
// aren't, and nor is what an earlier block has in its span.
type layer struct {
	span
	i, j int
	lost bool
}

// settle has each time answered by the newest block for it.
func (d *stored) settle() {
	if !d.mixed {
		d.spans = make([]span, len(d.layers))
		for i, l := range d.layers {
			d.spans[i] = l.span
		}
		d.spans, d.layers = join(d.spans), nil
		return
	}
	type piece struct {
		span
		bars []series.Candle
	}
	var pieces []piece
	var over []span // joined: what newer blocks than l answer for
	n := 0
	for _, l := range slices.Backward(d.layers) {
		left := minus(l.span, over)
		if len(left) == 0 {
			continue
		}
		if !l.lost {
			for _, s := range left {
				cs := s.within(d.bars[l.i:l.j])
				pieces = append(pieces, piece{s, cs})
				n += len(cs)
			}
		}
		over = cover(over, l.span)
	}
	slices.SortFunc(pieces, func(a, b piece) int { return cmp.Compare(a.from, b.from) })
	out := make([]series.Candle, 0, n)
	d.spans = d.spans[:0]
	for _, x := range pieces {
		out = append(out, x.bars...)
		d.spans = append(d.spans, x.span)
	}
	d.bars, d.spans, d.layers, d.mixed = out, join(d.spans), nil, false
}

// cover is the joined spans with x.
func cover(s []span, x span) []span {
	i, _ := slices.BinarySearchFunc(s, x.from, func(s span, t int64) int { return cmp.Compare(s.to, t) })
	j := i
	for ; j < len(s) && s[j].from <= x.to; j++ {
		x.from, x.to = min(x.from, s[j].from), max(x.to, s[j].to)
	}
	return slices.Replace(s, i, j, x)
}

// scan is what to take from a file.
type scan struct {
	from, to  int64 // what is outside is left out
	firstOnly bool  // the first block's freshness is enough
	noBars    bool  // the spans are
}

var (
	everything = scan{from: math.MinInt64, to: math.MaxInt64}
	spansOnly  = scan{from: math.MinInt64, to: math.MaxInt64, noBars: true}
	freshOnly  = scan{from: math.MaxInt64, to: math.MaxInt64, firstOnly: true}
)

// read adds a file to d. The errors are errForeign, errNewer and the disk's own. In a file that is damaged
// further on, the damaged blocks' times are unknown, and so is what lies under them in an earlier file:
//
//   - A whole head with other bars than it was written with is a damaged block. No crash leaves one over older
//     bars: a head for a time that has any is only written when its own are on the disk (Store.append).
//   - A damaged head may have answered for any time, if a later write's block follows it. If none does, it is
//     of a write that a crash cut off, and was never there.
func (d *stored) read(f io.ReadSeeker, zipped bool, p place, x part, want scan) error {
	size, err := f.Seek(0, io.SeekEnd)
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err != nil {
		return err
	}
	// The buffers are no bigger than a small file needs.
	buffer := func(most int64) int { return int(min(max(size, 1<<10), most)) }
	disk := &failing{r: f}
	var in io.Reader = disk
	if zipped {
		z, err := gzip.NewReader(bufio.NewReaderSize(disk, buffer(256<<10)))
		if err != nil {
			return disk.or(errForeign)
		}
		in = z
	}
	r := bufio.NewReaderSize(in, buffer(64<<10))
	row := make([]byte, recordLen)
	if _, err := io.ReadFull(r, row); err != nil {
		return disk.or(errForeign)
	}
	n, err := checkHeader(row, p, x)
	if err != nil {
		return err
	}
	most := int64(n)
	if !zipped {
		most = size / recordLen
	}
	if wide := min(want.to, p.start(x+1)) - max(want.from, p.start(x)); d.bars == nil && wide > 0 && !want.noBars {
		d.bars = make([]series.Candle, 0, min(most, wide/p.sec+1))
	}
	seed, at := blockSeed(p, x), int64(recordLen)
	d.good, d.blocks, d.n, d.doubt = at, 0, 0, false
	all := span{math.MinInt64, math.MaxInt64}
	last := all.from // the end of the last block
	bad := int64(-1) // where the first row is that should have been a head
	var rest []byte
	for {
		if _, err := io.ReadFull(r, row); err != nil {
			return disk.err
		}
		at += recordLen
		n, fresh := int(le.Uint32(row[4:])), int(le.Uint32(row[24:]))
		s := span{int64(le.Uint64(row[8:])), int64(le.Uint64(row[16:]))}
		if [4]byte(row) != blockMagic || n > blockBars || fresh > freshMax || s.from >= s.to ||
			le.Uint32(row[44:]) != crc32.Update(seed, castagnoli, row[:44]) || zipped && s.from < last {
			if zipped {
				return nil // no crash leaves one, and what it unpacks to may have no end
			}
			if bad < 0 {
				bad = at - recordLen
			}
			continue
		}
		last = s.to
		if zipped && s.from >= want.to {
			return nil // its blocks are in order
		}
		size := fresh + n*recordLen
		skip := fresh == 0 && (want.noBars || s.from >= want.to || s.to <= want.from)
		sum := le.Uint32(row[28:])
		if skip {
			_, err = r.Discard(size)
		} else {
			rest = slices.Grow(rest[:0], size)[:size]
			_, err = io.ReadFull(r, rest)
		}
		if err != nil && (zipped || disk.err != nil) {
			return disk.err
		}
		if d.doubt = bad >= 0; d.doubt && int64(le.Uint64(row[32:])) > bad {
			d.add(all, nil, true, want)
			bad, d.doubt = -1, false
		}
		if err != nil { // cut off in the middle, though its head is whole
			d.add(s, nil, true, want)
			d.doubt = true
			return nil
		}
		at += int64(size)
		d.good = at
		d.blocks++
		d.n += n
		if skip {
			if want.firstOnly {
				return nil
			}
			if want.noBars {
				d.add(s, nil, false, want)
			}
			continue
		}
		lost := crc32.Checksum(rest, castagnoli) != sum
		if fresh > 0 && !lost {
			var fr series.Freshness
			if json.Unmarshal(rest[:fresh], &fr) == nil {
				d.fresh = fr
			}
		}
		if want.firstOnly {
			return nil
		}
		d.add(s, rest[fresh:], lost, want)
	}
}

// add takes in a block that answers for s with the bars in rows, or damaged with none that are known.
func (d *stored) add(s span, rows []byte, lost bool, want scan) {
	s.from, s.to = max(s.from, want.from), min(s.to, want.to)
	if s.from >= s.to {
		return
	}
	l := layer{span: s, i: len(d.bars), lost: lost}
	if n := len(d.layers); lost || n > 0 && d.layers[n-1].to > s.from {
		d.mixed = true
	}
	for ; !lost && len(rows) > 0; rows = rows[recordLen:] {
		if t := int64(le.Uint64(rows)); t >= s.from && t < s.to {
			d.bars = append(d.bars, series.Candle{Time: t, Open: number(rows[8:]), High: number(rows[16:]),
				Low: number(rows[24:]), Close: number(rows[32:]), Volume: number(rows[40:])})
		}
	}
	l.j = len(d.bars)
	d.layers = append(d.layers, l)
}

func number(b []byte) float64 { return math.Float64frombits(le.Uint64(b)) }

// failing remembers the disk's own error, which says nothing about what the file has.
type failing struct {
	r   io.Reader
	err error
}

func (f *failing) Read(b []byte) (int, error) {
	n, err := f.r.Read(b)
	if err != nil && err != io.EOF {
		f.err = err
	}
	return n, err
}

// or is the disk's error, or err when the disk had none.
func (f *failing) or(err error) error {
	if f.err != nil {
		return f.err
	}
	return err
}

// zip is a part, settled, as a .bin.gz, each joined span in blocks of its own.
func (d *stored) zip(w io.Writer, p place, x part) error {
	z := gzip.NewWriter(w)
	if _, err := z.Write(header(p, x, len(d.bars))); err != nil {
		return err
	}
	var fresh []byte
	var err error
	if d.fresh != (series.Freshness{}) {
		if fresh, err = freshRows(d.fresh); err != nil {
			return err
		}
	}
	seed, left := blockSeed(p, x), d.bars
	var b []byte
	for _, s := range d.spans {
		n := len(s.within(left))
		for from := s.from; ; { // a block at a time, so that the buffer stays small
			k, end := n, s.to
			if n > blockBars {
				k, end = blockBars, left[blockBars].Time
			}
			b = appendBlocks(b[:0], seed, recordLen, from, end, left[:k], fresh)
			if _, err := z.Write(b); err != nil {
				return err
			}
			left, n, from, fresh = left[k:], n-k, end, nil
			if n == 0 {
				break
			}
		}
	}
	return z.Close()
}

// readPart is what a part's two files have together. A missing file has nothing; bad is the files that can't
// be read and why. When that is the raw one, the other may have older bars than it had, so there are none.
func readPart(dk disk, base string, p place, x part, want scan) (d stored, bad map[string]error, err error) {
	raw, gz, err := openBoth(dk, base)
	if raw != nil {
		defer raw.Close()
	}
	if gz != nil {
		defer gz.Close()
	}
	if err != nil {
		return d, nil, err
	}
	for _, f := range []struct {
		f    file
		name string
		gz   bool
	}{{gz, base + gzExt, true}, {raw, base + rawExt, false}} {
		if f.f == nil {
			continue
		}
		// The freshness is in the last block of the raw file that has one.
		w := want
		w.firstOnly = want.firstOnly && f.gz
		switch err := d.read(f.f, f.gz, p, x, w); {
		case err == errForeign || err == errNewer:
			if bad == nil {
				bad = map[string]error{}
			}
			bad[f.name] = err
			if !f.gz || err == errNewer {
				return stored{}, bad, nil
			}
		case err != nil:
			return stored{}, bad, fmt.Errorf("%s: %w", f.name, err)
		}
	}
	d.settle()
	return d, bad, nil
}

// openBoth opens a part's files as they were at one time. The raw one is opened first: whoever replaces both
// in another process puts the new .bin.gz in place before it deletes the .bin, so a reader that finds no .bin
// then finds all in the other. One that did find it makes sure that it is still the .bin when the other is
// open, as two compressions could have come between.
func openBoth(dk disk, base string) (raw, gz file, err error) {
	for try := 0; ; try++ {
		was, _ := os.Lstat(base + rawExt)
		if raw, err = openOrNil(dk, base+rawExt); err != nil {
			return nil, nil, err
		}
		if gz, err = openOrNil(dk, base+gzExt); err != nil || raw == nil {
			return raw, gz, err
		}
		if is, _ := os.Lstat(base + rawExt); is == nil || was != nil && os.SameFile(was, is) || try == 5 {
			return raw, gz, nil
		}
		raw.Close()
		if gz != nil {
			gz.Close()
		}
	}
}

func openOrNil(dk disk, name string) (file, error) {
	f, err := dk.open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return f, err
}
