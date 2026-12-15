package barstore

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"

	"tradecraft/internal/series"
)

// Answer is what a source sent for a question, as it sent it: before bars are built to a longer interval,
// before a limit of the app's cuts them, and with the forming bar. From it the store works out for which time
// it knows all bars there are. Whatever the caller isn't sure of, it should say the more careful way: that
// costs another request, and the other way hides bars.
//
// That there are no bars is believed only for time before a bar that the source is known to have, in this
// answer or stored from an earlier one: a source can be a quarter of an hour late, and what comes after its
// last bar may be bars that it doesn't have yet. So the time from the last bar on stays a hole, however quiet
// the market is.
type Answer struct {
	// Ticket is from the Read before the source was asked. An answer without one is refused.
	Ticket Ticket
	// The question was for the bars that open in [From, To). With NoStart it had no start ("the last 1,000
	// bars") and From isn't looked at; with NoEnd it had no end, and To isn't. No time stands for either: 0 is
	// January 1st 1970, where a hole can end.
	From, To       int64
	NoStart, NoEnd bool
	// Bars needn't be in order; of two with one time the later in the list counts. Those outside [From, To)
	// aren't kept. An answer that has none, and no NoPrice, fills holes only: a source with a fault sends such
	// ones too, and no stored bar goes for them.
	Bars []series.Candle
	// Newest is the open of a bar that the source was seen to have, where that is later than every bar of this
	// answer and every stored one. Only bars before the latest of all these are kept, as the next one's open is
	// what says that a bar is closed. Left out, the last bar waits for the next answer, and no harm is done. It
	// has to be a bar's time, and never the clock's: a source that is late would have its forming bar kept.
	Newest int64
	// CutOld: there may be older bars in [From, To) than the source sent, because it sends the newest N, its
	// pages weren't all asked for, or it has nothing from before some day. CutNew: there may be newer ones.
	CutOld, CutNew bool
	// NoPrice is the times of bars that the source sent without a price. They stay unknown, as the price may
	// come later, except where another bar follows sooner than bars of the interval do.
	NoPrice []int64
	Fresh   series.Freshness
}

// piece is bars and the span that they are all of.
type piece struct {
	span
	bars []series.Candle
}

// slack is how far ahead of this computer's clock a bar may open before it is taken for a mistake. A day's bar
// opens on the evening before in some markets.
const slack = 2 * 86400

// times is the first and the last time that the source sent anything for, or last before first for nothing.
func (a Answer) times() (first, last int64) {
	first, last = math.MaxInt64, math.MinInt64
	for _, t := range a.NoPrice {
		first, last = min(first, t), max(last, t)
	}
	for _, c := range a.Bars {
		first, last = min(first, c.Time), max(last, c.Time)
	}
	return first, last
}

// bounded is a with its From and To as times, or why it can't be kept.
func (a Answer) bounded(p place, now int64) (Answer, error) {
	if a.NoStart {
		a.From, a.CutOld = firstTime, true
	}
	if a.NoEnd {
		a.To = math.MaxInt64
	}
	if a.From >= a.To || a.To <= 0 && !p.decades() {
		return a, fmt.Errorf("an answer needs what was asked for, and no bars open from %d to %d (NoStart and NoEnd say that there was no limit)", a.From, a.To)
	}
	a.From = max(a.From, firstTime)
	if first, last := a.times(); first <= last {
		for _, t := range [...]int64{first, last} {
			if t < firstTime || t > now+slack || t <= 0 && !p.decades() {
				return a, fmt.Errorf("%w: its time is %d", ErrBadBar, t)
			}
		}
	}
	return a, nil
}

