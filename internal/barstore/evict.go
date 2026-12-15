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

// index is the size of every stored month and when it was last used (read or written), by its series' folder.
// The files keep the second as their time of change. A nil index takes every note and knows nothing.
type index struct {
	series map[string][]info // by place.dir, in order of months
	bad    map[string]int64  // files that were set aside, by path, and their sizes
	size   int64
	clean  bool // what crashes left was deleted when it was made
}

type info struct {
	month month
	size  int64
	used  int64 // Unix nanoseconds
}

func (x *index) find(dir string, m month) (int, bool) {
	return slices.BinarySearchFunc(x.series[dir], m, func(i info, m month) int { return cmp.Compare(i.month, m) })
}

// set notes a month's size, 0 for one that is gone.
func (x *index) set(dir string, m month, size, used int64) {
	if x == nil {
		return
	}
	i, ok := x.find(dir, m)
	list := x.series[dir]
	if ok {
		x.size -= list[i].size
	}
	x.size += size
	switch {
	case size == 0 && ok:
		list = slices.Delete(list, i, i+1)
	case size != 0 && ok:
		list[i] = info{m, size, used}
	case size != 0:
		list = slices.Insert(list, i, info{m, size, used})
	}
	if x.series[dir] = list; len(list) == 0 {
		delete(x.series, dir)
	}
}

func (x *index) setBad(name string, size int64) {
	if x != nil {
		x.size += size - x.bad[name]
		x.bad[name] = size
	}
}

func (x *index) use(dir string, m month, now int64) {
	if x == nil {
		return
	}
	if i, ok := x.find(dir, m); ok {
		x.series[dir][i].used = now
	}
}

func (x *index) used(dir string, m month) int64 {
	if x != nil {
		if i, ok := x.find(dir, m); ok {
			return x.series[dir][i].used
		}
	}
	return 0
}

// forget drops what is under rel, whose path is path.
func (x *index) forget(rel, path string) {
	if x == nil {
		return
	}
	for dir, list := range x.series {
		if within(dir, rel) {
			for _, i := range list {
				x.size -= i.size
			}
			delete(x.series, dir)
		}
	}
	for name, size := range x.bad {
		if within(name, path) {
			x.size -= size
			delete(x.bad, name)
		}
	}
}

// walk makes the index from the files there are. clean deletes what crashes left, which only a process that
// may write does.
func (s *Store) walk(clean bool) *index {
	x := &index{series: map[string][]info{}, bad: map[string]int64{}, clean: clean}
	drop := func(path string) {
		if clean {
			s.housekeep(s.disk.removeAll(path))
		}
	}
	for _, source := range list(s.dir) {
		if isTrash(source.Name()) {
			drop(filepath.Join(s.dir, source.Name()))
		}
	}
	s.eachFile(func(dir string, f fs.DirEntry) {
		path := filepath.Join(s.dir, dir, f.Name())
		if isTemp(f.Name()) {
			drop(path)
			return
		}
		m, ext, ok := parseFile(f.Name())
		if !ok || !f.Type().IsRegular() {
			return
		}
		st, err := f.Info()
		if err != nil {
			return // gone since
		}
		switch {
		case strings.Contains(ext, badMark):
			x.setBad(path, st.Size())
		case ext == rawExt || ext == gzExt:
			size, used := st.Size(), st.ModTime().UnixNano()
			if i, ok := x.find(dir, m); ok {
				size, used = size+x.series[dir][i].size, max(used, x.series[dir][i].used)
			}
			x.set(dir, m, size, used)
		}
	})
	return x
}

