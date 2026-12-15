package state

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"syscall"
)

// A page numbers its patches, 1, 2, 3 and so on for as long as it lives, and the store remembers which of
// them it took. So a page whose patch got no answer need not guess whether it arrived: it asks, with the
// next number, and the store's answer says so (Taken).
//
// The store takes a sender's patches in the order of their numbers and no other: one with a number that
// isn't higher than the highest it has seen from that sender is refused (ErrLate), taken or not. A page
// that sends a second patch while the first has no answer puts into it all that the first had, so nothing is
// lost when the second is taken first and the first is refused, and the question, which has a number too,
// ends the doubt about every earlier patch: one that is still on its way will be refused.
//
// What such a second patch must say depends on whether the first was taken: a field that the page set in
// the first and took back since has to be set back only then. The page doesn't know, and the store does,
// so the patch comes with one body for each case, under "after":
//
//	{"tally":"b", "after":{"7":{"tally":"b","settingsChanged":{"theme":null}}}}
//
// is {"tally":"b"} when the store didn't take number 7 of this sender, and the object under "7" when it
// did. With several numbers, the highest one that was taken counts.
//
// The numbers are kept beside the state, in TakenFile, so that a store that is started again still knows
// them. The file is on the disk, and the folder with its name, before the patch is answered. Only a process that ends between writing the state and writing them leaves a patch that was taken
// and isn't known to be; a page that asks is then told that nothing is known of it (Taken.Unknown).

// TakenFile is the file with the numbers of the patches that the store took, by sender.
const TakenFile = "state.taken.json"

// ErrLate is PatchBy's error for a patch whose number isn't higher than the highest that the store has seen
// from its sender. Nothing is applied.
var ErrLate = errors.New("a later change from the same page came first")

// Taken is what the store knows of one sender's patches.
type Taken struct {
	// From is the lowest number that the store knows about. Of a lower one it can't say whether it was
	// taken: by a process that ended before it could write that down, or longer ago than the store remembers.
	From uint64 `json:"from"`
	// Top is the highest number that the store has seen. A patch with a number up to Top that isn't among
	// Patches wasn't taken and won't be.
	Top     uint64       `json:"top"`
	Patches []TakenPatch `json:"patches"` // the ones that were taken, from From on, lowest first
	// Unknown is a pair of numbers between which the store doesn't know either: the first is the last
	// number that a store before this one noted, and the second the first that this one saw. A patch in
	// between may have been taken by a process that ended before it noted that.
	Unknown [2]uint64 `json:"unknown"`
}

// A TakenPatch is one patch that the store took.
type TakenPatch struct {
	N uint64 `json:"n"`
	// Dropped has the ids of the layouts whose edit in the patch was dropped, because the layout had been
	// deleted (see withBases).
	Dropped []string `json:"dropped,omitempty"`
	// Made has the ids of the layouts that the store made by itself when it took the patch: the charts of
	// a state without layouts, kept as a layout when the patch brought the first ones. The sender hears of
	// no event for them, which has its own origin.
	Made []string `json:"made,omitempty"`
}

// Took reports whether the store took the patch with this number, and whether it knows.
func (t Taken) Took(n uint64) (took, known bool) {
	if n < t.From || n > t.Top || n > t.Unknown[0] && n < t.Unknown[1] {
		return false, false
	}
	return slices.ContainsFunc(t.Patches, func(p TakenPatch) bool { return p.N == n }), true
}

const (
	takenKept   = 32  // patches remembered for a sender
	sendersKept = 256 // senders remembered, the ones that sent last
	casesMost   = 8   // bodies under "after"
	keyAfter    = "after"
)

// ledger is the Taken of every sender that the store remembers, and the order in which they last sent.
type ledger struct {
	by     map[string]*Taken
	recent []string // oldest first
	// old has the senders that were read from the file and haven't sent since. The numbers between such a
	// sender's last and its next are Taken.Unknown.
	old map[string]bool
}

