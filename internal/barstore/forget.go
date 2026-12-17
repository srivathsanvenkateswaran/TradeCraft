package barstore

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"log"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ---------- where a series begins ----------

const beginsFile = "begins"

var beginsMagic = [8]byte{'T', 'C', 'B', 'E', 'G', 'I', 'N', '\n'}

// beginsRow is the file: magic[8] version:u32 zero:u32 time:i64 key[16] zero:u32 crc:u32.
func beginsRow(p place, t int64) []byte {
	b := make([]byte, recordLen)
	copy(b, beginsMagic[:])
	le.PutUint32(b[8:], version)
	le.PutUint64(b[16:], uint64(t))
	copy(b[24:40], p.id[:])
	le.PutUint32(b[44:], crc32.Checksum(b[:44], castagnoli))
	return b
}

// begins is the stored begin, if there is one that can be read. The caller has pinned the file or holds
// writing.
func (s *Store) begins(p place) (t int64, ok bool) {
	if s.own(p.dir) != nil {
		return 0, false
	}
	f, err := s.disk.open(filepath.Join(s.dir, p.dir, beginsFile))
	if err != nil {
		return 0, false
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, recordLen+1))
	if err != nil || len(b) != recordLen {
		return 0, false
	}
	t = int64(le.Uint64(b[16:]))
	return t, string(b) == string(beginsRow(p, t))
}

// Begins is the time before which k's source has no bars, if SetBegins was told one.
func (s *Store) Begins(k Key) (begin int64, ok bool) {
	p, err := k.place()
	if err != nil {
		return 0, false
	}
	name := filepath.Join(s.dir, p.dir, beginsFile)
	s.pin(name)
	defer s.unpin(name)
	return s.begins(p)
}

// SetBegins keeps that the symbol has no bars before begin: that is when it was first traded at k's source. It
// stops the store from ever asking for older ones, so it has to be a fact about the symbol. These aren't one:
//
//   - the limit of how far back a source goes: Yahoo's 30 days of minutes, which moves on every day, or the
//     fixed day on which Alpaca's, OANDA's or Upstox's bars start for every symbol;
//   - a window, or a few, without a bar: a quiet market sends none (Coinbase), and so does a source that has
//     a fault or a plan that doesn't reach back;
//   - the first bar of an answer that was cut, or whose source sends its last N bars only and sent N (Kraken).
//
// So what providers.ranOut reports isn't enough by itself. A begin is refused unless a stored bar opens then:
// keep the answer that has the first bar, and then this. It is refused too when it comes after another stored
// bar, or after a time that the store knows about and a gap. Keep forgets a begin when an older bar comes, and
// ClearBegins a source's begins when the user's plan changes. t is the ticket of the Read from before the
// source was asked, as Keep's.
func (s *Store) SetBegins(k Key, begin int64, t Ticket) error {
	p, err := k.place()
	if err != nil {
		return err
	}
	if begin < firstTime || begin > s.now().Unix() {
		return fmt.Errorf("no bars begin at %d", begin)
	}
	if t.dir != p.dir {
		return errors.New("a begin needs the ticket of a Read of the same bars, from before their source was asked")
	}
	s.writing.Lock()
	defer s.writing.Unlock()
	if err := s.begin(p); err != nil {
		return err
	}
	if t.gen != s.gen(p) {
		return ErrForgotten
	}
	if b, ok := s.begins(p); ok && b == begin {
		return nil
	}
	parts, _ := s.load(p, math.MinInt64, begin+1, scan{from: math.MinInt64, to: begin + 1})
	var spans []span
	there := false
	for _, d := range parts {
		if len(d.bars) > 0 && d.bars[0].Time < begin {
			return fmt.Errorf("%s doesn't begin at %d: there is a bar at %d", p.dir, begin, d.bars[0].Time)
		}
		there = there || len(d.bars) > 0
		for _, x := range d.spans {
			if x.to = min(x.to, begin); x.from < x.to {
				spans = append(spans, x)
			}
		}
	}
	if !there {
		return fmt.Errorf("%s can't be said to begin at %d: no bar is stored that opens then", p.dir, begin)
	}
	spans = join(spans)
	for i, x := range spans {
		next := begin
		if i+1 < len(spans) {
			next = spans[i+1].from
		}
		if next-x.to < p.apart {
			continue // an answer ended a little before the next one starts
		}
		return fmt.Errorf("%s can't be said to begin at %d: what comes before isn't all known", p.dir, begin)
	}
	s.prepare()
	return s.setBegins(p, begin)
}

