package barstore

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	"tradecraft/internal/series"
)

// Found is what the store has for a Read.
type Found struct {
	Bars []series.Candle // in order
	// Holes is the spans that the store doesn't know: the source was never asked, or it sent something for
	// them that wasn't a bar yet. A weekend between two bars of one answer is none.
	Holes [][2]int64
	// Ticket goes with the answer to what was read, see Answer.
	Ticket Ticket
}

// Ticket says when bars were read, so that an answer asked for then isn't kept when its source or symbol was
// forgotten since. Only Read gives one, and it is good for the series that was read, for as long as need be.
type Ticket struct {
	dir string // "" is no ticket
	gen uint64
}

// Read is the stored bars of k with from <= time < to, and what of [from, to) the store doesn't have. What is
// before Begins is no hole. A part that can't be read is one. The error is for a key that the store doesn't
// keep.
func (s *Store) Read(k Key, from, to int64) (Found, error) {
	p, err := k.place()
	if err != nil {
		return Found{}, err
	}
	out := Found{Ticket: Ticket{p.dir, s.gen(p)}}
	if from >= to {
		return out, nil
	}
	parts, lo := s.load(p, from, to, scan{from: from, to: to})
	var spans []span
	n := 0
	for _, d := range parts {
		n += len(d.bars)
	}
	if len(parts) == 1 {
		out.Bars = parts[0].bars
	} else if n > 0 {
		out.Bars = make([]series.Candle, 0, n)
	}
	for _, d := range parts {
		if len(parts) > 1 {
			out.Bars = append(out.Bars, d.bars...)
		}
		spans = append(spans, d.spans...)
	}
	// A begin after a stored bar is wrong, and hides nothing.
	if lo < from || len(out.Bars) > 0 && out.Bars[0].Time < lo {
		lo = from
	}
	holes := holesIn(span{lo, to}, join(spans), out.Bars, p.apart)
	// A short hole at an end of what is read may be one of those between two bars that are no holes, when
	// seen whole.
	if n := len(holes); n > 0 && holes[0].from == from && s.seam(p, holes[0]) {
		holes = holes[1:]
	}
	if n := len(holes); n > 0 && holes[n-1].to == to && s.seam(p, holes[n-1]) {
		holes = holes[:n-1]
	}
	for _, h := range holes {
		out.Holes = append(out.Holes, [2]int64{h.from, h.to})
	}
	return out, nil
}

// seam is whether h is in the time between two bars in which there can't be a third.
func (s *Store) seam(p place, h span) bool {
	if h.to-h.from >= p.apart || h.from < firstTime || h.to > s.now().Unix() {
		return false // the second is most reads' last hole, up to now
	}
	wide := span{h.from - p.apart, h.to + p.apart}
	parts, _ := s.load(p, wide.from, wide.to, scan{from: wide.from, to: wide.to})
	var bars []series.Candle
	var spans []span
	for _, d := range parts {
		bars, spans = append(bars, d.bars...), append(spans, d.spans...)
	}
	return !slices.ContainsFunc(holesIn(wide, join(spans), bars, p.apart), func(x span) bool { return x.from < h.to && h.from < x.to })
}

// holesIn is what spans, joined, leave of all. What they leave before a stored bar, and is too short for
// another bar to be in it, is no hole: a day's bar answers for 22 hours, and the next comes after 24.
func holesIn(all span, spans []span, bars []series.Candle, apart int64) (holes []span) {
	if all.from >= all.to {
		return nil
	}
	for _, h := range minus(all, spans) {
		if h.from > all.from && h.to-h.from < apart {
			if _, ok := slices.BinarySearchFunc(bars, h.to, func(c series.Candle, t int64) int { return cmp.Compare(c.Time, t) }); ok {
				continue
			}
		}
		holes = append(holes, h)
	}
	return holes
}

// Freshness is the least current freshness of k's files in [from, to), as Keep was given it. It says how bars
// of that time were had, and not how each of them was.
func (s *Store) Freshness(k Key, from, to int64) series.Freshness {
	p, err := k.place()
	if err != nil || from >= to {
		return series.Freshness{}
	}
	parts, _ := s.load(p, from, to, freshOnly)
	var f series.Freshness
	for _, d := range parts {
		f = series.Worse(f, d.fresh)
	}
	return f
}

// load reads the parts of p that [from, to) touches, several at a time, and the time p begins, which is
// math.MinInt64 when that isn't known.
func (s *Store) load(p place, from, to int64, want scan) ([]stored, int64) {
	dir := filepath.Join(s.dir, p.dir)
	s.pin(dir)
	defer s.unpin(dir)
	if err := s.own(p.dir); err != nil {
		s.say(dir, err)
		return nil, math.MinInt64
	}
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		s.say(dir, err)
	}
	var parts []part
	for _, e := range entries {
		if x, ext, ok := p.parse(e.Name()); ok && (ext == rawExt || ext == gzExt) && p.start(x) < to && p.start(x+1) > from {
			parts = append(parts, x)
		}
	}
	slices.Sort(parts)
	parts = slices.Compact(parts)
	paths := make([]string, len(parts), len(parts)+1)
	for i, x := range parts {
		paths[i] = p.path(dir, x)
	}
	paths = append(paths, filepath.Join(dir, beginsFile))
	s.pinUnder(dir, paths...)
	defer s.unpin(paths...)

	out := make([]stored, len(parts))
	var next atomic.Int32
	var wg sync.WaitGroup
	for range min(len(parts), runtime.GOMAXPROCS(0), 8) {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < len(parts); i = int(next.Add(1)) - 1 {
				d, bad, err := readPart(s.disk, paths[i], p, parts[i], want)
				for name, why := range bad {
					s.say(name, why)
				}
				if err != nil {
					s.say(paths[i], err)
				}
				out[i] = d
			}
		})
	}
	wg.Wait()
	begins, ok := s.begins(p)
	if !ok {
		begins = math.MinInt64
	}
	now := s.now().UnixNano()
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, x := range parts {
		s.read[paths[i]] = now
		s.idx.use(p.dir, x, now)
	}
	return out, begins
}

// own is an error when a folder on the way to dir, from the store's own down, is a link or a file. What a
// link leads to isn't the store's to read, and still less to delete.
func (s *Store) own(dir string) error {
	for d := dir; d != "."; d = filepath.Dir(d) {
		st, err := os.Lstat(filepath.Join(s.dir, d))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !st.IsDir() {
			return fmt.Errorf("%s isn't a folder of the store's", filepath.Join(s.dir, d))
		}
	}
	return nil
}

// say logs once that a file or folder can't be read.
func (s *Store) say(name string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.said[name] {
		s.said[name] = true
		log.Printf("bar store: %s can't be read, so its bars are asked for again: %v", name, err)
	}
}