func readLedger(file string) *ledger {
	l := &ledger{by: map[string]*Taken{}, old: map[string]bool{}}
	var stored struct {
		Senders []struct {
			ID string `json:"id"`
			Taken
		} `json:"senders"`
	}
	if b, err := os.ReadFile(file); err == nil && json.Unmarshal(b, &stored) == nil {
		for _, s := range stored.Senders {
			t := s.Taken
			l.by[s.ID] = &t
			l.recent = append(l.recent, s.ID)
			l.old[s.ID] = true
		}
	}
	return l
}

func (l *ledger) write(file string) {
	type sender struct {
		ID string `json:"id"`
		Taken
	}
	out := struct {
		Senders []sender `json:"senders"`
	}{}
	for _, id := range l.recent {
		out.Senders = append(out.Senders, sender{id, *l.by[id]})
	}
	b, _ := json.Marshal(out) // no error: numbers and strings
	// On the disk before the patch is answered, as the state is (writeNew), and then the folder, which
	// has the new names of both: numbers that a power cut leaves older than the state are numbers that
	// the store doesn't know after all.
	tmp := file + "." + strconv.Itoa(os.Getpid()) + ".tmp"
	err := writeNew(tmp, b, os.O_TRUNC)
	if err == nil {
		err = renameSoon(tmp, file)
	}
	if err != nil {
		os.Remove(tmp)
		log.Printf("couldn't write %s: %v. A page whose change got no answer may send it again after a restart", filepath.Base(file), err)
		return
	}
	// The file is written. A folder that can't be synced leaves it so, and only a power cut could still
	// take its new name back.
	if err := syncFolder(filepath.Dir(file)); err != nil {
		log.Printf("couldn't sync the folder of %s: %v. It is written, and a power cut right now could leave an older one", filepath.Base(file), err)
	}
}

// syncFolder waits until the disk has the folder's names, after a rename in it. Windows has no such call,
// and some network and FUSE folders can't and say so.
func syncFolder(dir string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := syncFile(f); err != nil && !errors.Is(err, errors.ErrUnsupported) && !errors.Is(err, syscall.EINVAL) {
		return err
	}
	return nil
}

// seen notes a patch's number. The error is ErrLate.
func (l *ledger) seen(sender string, n uint64) (*Taken, error) {
	t := l.by[sender]
	l.recent = append(slices.DeleteFunc(l.recent, func(id string) bool { return id == sender }), sender)
	if t == nil {
		t = &Taken{From: n, Top: n}
		l.by[sender] = t
		if len(l.recent) > sendersKept {
			delete(l.by, l.recent[0])
			delete(l.old, l.recent[0])
			l.recent = l.recent[1:]
		}
		return t, nil
	}
	if n <= t.Top {
		return t, ErrLate
	}
	if l.old[sender] {
		delete(l.old, sender)
		if n > t.Top+1 {
			if t.Unknown[1] <= t.From {
				t.Unknown[0] = t.Top
			}
			t.Unknown[1] = n
		}
	}
	t.Top = n
	return t, nil
}

// took notes that the patch with the number that was seen last was taken.
func (t *Taken) took(dropped, made []string) {
	t.Patches = append(slices.Clip(t.Patches), TakenPatch{t.Top, dropped, made})
	if len(t.Patches) > takenKept {
		t.Patches = slices.Clone(t.Patches[len(t.Patches)-takenKept:])
		t.From = t.Patches[0].N
	}
}

func (t *Taken) clone() Taken {
	if t == nil {
		return Taken{}
	}
	return Taken{t.From, t.Top, slices.Clone(t.Patches), t.Unknown}
}

// TakenOf is what the store knows of a sender's patches.
func (s *Store) TakenOf(client string) Taken {
	s.writing.Lock()
	defer s.writing.Unlock()
	return s.taken.by[client].clone()
}

