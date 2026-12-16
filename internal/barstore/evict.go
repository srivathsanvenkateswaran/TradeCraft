package barstore

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// index is what every stored part takes on the disk and when it was last used (read or written), by its series'
// folder. The files keep the second as their time of change. A nil index takes every note and knows nothing.
type index struct {
	series map[string][]info // by place.dir, in order of parts
	bad    map[string]int64  // files that were set aside, by path, and their sizes
	size   int64
	clean  bool // what crashes left was deleted when it was made
}

type info struct {
	part part
	size int64
	used int64 // Unix nanoseconds
}

// onDisk is what a file of n bytes takes: disks give whole blocks, of 4 KB on nearly all of them.
func onDisk(n int64) int64 { return (n + 4095) &^ 4095 }

func (ix *index) find(dir string, x part) (int, bool) {
	return slices.BinarySearchFunc(ix.series[dir], x, func(i info, x part) int { return cmp.Compare(i.part, x) })
}

// set notes a part's size, 0 for one that is gone.
func (ix *index) set(dir string, x part, size, used int64) {
	if ix == nil {
		return
	}
	i, ok := ix.find(dir, x)
	list := ix.series[dir]
	if ok {
		ix.size -= list[i].size
	}
	ix.size += size
	switch {
	case size == 0 && ok:
		list = slices.Delete(list, i, i+1)
	case size != 0 && ok:
		list[i] = info{x, size, used}
	case size != 0:
		list = slices.Insert(list, i, info{x, size, used})
	}
	if ix.series[dir] = list; len(list) == 0 {
		delete(ix.series, dir)
	}
}

func (ix *index) setBad(name string, size int64) {
	if ix != nil {
		ix.size += size - ix.bad[name]
		ix.bad[name] = size
	}
}

func (ix *index) use(dir string, x part, now int64) {
	if ix == nil {
		return
	}
	if i, ok := ix.find(dir, x); ok {
		ix.series[dir][i].used = now
	}
}

func (ix *index) used(dir string, x part) int64 {
	if ix != nil {
		if i, ok := ix.find(dir, x); ok {
			return ix.series[dir][i].used
		}
	}
	return 0
}

// forget drops what is under rel, whose path is path.
func (ix *index) forget(rel, path string) {
	if ix == nil {
		return
	}
	for dir, list := range ix.series {
		if under(dir, rel) {
			for _, i := range list {
				ix.size -= i.size
			}
			delete(ix.series, dir)
		}
	}
	for name, size := range ix.bad {
		if under(name, path) {
			ix.size -= size
			delete(ix.bad, name)
		}
	}
}

// walk makes the index from the files there are. clean deletes what crashes left, which only a process that
// may write does: folders at the top that the store itself named as trash, and unfinished files by the names
// it gives them. Nothing else is touched, and no link is followed.
func (s *Store) walk(clean bool) *index {
	ix := &index{series: map[string][]info{}, bad: map[string]int64{}, clean: clean}
	if clean {
		for _, e := range list(s.dir) {
			path := filepath.Join(s.dir, e.Name())
			if e.IsDir() && trashName.MatchString(e.Name()) {
				s.housekeep(s.disk.removeAll(path))
			} else if rest, ok := strings.CutPrefix(e.Name(), forgetsFile); ok && e.Type().IsRegular() && tempTail.MatchString(rest) {
				s.housekeep(s.disk.remove(path))
			}
		}
	}
	s.eachFile(func(p place, f fs.DirEntry) {
		if !f.Type().IsRegular() {
			return
		}
		path := filepath.Join(s.dir, p.dir, f.Name())
		if isTemp(p, f.Name()) {
			if clean {
				s.housekeep(s.disk.remove(path))
			}
			return
		}
		x, ext, ok := p.parse(f.Name())
		if !ok {
			return
		}
		st, err := f.Info()
		if err != nil {
			return // gone since
		}
		switch {
		case strings.HasPrefix(ext, rawExt+badMark) || strings.HasPrefix(ext, gzExt+badMark):
			ix.setBad(path, onDisk(st.Size()))
		case ext == rawExt || ext == gzExt:
			size, used := onDisk(st.Size()), st.ModTime().UnixNano()
			if i, ok := ix.find(p.dir, x); ok {
				size, used = size+ix.series[p.dir][i].size, max(used, ix.series[p.dir][i].used)
			}
			ix.set(p.dir, x, size, used)
		}
	})
	return ix
}

