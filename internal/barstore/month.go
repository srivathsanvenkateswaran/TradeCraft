package barstore

import (
	"bufio"
	"bytes"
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
	"slices"

	"tradecraft/internal/series"
)

// A month's file is a row of 48-byte records, little-endian: a header, then blocks. A block is what one write
// brought (cut at blockBars): a head, the freshness in JSON when it changed, and the bars, each its time and
// five float64s. A block's head has the span of time it answers for, so that a weekend without bars is known
// from a hole, and checksums of itself and of what follows it, so that a block that a crash cut short or a
// power cut left as zeros is told from a whole one. <month>.bin is appended to. <month>.bin.gz is the same in
// gzip, with its blocks in order of time and the bars of each packed (rows.go). Where both have a bar, the .bin
// has the newer one.
//
//	header: magic[8] version:u16 kind:u16 interval:u32 monthStart:i64 key[16] bars:u32 crc:u32
//	head:   magic[4] bars:u32 from:i64 to:i64 fresh:u32 crcOfRest:u32 zero[12] crc:u32
const (
	recordLen = 48
	version   = 1
	blockBars = 4096
	freshMax  = 85 * recordLen
)

// The kinds of file.
const (
	rawKind    = 1
	packedKind = 2
)

func kindOf(packed bool) uint16 {
	if packed {
		return packedKind
	}
	return rawKind
}

var (
	fileMagic  = [8]byte{'T', 'C', 'B', 'A', 'R', 'S', '\r', '\n'}
	blockMagic = [4]byte{'B', 'L', 'K', '\n'}
	castagnoli = crc32.MakeTable(crc32.Castagnoli)
	le         = binary.LittleEndian
)

// errForeign is a file that isn't one of ours for this month and key, or is from a later version. Its month is
// a hole until bars are written to it, and the file is then set aside.
var errForeign = errors.New("it isn't a month of these bars in a format this version reads")

// header is the first record. n is how many bars follow where that is known (a .bin.gz), a hint only.
func header(p place, m month, packed bool, n int) []byte {
	b := make([]byte, recordLen)
	copy(b, fileMagic[:])
	le.PutUint16(b[8:], version)
	le.PutUint16(b[10:], kindOf(packed))
	le.PutUint32(b[12:], uint32(p.sec))
	le.PutUint64(b[16:], uint64(m.start()))
	copy(b[24:40], p.id[:])
	le.PutUint32(b[40:], uint32(n))
	le.PutUint32(b[44:], crc32.Checksum(b[:44], castagnoli))
	return b
}

// blockSeed starts the checksum of a file's block heads, so that a block of another file isn't taken for one
// of this: a disk can show a file's new end with what was in that place before.
func blockSeed(p place, m month, packed bool) uint32 {
	return crc32.Checksum(header(p, m, packed, 0)[:40], castagnoli)
}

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
// freshRows or nil.
func appendBlocks(b []byte, seed uint32, packed bool, from, to int64, cs []series.Candle, fresh []byte) []byte {
	for {
		part, end := cs, to
		if len(cs) > blockBars {
			part, end = cs[:blockBars], cs[blockBars].Time
		}
		at := len(b)
		b = append(b, make([]byte, recordLen)...)
		b = append(b, fresh...)
		if packed {
			b = appendPacked(b, part)
		} else {
			b = appendRows(b, part)
		}
		h := b[at : at+recordLen]
		copy(h, blockMagic[:])
		le.PutUint32(h[4:], uint32(len(part)))
		le.PutUint64(h[8:], uint64(from))
		le.PutUint64(h[16:], uint64(end))
		le.PutUint32(h[24:], uint32(len(fresh)))
		le.PutUint32(h[28:], crc32.Checksum(b[at+recordLen:], castagnoli))
		le.PutUint32(h[44:], crc32.Update(seed, castagnoli, h[:44]))
		if cs = cs[len(part):]; len(cs) == 0 {
			return b
		}
		from, fresh = end, nil
	}
}

type span struct{ from, to int64 }