// eachFile calls fn with every file in a series' folder, and that folder below the store's.
func (s *Store) eachFile(fn func(dir string, f fs.DirEntry)) {
	for _, source := range list(s.dir) {
		if isTrash(source.Name()) {
			continue
		}
		for _, symbol := range list(filepath.Join(s.dir, source.Name())) {
			for _, interval := range list(filepath.Join(s.dir, source.Name(), symbol.Name())) {
				dir := filepath.Join(source.Name(), symbol.Name(), interval.Name())
				for _, f := range list(filepath.Join(s.dir, dir)) {
					fn(dir, f)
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
	x := s.walk(clean)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.idx = x
	for base, at := range s.read {
		rel, err := filepath.Rel(s.dir, base)
		if m, _, ok := parseFile(filepath.Base(base)); err == nil && ok {
			x.use(filepath.Dir(rel), m, at)
		}
	}
}

// prepare is run before every change: it deletes what crashes left and makes the index, once, and keeps the
// folder the owner's. The caller holds writing.
func (s *Store) prepare() {
	s.mu.Lock()
	ready := s.idx != nil && s.idx.clean
	s.mu.Unlock()
	if ready {
		return
	}
	if st, err := os.Stat(s.dir); err == nil && runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0 {
		os.Chmod(s.dir, 0o700)
	}
	s.reindex(true)
}

// Size is how many bytes the store's files have.
func (s *Store) Size() int64 {
	s.mu.Lock()
	ready := s.idx != nil
	s.mu.Unlock()
	if !ready {
		s.writing.Lock()
		s.mu.Lock()
		ready = s.idx != nil
		s.mu.Unlock()
		if !ready {
			s.reindex(false)
		}
		s.writing.Unlock()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.idx.size
}

// Evict looks through the whole folder, compresses the months that are over, and deletes the least recently
// used ones until the store is as small as its cap. Write keeps to the cap by itself; this is for a start, and
// for now and then.
func (s *Store) Evict() error {
	s.writing.Lock()
	defer s.writing.Unlock()
	if s.closed {
		return errClosed
	}
	s.flush()
	s.mu.Lock()
	s.idx = nil
	s.mu.Unlock()
	s.prepare()
	return errors.Join(s.compressAll(), s.evict())
}

// compressAll compresses every month that is over and has a raw file.
func (s *Store) compressAll() error {
	type job struct {
		p place
		m month
	}
	var jobs []job
	s.eachFile(func(dir string, f fs.DirEntry) {
		m, ext, ok := parseFile(f.Name())
		if !ok || ext != rawExt || (m+1).start() > s.now().Unix() {
			return
		}
		if p, ok := placeOf(s.disk, dir, filepath.Join(s.dir, dir, f.Name())); ok {
			jobs = append(jobs, job{p, m})
		}
	})
	var errs []error
	for _, j := range jobs {
		errs = append(errs, s.merge(j.p, filepath.Join(s.dir, j.p.dir), j.m))
	}
	return errors.Join(errs...)
}

// placeOf is the place of a series known only by its folder, with the key's hash from one of its files.
func placeOf(dk disk, dir, name string) (p place, ok bool) {
	f, err := dk.open(name)
	if err != nil {
		return p, false
	}
	defer f.Close()
	b := make([]byte, recordLen)
	if _, err := io.ReadFull(f, b); err != nil || [8]byte(b) != fileMagic {
		return p, false
	}
	p = place{dir: dir, id: [16]byte(b[24:40]), sec: seconds[filepath.Base(dir)]}
	return p, p.sec != 0
}

// evict deletes months, the least recently used first, until the store is within its cap. The last month
// stays, and so does one that is being read. Files that were set aside go before any month.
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
		return cmp.Or(cmp.Compare(a.used, b.used), cmp.Compare(a.month, b.month), cmp.Compare(a.dir, b.dir))
	})
	full := func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.idx.size > s.cap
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
		if err := s.drop(r.dir, r.month); err != nil {
			errs = append(errs, fmt.Errorf("%s of %s couldn't be evicted: %w", r.month, r.dir, err))
		}
	}
	return errors.Join(errs...)
}

// drop deletes a month unless it is being read. The .bin goes last and only when the disk knows that the
// .bin.gz is gone: alone, the .bin.gz would show the older of two bars.
func (s *Store) drop(rel string, m month) error {
	dir := filepath.Join(s.dir, rel)
	base := filepath.Join(dir, m.String())
	if !s.hold(base, false) {
		return nil
	}
	defer s.release()
	raw, err := s.stamp(base + rawExt)
	if err != nil {
		return err
	}
	delete(s.tails, base)
	err = s.disk.remove(base + gzExt)
	if gone := errors.Is(err, fs.ErrNotExist); err == nil || gone {
		err = nil
		if raw != (stamp{}) {
			if !gone {
				err = s.disk.syncDir(dir)
			}
			if err == nil {
				err = s.disk.remove(base + rawExt)
			}
		}
	}
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.idx.set(rel, m, 0, 0)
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