// pieces is what a, which is bounded, says of p's bars at now, in order and apart. known is the latest bar that
// the source is known to have, of those in a and those stored.
func (a Answer) pieces(p place, now, known int64) ([]piece, error) {
	first, last := a.times()
	bars := a.Bars
	if !slices.IsSortedFunc(bars, func(a, b series.Candle) int { return cmp.Or(cmp.Compare(a.Time, b.Time), -1) }) {
		bars = inOrder(slices.Clone(bars))
	}
	none := slices.Sorted(slices.Values(a.NoPrice))

	// A bar is closed when the source has a later one, and when its time is over by the clock too.
	newest := max(known, a.Newest)
	all := span{a.From, min(a.To, newest, now-p.sec+1)}
	if a.CutOld {
		all.from = max(all.from, first)
	}
	bars = all.within(bars)
	if err := realNumbers(bars); err != nil {
		return nil, err
	}
	all.to = min(all.to, known)
	if n := len(bars); n > 0 { // no other comes so soon after the last. It ends with the file, so that a bar doesn't start the next
		t := bars[n-1].Time
		all.to = max(all.to, min(t+p.apart, p.start(p.partOf(t)+1), a.To, newest))
	}
	if a.CutNew {
		if last < firstTime {
			return nil, nil
		}
		all.to = min(all.to, last+p.apart, p.start(p.partOf(last)+1))
	}
	if all.from >= all.to {
		return nil, nil
	}
	var unknown []span
	for _, t := range none {
		i, sent := slices.BinarySearchFunc(bars, t, func(c series.Candle, t int64) int { return cmp.Compare(c.Time, t) })
		if sent {
			continue
		}
		u := span{t, t + p.apart}
		if i < len(bars) {
			u.to = min(u.to, bars[i].Time)
		}
		unknown = append(unknown, u)
	}
	var out []piece
	for _, s := range minus(all, join(unknown)) {
		in := s.within(bars)
		if len(in) == 0 && s.from > all.from && s.to-s.from <= p.sec-p.apart {
			continue // what is left between two days without a price says nothing
		}
		out = append(out, piece{s, in})
	}
	return out, nil
}

// realNumbers is ErrBadBar when a bar has a number that isn't one.
func realNumbers(bars []series.Candle) error {
	for _, c := range bars {
		for _, v := range [...]float64{c.Open, c.High, c.Low, c.Close, c.Volume} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return fmt.Errorf("%w: the one at %d has the number %v", ErrBadBar, c.Time, v)
			}
		}
	}
	return nil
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

// Keep stores the closed bars of an answer of k's source, and for which time they are all there are. They
// replace everything stored for that time. It answers when the disk has them. A bar that can't be one
// (ErrBadBar) refuses the whole answer, and so does a Forget since the ticket was given (ErrForgotten).
//
// It waits for the disk, for tens of milliseconds and for long answers more: call it when the chart has its
// bars. Time in a file that a later version wrote is left alone, without an error.
func (s *Store) Keep(k Key, a Answer) error {
	p, err := k.place()
	if err != nil {
		return err
	}
	now := s.now().Unix()
	if a, err = a.bounded(p, now); err != nil {
		return err
	}
	return s.keep(p, a.Ticket, a.Fresh, func() ([]piece, error) {
		_, known := a.times()
		if a.To > known {
			known = s.lastBar(p, known)
		}
		pieces, err := a.pieces(p, now, known)
		for _, x := range pieces {
			if len(x.bars) > 0 || len(a.NoPrice) > 0 {
				return pieces, err
			}
		}
		return s.unknown(p, pieces), err
	})
}

// lastBar is the time of the latest stored bar of p, or after when none is later.
func (s *Store) lastBar(p place, after int64) int64 {
	dir := filepath.Join(s.dir, p.dir)
	var parts []part
	for _, e := range list(dir) {
		if x, ext, ok := p.parse(e.Name()); ok && (ext == rawExt || ext == gzExt) && p.start(x+1) > after {
			parts = append(parts, x)
		}
	}
	slices.Sort(parts)
	for _, x := range slices.Backward(slices.Compact(parts)) {
		base := p.path(dir, x)
		if t := s.tails[base]; t != nil && t.all.to <= after+1 {
			raw, rerr := s.stamp(base + rawExt)
			if gz, gerr := s.stamp(base + gzExt); rerr == nil && gerr == nil && t.raw == raw && t.gz == gz {
				continue // as for a chart's every new bar
			}
		}
		// What can't be read has no bars that count.
		d, _, _ := readPart(s.disk, base, p, x, scan{from: after + 1, to: math.MaxInt64})
		if n := len(d.bars); n > 0 {
			return d.bars[n-1].Time
		}
	}
	return after
}

// unknown is what of pieces, which have no bars, the store doesn't know yet.
func (s *Store) unknown(p place, pieces []piece) (out []piece) {
	for _, x := range pieces {
		parts, _ := s.load(p, x.from, x.to, scan{from: x.from, to: x.to})
		var spans []span
		for _, d := range parts {
			spans = append(spans, d.spans...)
		}
		for _, h := range minus(x.span, join(spans)) {
			out = append(out, piece{span: h})
		}
	}
	return out
}

