package barstore

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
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

// begins is the stored begin, 0 for none or one that can't be read. The caller has pinned the file or holds
// writing.
func (s *Store) begins(p place) int64 {
	if s.own(p.dir) != nil {
		return 0
	}
	f, err := s.disk.open(filepath.Join(s.dir, p.dir, beginsFile))
	if err != nil {
		return 0
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, recordLen+1))
	if err != nil || len(b) != recordLen {
		return 0
	}
	if t := int64(le.Uint64(b[16:])); string(b) == string(beginsRow(p, t)) {
		return t
	}
	return 0
}

// Begins is the time before which k's source has no bars, as SetBegins was told, or 0.
func (s *Store) Begins(k Key) int64 {
	p, err := k.place()
	if err != nil {
		return 0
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
// So what providers.ranOut reports isn't enough by itself. A begin that comes after a stored bar, or after a
// time that the store knows about and a gap, is refused. Keep forgets a begin when an older bar comes, and
// ClearBegins a source's begins when the user's plan changes. t is the ticket of the Read from before the
// source was asked, as Keep's.
func (s *Store) SetBegins(k Key, begin int64, t Ticket) error {
	p, err := k.place()
	if err != nil {
		return err
	}
	if begin == 0 || begin < firstTime || begin > s.now().Unix() {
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
	if s.begins(p) == begin {
		return nil
	}
	before, _ := s.load(p, math.MinInt64, begin, scan{from: math.MinInt64, to: begin})
	var spans []span
	for _, d := range before {
		if len(d.bars) > 0 {
			return fmt.Errorf("%s doesn't begin at %d: there is a bar at %d", p.dir, begin, d.bars[0].Time)
		}
		spans = append(spans, d.spans...)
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

// setBegins writes the begin, or with 0 deletes it.
func (s *Store) setBegins(p place, t int64) error {
	dir := filepath.Join(s.dir, p.dir)
	name := filepath.Join(dir, beginsFile)
	if t != 0 {
		if err := s.makeDir(dir); err != nil {
			return err
		}
	}
	s.hold(name, true)
	defer s.release()
	var err error
	if t == 0 {
		if err = s.disk.remove(name); errors.Is(err, fs.ErrNotExist) {
			return nil
		}
	} else {
		err = s.replace(name, func(w io.Writer) error { _, err := w.Write(beginsRow(p, t)); return err })
	}
	if err != nil {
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
			errs = append(errs, s.setBegins(p, 0))
		}
	})
	return errors.Join(errs...)
}

// ---------- tickets ----------

// forgetsFile has a new text after every Forget, so that a process that asked a source while another one
// forgot it (the command line removing a key) knows when it has the lock.
const forgetsFile = ".forgets"

// gen is how often p was forgotten, by itself or with others.
func (s *Store) gen(p place) uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	symbol := filepath.Dir(p.dir)
	return s.gens[""] + s.gens[filepath.Dir(symbol)] + s.gens[symbol]
}

// raise makes every ticket for what is in dir void, here and in other processes. The caller holds writing.
func (s *Store) raise(dir string) error {
	s.mu.Lock()
	s.gens[dir]++
	s.mu.Unlock()
	if _, err := os.Stat(s.dir); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	b := make([]byte, 16)
	rand.Read(b)
	text := hex.EncodeToString(b)
	err := s.replace(filepath.Join(s.dir, forgetsFile), func(w io.Writer) error { _, err := io.WriteString(w, text); return err })
	if err == nil {
		s.epoch = text
		err = s.disk.syncDir(s.dir)
	}
	return err
}

func (s *Store) readEpoch() (string, error) {
	b, err := os.ReadFile(filepath.Join(s.dir, forgetsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return string(b), err
}

// seeForgets makes all tickets void when another process forgot something since this one last looked. The
// caller holds writing.
func (s *Store) seeForgets() error {
	text, err := s.readEpoch()
	if err != nil || text == s.epoch {
		return err
	}
	s.epoch = text
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gens[""]++
	s.recount = true
	return nil
}

// ---------- forgetting ----------

// trashMark starts the name of a folder that is being deleted. No source's folder starts so.
const trashMark = ".trash-"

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

func (s *Store) forget(rel string) error {
	s.writing.Lock()
	defer s.writing.Unlock()
	if err := s.begin(place{dir: filepath.Dir(rel)}); err != nil {
		return err
	}
	// First, and whether or not there are bars: the first ones may be on their way.
	raised := s.raise(rel)
	if _, err := os.Lstat(s.dir); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	s.prepare()
	path := filepath.Join(s.dir, rel)
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return raised
	}
	trash := filepath.Join(s.dir, fmt.Sprintf("%s%d-%d", trashMark, s.now().UnixNano(), tempSeq.Add(1)))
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