func (s *Store) setBegins(p place, t int64) error {
	dir := filepath.Join(s.dir, p.dir)
	name := filepath.Join(dir, beginsFile)
	if err := s.makeDir(dir); err != nil {
		return err
	}
	s.hold(name, true)
	defer s.release()
	if err := s.replace(name, func(w io.Writer) error { _, err := w.Write(beginsRow(p, t)); return err }); err != nil {
		return err
	}
	return s.disk.syncDir(dir)
}

func (s *Store) removeBegins(p place) error {
	dir := filepath.Join(s.dir, p.dir)
	name := filepath.Join(dir, beginsFile)
	s.hold(name, true)
	defer s.release()
	if err := s.disk.remove(name); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	return s.disk.syncDir(dir)
}

// ClearBegins forgets where source's series begin, and keeps their bars: for a source whose plan changed, as
// one that reaches further back may have older bars after all. Answers that are on their way are from the old
// plan, and are refused.
func (s *Store) ClearBegins(source string) error {
	if source == "" {
		return errors.New("which source's begins to clear wasn't said")
	}
	s.writing.Lock()
	defer s.writing.Unlock()
	dir := sourceDir(source)
	if err := s.begin(place{dir: dir}); err != nil {
		return err
	}
	if err := s.raise(dir); err != nil {
		return err
	}
	var errs []error
	s.eachFile(func(p place, f fs.DirEntry) {
		if under(p.dir, dir) && f.Name() == beginsFile && f.Type().IsRegular() {
			errs = append(errs, s.removeBegins(p))
		}
	})
	return errors.Join(errs...)
}

// ---------- tickets ----------

// forgetsFile has a new text after every Forget, in the place of the last one, so that a process that asked a
// source while another one forgot it (the command line removing a key) knows when it has the lock.
const (
	forgetsFile = ".forgets"
	epochLen    = 32
)

// gen is how often p was forgotten, by itself or with others.
func (s *Store) gen(p place) uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	symbol := filepath.Dir(p.dir)
	return s.gens[""] + s.gens[filepath.Dir(symbol)] + s.gens[symbol] + s.gens[p.dir]
}

// raise makes every ticket for what is in dir void, here and in other processes. The caller holds writing.
func (s *Store) raise(dir string) error {
	s.mu.Lock()
	s.gens[dir]++
	s.mu.Unlock()
	return s.newEpoch()
}

// newEpoch writes another text. It makes the store's folder where there is none yet: the first bars may be on
// their way to another process.
func (s *Store) newEpoch() error {
	if err := s.makeDir(s.dir); err != nil {
		return err
	}
	b := make([]byte, epochLen/2)
	rand.Read(b)
	text := hex.EncodeToString(b)
	if err := s.replace(filepath.Join(s.dir, forgetsFile), func(w io.Writer) error { _, err := io.WriteString(w, text); return err }); err != nil {
		return err
	}
	s.epoch = text
	return s.disk.syncDir(s.dir)
}

// readEpoch is forgetsFile's text, "" when it isn't there, and not ok when it is there and has none.
func (s *Store) readEpoch() (text string, ok bool) {
	name := filepath.Join(s.dir, forgetsFile)
	st, err := os.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return "", true
	}
	if err != nil || !st.Mode().IsRegular() || st.Size() != epochLen {
		return "", false
	}
	b, err := os.ReadFile(name)
	return string(b), err == nil && len(b) == epochLen
}

// seeForgets makes all tickets void when another process forgot something since this one last looked, or when
// there is no telling. What can't be read is then replaced. The caller holds writing.
func (s *Store) seeForgets() error {
	text, ok := s.readEpoch()
	if ok && text == s.epoch {
		return nil
	}
	s.epoch = text
	s.mu.Lock()
	s.gens[""]++
	s.recount = true
	s.mu.Unlock()
	if ok {
		return nil
	}
	log.Printf("bar store: %s can't be read, so it is made again", filepath.Join(s.dir, forgetsFile))
	trash := s.trash()
	if err := s.disk.rename(filepath.Join(s.dir, forgetsFile), trash); err != nil {
		return err
	}
	s.housekeep(s.disk.removeAll(trash))
	return s.newEpoch()
}

// trash is a new name for what is to be deleted.
func (s *Store) trash() string {
	return filepath.Join(s.dir, fmt.Sprintf("%s%d-%d", trashMark, s.now().UnixNano(), tempSeq.Add(1)))
}