// VisionSource is the source that Binance Vision's bars are kept under.
const VisionSource = "binance-vision"

// KeepVisionMonth stores one of Binance Vision's monthly files as ParseVision read it: a month that is over,
// of which the bars are all there are. Answers of any other source go to Keep, which doesn't take the caller's
// word for that.
func (s *Store) KeepVisionMonth(symbol, interval string, month time.Time, bars []series.Candle, f series.Freshness, t Ticket) error {
	p, err := Key{VisionSource, symbol, interval}.place()
	if err != nil {
		return err
	}
	y, m, _ := month.UTC().Date()
	all := span{time.Date(y, m, 1, 0, 0, 0, 0, time.UTC).Unix(), time.Date(y, m+1, 1, 0, 0, 0, 0, time.UTC).Unix()}
	if all.to > s.now().Unix() {
		return errors.New("the month isn't over")
	}
	if len(bars) == 0 {
		return errors.New("the month has no bars")
	}
	bars = inOrder(slices.Clone(bars))
	if len(all.within(bars)) != len(bars) {
		return errors.New("the bars aren't all of that month")
	}
	if err := realNumbers(bars); err != nil {
		return err
	}
	return s.keep(p, t, f, func() ([]piece, error) { return []piece{{all, bars}}, nil })
}

// keep writes what work says, which is asked when nobody else can change the store.
func (s *Store) keep(p place, t Ticket, f series.Freshness, work func() ([]piece, error)) error {
	if t.dir != p.dir {
		return errors.New("an answer needs the ticket of a Read of the same bars, from before its source was asked")
	}
	s.writing.Lock()
	defer s.writing.Unlock()
	if err := s.begin(p); err != nil {
		return err
	}
	if t.gen != s.gen(p) {
		return ErrForgotten
	}
	pieces, err := work()
	if err != nil || len(pieces) == 0 {
		return err
	}
	s.prepare()
	dir := filepath.Join(s.dir, p.dir)
	if err := s.makeDir(dir); err != nil {
		return err
	}
	if b, ok := s.begins(p); ok && slices.ContainsFunc(pieces, func(x piece) bool { return len(x.bars) > 0 && x.bars[0].Time < b }) {
		// Off before the bars are there: in between the store only knows less.
		if err := s.removeBegins(p); err != nil {
			return err
		}
	}
	first, last := p.partOf(pieces[0].from), p.partOf(pieces[len(pieces)-1].to-1)
	renamed := false
	for x := first; x <= last; x++ {
		part := span{p.start(x), p.start(x + 1)}
		var own []piece
		for _, c := range pieces {
			if c.from, c.to = max(c.from, part.from), min(c.to, part.to); c.from < c.to {
				c.bars = c.within(c.bars)
				own = append(own, c)
			}
		}
		if len(own) == 0 {
			continue
		}
		if !s.mayWrite() {
			return ErrNotWriter
		}
		r, err := s.writePart(p, dir, x, own, f)
		renamed = renamed || r
		if err == errNewer {
			s.say(p.path(dir, x), err)
		} else if err != nil {
			return fmt.Errorf("the bar store couldn't write %s of %s: %w", p.name(x), p.dir, err)
		}
	}
	if renamed {
		if err := s.disk.syncDir(dir); err != nil {
			return err
		}
	}
	s.mergeEnded(p, dir, first, last)
	if now := s.now(); now.Sub(s.flushed) > 10*time.Minute {
		s.flush()
	}
	s.housekeep(s.evict())
	return nil
}

// begin starts a change of p's files: it is an error when there can't be one, and it takes note of what other
// processes forgot. The caller holds writing.
func (s *Store) begin(p place) error {
	if err := s.writable(); err != nil {
		return err
	}
	if err := s.seeForgets(); err != nil {
		return err
	}
	return s.own(p.dir)
}

// writable is an error when this process isn't to change the store.
func (s *Store) writable() error {
	if s.closed {
		return errClosed
	}
	if !s.mayWrite() {
		return ErrNotWriter
	}
	return nil
}

// housekeep logs what went wrong after the bars were safe. The next change tries it again.
func (s *Store) housekeep(err error) {
	if err != nil {
		log.Printf("bar store: %v", err)
	}
}