// join is the spans in order, with those that touch made one.
func join(s []span) []span {
	slices.SortFunc(s, func(a, b span) int {
		if a.from != b.from {
			return cmp.Compare(a.from, b.from)
		}
		return cmp.Compare(a.to, b.to)
	})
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

// stored is what a month's files have.
type stored struct {
	bars  []series.Candle
	spans []span
	fresh series.Freshness
	n     int   // bars read, doubled ones counted each time
	good  int64 // the end of the last whole block of the last file read
	mixed bool  // bars isn't in order, or has a time twice
}

// settle puts the bars in order, of two with one time the one written later.
func (d *stored) settle() {
	d.spans = join(d.spans)
	if !d.mixed {
		return
	}
	d.bars, d.mixed = inOrder(d.bars), false
}

// inOrder sorts cs by time in place, and of the bars of one time keeps the last.
func inOrder(cs []series.Candle) []series.Candle {
	slices.SortStableFunc(cs, func(a, b series.Candle) int { return cmp.Compare(a.Time, b.Time) })
	out := cs[:0]
	for _, c := range cs {
		if n := len(out); n > 0 && out[n-1].Time == c.Time {
			out[n-1] = c
		} else {
			out = append(out, c)
		}
	}
	return out
}

// scan is what to take from a file.
type scan struct {
	from, to  int64 // bars and spans outside are left out
	firstOnly bool  // the first block's freshness is enough
}

var (
	wholeMonth = scan{from: math.MinInt64, to: math.MaxInt64}
	freshOnly  = scan{from: math.MaxInt64, to: math.MaxInt64, firstOnly: true}
)

// read adds a month's file to d. A block that isn't whole is left out, and what comes after it is still looked
// at. The errors are errForeign and the disk's own; a file that is damaged further on has fewer blocks.
func (d *stored) read(f io.ReadSeeker, zipped bool, p place, m month, want scan) error {
	size, err := f.Seek(0, io.SeekEnd)
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err != nil {
		return err
	}
	// Daily bars are many small files: the buffers are no bigger than they need to be.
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
	hint := int(le.Uint32(row[40:]))
	if !bytes.Equal(row, header(p, m, zipped, hint)) {
		return errForeign
	}
	most := int64(hint)
	if !zipped {
		most = size / recordLen
	}
	if span := min(want.to, (m+1).start()) - max(want.from, m.start()); d.bars == nil && span > 0 {
		d.bars = make([]series.Candle, 0, min(most, span/p.sec+1))
	}
	seed, at := blockSeed(p, m, zipped), int64(recordLen)
	d.good = at
	var rest []byte
	var cs []series.Candle
	var bits []uint64
	for {
		if _, err := io.ReadFull(r, row); err != nil {
			return disk.err
		}
		at += recordLen
		n, fresh := int(le.Uint32(row[4:])), int(le.Uint32(row[24:]))
		if [4]byte(row) != blockMagic || n > blockBars || fresh > freshMax ||
			le.Uint32(row[44:]) != crc32.Update(seed, castagnoli, row[:44]) {
			continue
		}
		from, to, size := int64(le.Uint64(row[8:])), int64(le.Uint64(row[16:])), fresh+n*recordLen
		if zipped && from >= want.to {
			return nil // its blocks are in order
		}
		if fresh == 0 && (from >= want.to || to <= want.from) {
			if _, err := r.Discard(size); err != nil {
				return disk.err
			}
			if want.firstOnly {
				return nil
			}
			at += int64(size)
			continue
		}
		rest = slices.Grow(rest[:0], size)[:size]
		if _, err := io.ReadFull(r, rest); err != nil {
			return disk.err
		}
		at += int64(size)
		if crc32.Checksum(rest, castagnoli) != le.Uint32(row[28:]) {
			continue
		}
		d.good = at
		if fresh > 0 {
			var fr series.Freshness
			if json.Unmarshal(rest[:fresh], &fr) == nil {
				d.fresh = fr
			}
		}
		if want.firstOnly {
			return nil
		}
		cs = slices.Grow(cs[:0], n)[:n]
		if zipped {
			bits = slices.Grow(bits[:0], 6*n)[:6*n]
			fromPacked(cs, rest[fresh:], bits)
		} else {
			fromRows(cs, rest[fresh:])
		}
		d.add(from, to, cs, want)
	}
}

func (d *stored) add(from, to int64, cs []series.Candle, want scan) {
	if from = max(from, want.from); from < min(to, want.to) {
		d.spans = append(d.spans, span{from, min(to, want.to)})
	}
	d.n += len(cs)
	// A block's bars are in order.
	after := func(c series.Candle, t int64) int { return cmp.Compare(c.Time, t) }
	i, _ := slices.BinarySearchFunc(cs, want.from, after)
	j, _ := slices.BinarySearchFunc(cs, want.to, after)
	if cs = cs[i:j]; len(cs) == 0 {
		return
	}
	if n := len(d.bars); n > 0 && d.bars[n-1].Time >= cs[0].Time {
		d.mixed = true
	}
	d.bars = append(d.bars, cs...)
}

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

// zip is a month as a .bin.gz, each joined span in blocks of its own.
func (d *stored) zip(w io.Writer, p place, m month) error {
	z, _ := gzip.NewWriterLevel(w, gzip.BestSpeed)
	if _, err := z.Write(header(p, m, true, len(d.bars))); err != nil {
		return err
	}
	var fresh []byte
	var err error
	if d.fresh != (series.Freshness{}) {
		if fresh, err = freshRows(d.fresh); err != nil {
			return err
		}
	}
	seed, left := blockSeed(p, m, true), d.bars
	var b []byte
	for _, s := range d.spans {
		n, _ := slices.BinarySearchFunc(left, s.to, func(c series.Candle, t int64) int { return cmp.Compare(c.Time, t) })
		for from := s.from; ; { // a block at a time, so that the buffer stays small
			k, end := n, s.to
			if n > blockBars {
				k, end = blockBars, left[blockBars].Time
			}
			b = appendBlocks(b[:0], seed, true, from, end, left[:k], fresh)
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

// readMonth is what a month's two files have together, in order. A missing file has nothing; bad lists the
// files that aren't ours. The raw one is opened first: whoever replaces both in another process puts the new
// .bin.gz in place before it deletes the .bin, so a reader that finds no .bin then finds all in the other.
func readMonth(dk disk, base string, p place, m month, want scan) (d stored, bad []string, err error) {
	raw, err := openOrNil(dk, base+rawExt)
	if err != nil {
		return d, nil, err
	}
	if raw != nil {
		defer raw.Close()
	}
	gz, err := openOrNil(dk, base+gzExt)
	if err != nil {
		return d, nil, err
	}
	if gz != nil {
		defer gz.Close()
	}
	for _, x := range []struct {
		f    file
		name string
		gz   bool
	}{{gz, base + gzExt, true}, {raw, base + rawExt, false}} {
		if x.f == nil {
			continue
		}
		// The freshness is in the last block of the raw file that has one.
		w := want
		w.firstOnly = want.firstOnly && x.gz
		switch err := d.read(x.f, x.gz, p, m, w); {
		case err == errForeign:
			bad = append(bad, x.name)
		case err != nil:
			return d, bad, fmt.Errorf("%s: %w", x.name, err)
		}
	}
	d.settle()
	return d, bad, nil
}

func openOrNil(dk disk, name string) (file, error) {
	f, err := dk.open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return f, err
}