// CaseOf is the body of a patch that the store applies when it knows taken of the patch's sender: the
// patch without "after", or one of the bodies under it.
func CaseOf(patch map[string]json.RawMessage, taken Taken) map[string]json.RawMessage {
	return caseOf(patch, &taken)
}

// caseOf is the body of a patch for what the store took of its sender: the object under the highest number
// of "after" that was taken, or the patch without "after".
func caseOf(patch map[string]json.RawMessage, t *Taken) map[string]json.RawMessage {
	after, ok := patch[keyAfter]
	if !ok {
		return patch
	}
	var cases map[string]map[string]json.RawMessage
	json.Unmarshal(after, &cases) // checkCases has read it
	best, body := uint64(0), map[string]json.RawMessage(nil)
	for k, c := range cases {
		n, _ := strconv.ParseUint(k, 10, 64)
		if took, _ := t.clone().Took(n); took && n >= best {
			best, body = n, c
		}
	}
	if body != nil {
		return body
	}
	out := map[string]json.RawMessage{}
	for k, v := range patch {
		if k != keyAfter {
			out[k] = v
		}
	}
	return out
}

// checkCases is checkPatch for a patch and the bodies under its "after".
func checkCases(by Sender, patch map[string]json.RawMessage) error {
	after, ok := patch[keyAfter]
	if !ok {
		return checkPatch(patch)
	}
	bad := func(why string) error { return errors.Join(ErrBadPatch, errors.New(`"after" `+why)) }
	if by.Client == "" || by.Number == 0 {
		return bad("comes from a sender without a number")
	}
	var cases map[string]map[string]json.RawMessage
	if json.Unmarshal(after, &cases) != nil || len(cases) > casesMost {
		return bad("isn't an object of a few patches")
	}
	rest := map[string]json.RawMessage{}
	for k, v := range patch {
		if k != keyAfter {
			rest[k] = v
		}
	}
	// What the copies stand for is counted over all the bodies: the store reads every one of them, whichever
	// it applies.
	unpacked := new(int)
	for k, c := range cases {
		if n, err := strconv.ParseUint(k, 10, 64); err != nil || n == 0 || n >= by.Number || strconv.FormatUint(n, 10) != k {
			return bad("has " + strconv.Quote(k) + ", which is no earlier number")
		}
		if _, nested := c[keyAfter]; nested || c == nil {
			return bad("has a patch that is none")
		}
		if err := checkPatchWithin(c, unpacked); err != nil {
			return err
		}
	}
	return checkPatchWithin(rest, unpacked)
}

// madeLayouts is the ids of the layouts that written has and that neither parts, the state before the patch,
// nor the patch has.
func madeLayouts(parts, patch, written map[string]json.RawMessage) (ids []string) {
	keys, _, ok := objectOf(written["layouts"])
	if !ok {
		return nil
	}
	_, had, _ := objectOf(parts["layouts"])
	_, sent, _ := objectOf(patch["layouts"])
	for _, id := range keys {
		_, a := had[id]
		_, b := sent[id]
		if !a && !b {
			ids = append(ids, id)
		}
	}
	return ids
}

// droppedLayouts is the ids of the layouts whose edit in a patch is dropped when the patch is merged into
// parts: they come with the copy they are an edit of, which isn't null, and the state doesn't have them.
func droppedLayouts(parts, patch map[string]json.RawMessage) (ids []string) {
	keys, sent, ok := objectOf(patch["layouts"])
	_, from, known := objectOf(patch[keyLayoutsFrom])
	if !ok || !known {
		return nil
	}
	_, has, _ := objectOf(parts["layouts"])
	for _, id := range keys {
		list, ok := elements(from[id])
		if _, there := has[id]; there || !ok || string(sent[id]) == "null" {
			continue
		}
		if !slices.ContainsFunc(list, func(b json.RawMessage) bool { return string(b) == "null" }) {
			ids = append(ids, id)
		}
	}
	return ids
}