// eachFile calls fn with every entry of every series' folder. It follows no links.
func (s *Store) eachFile(fn func(p place, f fs.DirEntry)) {
	for _, source := range list(s.dir) {
		if !source.IsDir() || strings.HasPrefix(source.Name(), ".") {
			continue
		}
		for _, symbol := range list(filepath.Join(s.dir, source.Name())) {
			if !symbol.IsDir() {
				continue
			}
			for _, interval := range list(filepath.Join(s.dir, source.Name(), symbol.Name())) {
				p, ok := folderPlace(filepath.Join(source.Name(), symbol.Name(), interval.Name()))
				if !ok || !interval.IsDir() {
					continue
				}
				for _, f := range list(filepath.Join(s.dir, p.dir)) {
					fn(p, f)
				}
			}
		}
	}
}

// list is the entries of a folder, none when path isn't one.
func list(path string) []fs.DirEntry {
	entries, _ := os.ReadDir(path)
	return entries
}

// reindex takes the walk's index in, with the reads since the files' times were set.
func (s *Store) reindex(clean bool) {
	ix := s.walk(clean)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.idx, s.recount = ix, false
	for base, at := range s.read {
		rel, err := filepath.Rel(s.dir, base)
		if err != nil {
			continue
		}
		if p, ok := folderPlace(filepath.Dir(rel)); ok {
			if x, _, ok := p.parse(filepath.Base(base)); ok {
				ix.use(p.dir, x, at)
			}
		}
	}
}

// prepare is run before every change: it deletes what crashes left and makes the index, once, and keeps the
// folder the owner's. The caller holds writing.
func (s *Store) prepare() {
	s.mu.Lock()
	ready := s.idx != nil && s.idx.clean && !s.recount
	s.mu.Unlock()
	if ready {
		return
	}
	if st, err := os.Stat(s.dir); err == nil && runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0 {
		os.Chmod(s.dir, 0o700)
	}
	s.reindex(true)
}

// Size is what the store's bars take on the disk, in whole blocks.
func (s *Store) Size() int64 {
	size := func() (int64, bool) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.idx == nil {
			return 0, false
		}
		return s.idx.size, true
	}
	n, ok := size()
	if !ok {
		s.writing.Lock()
		defer s.writing.Unlock()
		if n, ok = size(); !ok {
			s.reindex(false)
			n, _ = size()
		}
	}
	return n
}

// Evict looks through the whole folder, compresses the parts that are over, and when the store is over its
// cap deletes the least recently used ones. Keep keeps to the cap by itself; this is for a start, and for now
// and then.
func (s *Store) Evict() error {
	s.writing.Lock()
	defer s.writing.Unlock()
	if err := s.writable(); err != nil {
		return err
	}
	if err := s.seeForgets(); err != nil {
		return err
	}
	s.flush()
	s.mu.Lock()
	s.recount = true
	s.mu.Unlock()
	s.prepare()
	return errors.Join(s.compressAll(), s.evict())
}

// compressAll compresses every part that is over and has a raw file.
func (s *Store) compressAll() error {
	type job struct {
		p place
		x part
	}
	var jobs []job
	s.eachFile(func(p place, f fs.DirEntry) {
		x, ext, ok := p.parse(f.Name())
		if !ok || ext != rawExt || !f.Type().IsRegular() || p.start(x+1) > s.now().Unix() {
			return
		}
		if s.readID(&p, filepath.Join(s.dir, p.dir, f.Name())) {
			jobs = append(jobs, job{p, x})
		}
	})
	var errs []error
	for _, j := range jobs {
		errs = append(errs, s.merge(j.p, filepath.Join(s.dir, j.p.dir), j.x, false))
	}
	return errors.Join(errs...)
}