// makeDir makes a series' folder and sees to it that the disk has the names of the new ones.
func (s *Store) makeDir(dir string) error {
	if _, err := os.Stat(dir); err == nil {
		return nil
	}
	var parents []string // of the folders that aren't there yet
	for d := dir; ; {
		if _, err := os.Stat(d); !errors.Is(err, fs.ErrNotExist) || d == filepath.Dir(d) {
			break
		}
		d = filepath.Dir(d)
		parents = append(parents, d)
	}
	if err := s.disk.mkdirAll(dir); err != nil {
		return err
	}
	for _, d := range parents {
		if err := s.disk.syncDir(d); err != nil {
			return err
		}
	}
	return nil
}

// The raw file is rewritten into the .bin.gz before its time is over when half of it is heads of blocks and
// bars that were replaced since, and that is wasteWorth at least; and after it when it is rawWorth and as big
// as the .bin.gz is. A smaller one waits for a write to another part, or for Evict.
const (
	wasteWorth = 64 << 10
	rawWorth   = 1 << 20
)

// writePart puts pieces, which are all in part x, on the disk. renamed is whether a file got its name, which
// the caller still has to make the disk know.
func (s *Store) writePart(p place, dir string, x part, pieces []piece, f series.Freshness) (renamed bool, err error) {
	base := p.path(dir, x)
	t, err := s.tail(p, base, x)
	if err != nil {
		return false, err
	}
	if t.doubt {
		// What is appended would say that the last write was whole. Rewritten, the file says what is known.
		if err := s.merge(p, dir, x, true); err != nil {
			return false, err
		}
		if t, err = s.tail(p, base, x); err != nil {
			return false, err
		}
	}
	ended := p.start(x+1) <= s.now().Unix()
	whole := pieces[0].from <= p.start(x) && pieces[0].to >= p.start(x+1)
	isNew := t.raw == stamp{} && t.gz == stamp{}
	if !isNew && (pieces[0].from > t.all.from || pieces[0].to < t.all.to) {
		f = series.Worse(t.fresh, f) // some of the bars are still the older ones
	}
	next := *t
	next.fresh = f
	for _, c := range pieces {
		next.all = span{min(next.all.from, c.from), max(next.all.to, c.to)}
	}
	if isNew && ended && whole {
		d := stored{bars: pieces[0].bars, spans: []span{pieces[0].span}, fresh: f}
		if err := s.replace(base+gzExt, func(w io.Writer) error { return d.zip(w, p, x) }); err != nil {
			return false, err
		}
		s.settled(p, base, x, &next)
		return true, nil
	}
	var fresh []byte
	if f != t.fresh {
		if fresh, err = freshRows(f); err != nil {
			return false, err
		}
	}
	start := t.good
	var b []byte
	if t.raw == (stamp{}) {
		start, b = recordLen, header(p, x, 0)
	}
	for _, c := range pieces {
		b = appendBlocks(b, blockSeed(p, x), start, c.from, c.to, c.bars, fresh)
		fresh = nil
		next.blocks += 1 + max(len(c.bars)-1, 0)/blockBars
		next.dup += len(span{math.MinInt64, t.all.to}.within(c.bars))
	}
	if t.raw == (stamp{}) {
		next.good = int64(len(b))
		err = s.replace(base+rawExt, func(w io.Writer) error { _, err := w.Write(b); return err })
		renamed = true
	} else {
		next.good = t.good + int64(len(b))
		err = s.append(base+rawExt, t.good, b, pieces[0].from < t.all.to)
	}
	if err != nil {
		delete(s.tails, base)
		return false, err
	}
	s.settled(p, base, x, &next)
	if w := next.waste(); w >= wasteWorth && w >= next.good/2 && next.good >= next.gz.size/2 ||
		ended && (whole || next.good >= rawWorth && next.good >= next.gz.size) {
		s.housekeep(s.merge(p, dir, x, false))
	}
	return renamed, nil
}

// append puts blocks at good, the end of the file's last whole block: what a crash left after it goes. With
// over they answer for a time that has bars already. Their heads then follow when the disk has the rest, so
// that a head that is there without its bars is damage and never a crash.
func (s *Store) append(name string, good int64, b []byte, over bool) error {
	f, err := s.disk.edit(name)
	if err != nil {
		return err
	}
	put := func(at int64, b []byte) error {
		if _, err := f.Seek(at, io.SeekStart); err != nil {
			return err
		}
		_, err := f.Write(b)
		return err
	}
	var heads []int
	body := b
	if over {
		body = slices.Clone(b)
		for at := 0; at < len(b); at += recordLen + int(le.Uint32(b[at+4:]))*recordLen + int(le.Uint32(b[at+24:])) {
			heads = append(heads, at)
			clear(body[at:][:recordLen])
		}
	}
	if err = f.Truncate(good); err == nil {
		if err = put(good, body); err == nil {
			err = f.Sync()
		}
		for _, at := range heads {
			if err == nil {
				err = put(good+int64(at), b[at:][:recordLen])
			}
		}
		if err == nil && over {
			err = f.Sync()
		}
		if err != nil {
			f.Truncate(good) // not stored, so not shown either
		}
	}
	return errors.Join(err, f.Close())
}