// ---------- forgetting ----------

// trashMark starts the name of a folder that is being deleted. No source's folder starts so.
const trashMark = ".trash-"

// Has is whether the store has a folder of source's bars.
func (s *Store) Has(source string) bool {
	_, err := os.Lstat(filepath.Join(s.dir, sourceDir(source)))
	return err == nil
}

// Forget deletes everything that came from source. Its bars are gone for every reader at once, also when the
// deletion itself is cut short; the next change then finishes it. Answers of the source that are on their way
// are refused. After an error some of the bars may still be there: it can be called again.
func (s *Store) Forget(source string) error {
	if source == "" {
		return errors.New("which source's bars to forget wasn't said")
	}
	return s.forget(sourceDir(source))
}

// ForgetSymbol is Forget for what came from source for symbol, in every interval (after a split, say).
func (s *Store) ForgetSymbol(source, symbol string) error {
	if source == "" || symbol == "" {
		return errors.New("which bars to forget wasn't said")
	}
	return s.forget(filepath.Join(sourceDir(source), symbolDir(symbol)))
}

// ForgetInterval is Forget for k's bars alone: what came from k's source for its symbol in its interval. The
// symbol's other intervals stay.
func (s *Store) ForgetInterval(k Key) error {
	p, err := k.place()
	if err != nil {
		return err
	}
	return s.forget(p.dir)
}

func (s *Store) forget(rel string) error {
	s.writing.Lock()
	defer s.writing.Unlock()
	if err := s.begin(place{dir: filepath.Dir(rel)}); err != nil {
		return err
	}
	// First, and whether or not there are bars: the first ones may be on their way.
	raised := s.raise(rel)
	s.prepare()
	path := filepath.Join(s.dir, rel)
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return raised
	}
	trash := s.trash()
	s.hold(path, true)
	err := s.disk.rename(path, trash)
	for base := range s.tails {
		if under(base, path) {
			delete(s.tails, base)
		}
	}
	s.mu.Lock()
	for base := range s.read {
		if under(base, path) {
			delete(s.read, base)
		}
	}
	s.idx.forget(rel, path)
	s.mu.Unlock()
	if err != nil {
		err = s.deleteInPlace(rel) // another process reads a file in it, on Windows
		s.release()
	} else {
		s.release()
		err = errors.Join(s.disk.syncDir(filepath.Dir(path)), s.disk.syncDir(s.dir), s.disk.removeAll(trash))
	}
	if err != nil {
		s.mu.Lock()
		s.recount = true
		s.mu.Unlock()
		return fmt.Errorf("the bar store couldn't delete all of %s: %w", rel, err)
	}
	return raised
}

// deleteInPlace deletes rel's parts one by one, and of each the .bin.gz first: alone, it would show the older
// of two bars. When one can't be deleted the rest goes all the same.
func (s *Store) deleteInPlace(rel string) error {
	var errs []error
	s.eachFile(func(p place, f fs.DirEntry) {
		if x, ext, ok := p.parse(f.Name()); ok && under(p.dir, rel) && (ext == rawExt || ext == gzExt) {
			errs = append(errs, s.removePart(filepath.Join(s.dir, p.dir), p.path(filepath.Join(s.dir, p.dir), x)))
		}
	})
	if err := errors.Join(errs...); err != nil {
		return err
	}
	return s.disk.removeAll(filepath.Join(s.dir, rel))
}

// removePart deletes a part's files. The .bin goes last and only when the disk knows that the .bin.gz is gone.
func (s *Store) removePart(dir, base string) error {
	err := s.disk.remove(base + gzExt)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if _, lerr := os.Lstat(base + rawExt); errors.Is(lerr, fs.ErrNotExist) {
		return nil
	}
	if err == nil {
		if err := s.disk.syncDir(dir); err != nil {
			return err
		}
	}
	if err := s.disk.remove(base + rawExt); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

var (
	trashName = regexp.MustCompile(`^\.trash-[0-9]+-[0-9]+$`)
	tempTail  = regexp.MustCompile(`^\.tmp-[0-9]+-[0-9]+$`)
)

// isTemp is whether a file in p's folder is one of the store's that was never finished.
func isTemp(p place, name string) bool {
	i := strings.LastIndex(name, tempMark)
	if i < 0 || !tempTail.MatchString(name[i:]) {
		return false
	}
	_, ext, ok := p.parse(name[:i])
	return name[:i] == beginsFile || ok && (ext == rawExt || ext == gzExt)
}