// readID gives p, known by its folder, the key's hash from one of its files.
func (s *Store) readID(p *place, name string) bool {
	f, err := s.disk.open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, recordLen)
	if _, err := io.ReadFull(f, b); err != nil || [8]byte(b) != fileMagic {
		return false
	}
	p.id = [16]byte(b[24:40])
	return true
}

// evict deletes parts when the store is over its cap, the least recently used first, until it has a twentieth
// of the cap to spare: looking for them takes a while where there are many, and so isn't done at every write.
// The last part used stays, and so does one that is being read. Files that were set aside go before any part.
func (s *Store) evict() error {
	s.mu.Lock()
	if s.idx.size <= s.cap {
		s.mu.Unlock()
		return nil
	}
	bad := make([]string, 0, len(s.idx.bad))
	for name := range s.idx.bad {
		bad = append(bad, name)
	}
	type ref struct {
		dir string
		info
	}
	var refs []ref
	for dir, list := range s.idx.series {
		for _, i := range list {
			refs = append(refs, ref{dir, i})
		}
	}
	s.mu.Unlock()
	slices.Sort(bad)
	slices.SortFunc(refs, func(a, b ref) int {
		return cmp.Or(cmp.Compare(a.used, b.used), cmp.Compare(a.part, b.part), cmp.Compare(a.dir, b.dir))
	})
	full := func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.idx.size > s.cap-s.cap/20
	}
	var errs []error
	for _, name := range bad {
		if !full() {
			return errors.Join(errs...)
		}
		if err := s.disk.remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
			continue
		}
		s.mu.Lock()
		s.idx.setBad(name, 0)
		delete(s.idx.bad, name)
		s.mu.Unlock()
	}
	for _, r := range refs[:max(len(refs)-1, 0)] {
		if !full() {
			break
		}
		if err := s.drop(r.dir, r.part); err != nil {
			errs = append(errs, fmt.Errorf("a part of %s couldn't be evicted: %w", r.dir, err))
		}
	}
	return errors.Join(errs...)
}

// drop deletes a part unless it is being read.
func (s *Store) drop(rel string, x part) error {
	p, ok := folderPlace(rel)
	if !ok {
		return nil
	}
	if err := s.own(rel); err != nil {
		return err
	}
	dir := filepath.Join(s.dir, rel)
	base := p.path(dir, x)
	if !s.hold(base, false) {
		return nil
	}
	defer s.release()
	delete(s.tails, base)
	if err := s.removePart(dir, base); err != nil {
		return err
	}
	s.mu.Lock()
	s.idx.set(rel, x, 0, 0)
	delete(s.read, base)
	s.mu.Unlock()
	// Folders that this left empty go too; the first that isn't empty ends it.
	for d := dir; d != s.dir && len(list(d)) == 0; d = filepath.Dir(d) {
		if s.disk.remove(d) != nil {
			break
		}
	}
	return nil
}

// flush puts the times of reading on the files. The caller holds writing.
func (s *Store) flush() {
	s.flushed = s.now()
	s.mu.Lock()
	read := s.read
	s.read = map[string]int64{}
	s.mu.Unlock()
	for base, at := range read {
		t := time.Unix(0, at)
		// The month's time is the later of its files'. Both, so that neither's deletion loses it.
		s.disk.touch(base+gzExt, t)
		s.disk.touch(base+rawExt, t)
		if tl := s.tails[base]; tl != nil {
			tl.raw, _ = s.stamp(base + rawExt)
			tl.gz, _ = s.stamp(base + gzExt)
		}
	}
}

// SetCap changes the size the store is kept to, from the next write on: the user's own size from Settings
// (settings.barStoreGB). A size that is none leaves it as it is.
func (s *Store) SetCap(capBytes int64) {
	if capBytes <= 0 {
		return
	}
	s.mu.Lock()
	s.cap = capBytes
	s.mu.Unlock()
}

// Cap is the size the store is kept to.
func (s *Store) Cap() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cap
}