var tempSeq atomic.Int64

// tempMark is in the name of every file that isn't whole yet.
const tempMark = ".tmp-"

// replace writes a file under another name and gives it its own when the disk has all of it.
func (s *Store) replace(name string, fill func(io.Writer) error) error {
	tmp := fmt.Sprintf("%s%s%d-%d", name, tempMark, os.Getpid(), tempSeq.Add(1))
	f, err := s.disk.create(tmp)
	if err != nil {
		return err
	}
	b := bufio.NewWriterSize(f, 64<<10)
	if err = fill(b); err == nil {
		err = b.Flush()
	}
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err == nil {
		err = s.disk.rename(tmp, name)
	}
	if err != nil {
		s.disk.remove(tmp)
	}
	return err
}

// tail is what a part's files have, as far as appending needs it, or errNewer. Files that aren't ours are set
// aside.
func (s *Store) tail(p place, base string, x part) (*tail, error) {
	raw, err := s.stamp(base + rawExt)
	if err != nil {
		return nil, err
	}
	gz, err := s.stamp(base + gzExt)
	if err != nil {
		return nil, err
	}
	if t := s.tails[base]; t != nil && t.raw == raw && t.gz == gz && (raw == stamp{} || s.headed(p, base+rawExt, x)) {
		return t, nil
	}
	t := &tail{raw: raw, gz: gz, good: recordLen, all: span{math.MaxInt64, math.MinInt64}}
	reach := func(d *stored) {
		for _, l := range d.layers {
			t.all = span{min(t.all.from, l.from), max(t.all.to, l.to)}
		}
	}
	var rd, gd stored
	rerr, gerr := error(nil), error(nil)
	if raw != (stamp{}) {
		rerr = s.scan(base+rawExt, false, &rd, p, x, everything)
	}
	if gz != (stamp{}) {
		gerr = s.scan(base+gzExt, true, &gd, p, x, spansOnly)
	}
	for _, err := range []error{rerr, gerr} {
		if err != nil && err != errForeign {
			return nil, err
		}
	}
	// Under a raw file that can't be read, the other may have older bars than it had. It goes first.
	if gz != (stamp{}) && (gerr != nil || rerr != nil) {
		if err := s.setAside(base, gzExt); err != nil {
			return nil, err
		}
		t.gz, gd = stamp{}, stored{}
	}
	if rerr != nil {
		if err := s.setAside(base, rawExt); err != nil {
			return nil, err
		}
		t.raw, rd = stamp{}, stored{}
	}
	t.fresh = gd.fresh
	reach(&gd)
	if t.raw != (stamp{}) {
		if rd.fresh != (series.Freshness{}) {
			t.fresh = rd.fresh
		}
		reach(&rd)
		t.good, t.doubt, t.blocks = rd.good, rd.doubt, rd.blocks
		rd.settle()
		t.dup = rd.n - len(rd.bars)
		s.tails[base] = t
	}
	return t, nil
}

// headed is whether a raw file starts as ours do. A disk that loses a bit doesn't change the file's time, and nor
// does Windows for two changes in a row, so a file that looks like the one written last can be damaged. Damage
// further on costs what is there; without its header all that is appended would be lost too.
func (s *Store) headed(p place, name string, x part) bool {
	f, err := s.disk.open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	row := make([]byte, recordLen)
	if _, err := io.ReadFull(f, row); err != nil {
		return false
	}
	_, err = checkHeader(row, p, x)
	return err == nil
}

func (s *Store) scan(name string, zipped bool, d *stored, p place, x part, want scan) error {
	f, err := s.disk.open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	return d.read(f, zipped, p, x, want)
}

func (s *Store) stamp(name string) (stamp, error) {
	st, err := os.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return stamp{}, nil
	}
	if err != nil {
		return stamp{}, err
	}
	if !st.Mode().IsRegular() {
		return stamp{}, errors.New(name + " isn't a file")
	}
	return stamp{st.Size(), st.ModTime()}, nil
}

// settled notes a part's files as they are after a write.
func (s *Store) settled(p place, base string, x part, t *tail) {
	var rerr, gerr error
	t.raw, rerr = s.stamp(base + rawExt)
	t.gz, gerr = s.stamp(base + gzExt)
	delete(s.tails, base)
	// The part that is written now is worth the memory, the many that are over aren't.
	if rerr == nil && gerr == nil && (t.raw != (stamp{}) || p.start(x+1) > s.now().Unix()) {
		s.tails[base] = t
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.idx.set(p.dir, x, onDisk(t.raw.size)+onDisk(t.gz.size), s.now().UnixNano())
}

// badMark is in the name of a file that was set aside.
const badMark = ".bad-"

// setAside gives a file that isn't one of ours another name. It is kept until the store needs the room.
func (s *Store) setAside(base, ext string) error {
	s.hold(base, true)
	defer s.release()
	bad := fmt.Sprintf("%s%s%s%d", base, ext, badMark, s.now().UnixNano())
	if err := s.disk.rename(base+ext, bad); err != nil {
		return err
	}
	if err := s.disk.syncDir(filepath.Dir(base)); err != nil {
		return err
	}
	log.Printf("bar store: %s can't be read, so it is kept as %s", base+ext, filepath.Base(bad))
	if st, err := s.stamp(bad); err == nil {
		s.mu.Lock()
		s.idx.setBad(bad, onDisk(st.size))
		s.mu.Unlock()
	}
	return nil
}

// merge writes a part's two files into one new .bin.gz. While somebody reads the part it does nothing, or
// waits for them.
func (s *Store) merge(p place, dir string, x part, wait bool) error {
	base := p.path(dir, x)
	if _, err := s.tail(p, base, x); err == errNewer {
		return nil
	} else if err != nil { // else what isn't ours is set aside now
		return err
	}
	d, bad, err := readPart(s.disk, base, p, x, everything)
	if err != nil || len(bad) > 0 {
		return err
	}
	// The rename is replace's last step, so the part is held from before it until the .bin is gone.
	held := false
	defer func() {
		if held {
			s.release()
		}
	}()
	errRead := errors.New("the part is being read")
	err = s.replace(base+gzExt, func(w io.Writer) error {
		if err := d.zip(w, p, x); err != nil {
			return err
		}
		if held = s.hold(base, wait); !held {
			return errRead
		}
		return nil
	})
	if errors.Is(err, errRead) {
		return nil
	}
	if err == nil {
		err = s.disk.syncDir(dir) // the .bin may go only when the disk knows the new file by its name
	}
	if err == nil {
		err = s.disk.remove(base + rawExt)
	}
	if err != nil {
		delete(s.tails, base)
		return fmt.Errorf("%s couldn't be compressed: %w", base+rawExt, err)
	}
	s.mu.Lock()
	used := s.idx.used(p.dir, x)
	s.mu.Unlock()
	if used != 0 {
		s.disk.touch(base+gzExt, time.Unix(0, used))
	}
	t := &tail{good: recordLen, fresh: d.fresh, all: span{math.MaxInt64, math.MinInt64}}
	if n := len(d.spans); n > 0 {
		t.all = span{d.spans[0].from, d.spans[n-1].to}
	}
	s.settled(p, base, x, t)
	if used != 0 {
		s.mu.Lock()
		s.idx.use(p.dir, x, used) // compressing it is no use of it
		s.mu.Unlock()
	}
	return nil
}

// mergeEnded compresses the parts of p that are over and still have a raw file, except from first to last,
// which were just written and may soon be again.
func (s *Store) mergeEnded(p place, dir string, first, last part) {
	for _, e := range list(dir) {
		x, ext, ok := p.parse(e.Name())
		if ok && ext == rawExt && (x < first || x > last) && p.start(x+1) <= s.now().Unix() {
			s.housekeep(s.merge(p, dir, x, false))
		}
	}
}

// Close puts the times of reading on the files, for the next start's evictions, after a write that is under
// way. Writing then fails; reading goes on.
func (s *Store) Close() error {
	s.writing.Lock()
	defer s.writing.Unlock()
	if !s.closed {
		s.closed = true
		if s.mayWrite() {
			s.flush()
		}
	}
	return nil
}
