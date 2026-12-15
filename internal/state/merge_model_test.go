package state

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"sort"
	"testing"
)

// A second way to say what MergeLayout does, written by a reviewer of it without its code: a layout as
// maps, and the merge as a rule on each key of them. Random edits on both sides of a random layout must
// merge to what the rule says.

// modelCopy is a working copy: its plain fields by key (the sync switches have an S in front), its charts'
// fields and their own drawings by id, and the layout's drawings by symbol and id. A drawing is its id and
// a number that an edit changes.
type modelCopy struct {
	F  map[string]string
	P  []map[string]string
	PD []map[string]int
	LD map[string]map[string]int
}

// modelLayout is a layout: its name, its saved copy and its draft.
type modelLayout struct {
	name  string
	saved modelCopy
	draft *modelCopy
}

func (w modelCopy) clone() modelCopy {
	b, _ := json.Marshal(w)
	var out modelCopy
	json.Unmarshal(b, &out)
	return out
}

func modelDrawings(m map[string]int) []any {
	ids := make([]string, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := []any{}
	for _, id := range ids {
		out = append(out, map[string]any{"id": id, "c": m[id]})
	}
	return out
}

func (w modelCopy) object() map[string]any {
	out := map[string]any{}
	sync := map[string]any{"symbol": true}
	for k, v := range w.F {
		if k[0] == 'S' {
			sync[k] = v
		} else {
			out[k] = v
		}
	}
	out["sync"] = sync
	panes := []any{}
	for i, p := range w.P {
		pane := map[string]any{"drawings": modelDrawings(w.PD[i])}
		for k, v := range p {
			pane[k] = v
		}
		panes = append(panes, pane)
	}
	out["panes"] = panes
	by := map[string]any{}
	for sym, m := range w.LD {
		by[sym] = modelDrawings(m)
	}
	out["drawings"] = by
	return out
}

func (l modelLayout) json() json.RawMessage {
	out := l.saved.object()
	out["name"] = l.name
	if l.draft != nil {
		out["draft"] = l.draft.object()
	}
	b, _ := json.Marshal(out)
	return b
}

func (l *modelLayout) working() *modelCopy {
	if l.draft != nil {
		return l.draft
	}
	return &l.saved
}

func (l modelLayout) clone() modelLayout {
	out := modelLayout{name: l.name, saved: l.saved.clone()}
	if l.draft != nil {
		d := l.draft.clone()
		out.draft = &d
	}
	return out
}

var (
	modelFields     = []string{"layout", "active", "splits", "Sint", "Stime"}
	modelPaneFields = []string{"symbol", "tf", "look", "zz"}
)

// modelEdit is one random edit of a layout by side, whose values have n, which it counts up.
func modelEdit(r *rand.Rand, l *modelLayout, drafts bool, side string, n *int) {
	if drafts && r.IntN(4) == 0 { // save or discard
		if l.draft != nil {
			if r.IntN(2) == 0 {
				l.saved = *l.draft
			}
			l.draft = nil
		}
		return
	}
	if drafts && l.draft == nil && r.IntN(2) == 0 {
		d := l.saved.clone()
		l.draft = &d
	}
	w := l.working()
	*n++
	v := fmt.Sprint(side, *n)
	switch r.IntN(8) {
	case 0:
		l.name = v
	case 1:
		w.F[modelFields[r.IntN(len(modelFields))]] = v
	case 2:
		delete(w.F, modelFields[r.IntN(len(modelFields))])
	case 3:
		w.P[r.IntN(len(w.P))][modelPaneFields[r.IntN(4)]] = v
	case 4:
		delete(w.P[r.IntN(len(w.P))], modelPaneFields[r.IntN(4)])
	case 5:
		w.P, w.PD = append(w.P, map[string]string{"symbol": v}), append(w.PD, map[string]int{})
	default:
		var m map[string]int
		if r.IntN(2) == 0 {
			m = w.PD[r.IntN(len(w.PD))]
		} else {
			m = w.LD[[]string{"X", "Y"}[r.IntN(2)]]
		}
		ids := make([]string, 0, len(m))
		for id := range m {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		switch {
		case r.IntN(2) == 0 || len(ids) == 0:
			m[v] = *n
		case r.IntN(2) == 0:
			m[ids[r.IntN(len(ids))]] = *n
		default:
			delete(m, ids[r.IntN(len(ids))])
		}
	}
}

// modelMerge is the rule for one map: a key that the writer changed, added or removed is the writer's, and
// any other is theirs.
func modelMerge[V comparable](base, mine, theirs map[string]V) map[string]V {
	out := map[string]V{}
	keys := map[string]bool{}
	for _, m := range []map[string]V{base, mine, theirs} {
		for k := range m {
			keys[k] = true
		}
	}
	for k := range keys {
		b, inBase := base[k]
		m, inMine := mine[k]
		t, inTheirs := theirs[k]
		if inBase == inMine && b == m {
			if inTheirs {
				out[k] = t
			}
		} else if inMine {
			out[k] = m
		}
	}
	return out
}

// modelMergeCopies is the rule for a working copy.
func modelMergeCopies(base, mine, theirs modelCopy) modelCopy {
	out := modelCopy{F: modelMerge(base.F, mine.F, theirs.F), LD: map[string]map[string]int{}}
	for _, sym := range []string{"X", "Y"} {
		out.LD[sym] = modelMerge(base.LD[sym], mine.LD[sym], theirs.LD[sym])
	}
	at := func(w modelCopy, i int) (map[string]string, map[string]int) {
		if i < len(w.P) {
			return w.P[i], w.PD[i]
		}
		return nil, nil
	}
	n := min(len(mine.P), len(theirs.P))
	for _, side := range []modelCopy{mine, theirs} {
		for i := range side.P {
			if i >= len(base.P) || !reflect.DeepEqual(side.P[i], base.P[i]) || !reflect.DeepEqual(side.PD[i], base.PD[i]) {
				n = max(n, i+1)
			}
		}
	}
	for i := range n {
		bp, bd := at(base, i)
		mp, md := at(mine, i)
		tp, td := at(theirs, i)
		switch {
		case i < len(mine.P) && i < len(theirs.P):
			out.P, out.PD = append(out.P, modelMerge(bp, mp, tp)), append(out.PD, modelMerge(bd, md, td))
		case i < len(mine.P):
			out.P, out.PD = append(out.P, mp), append(out.PD, md)
		default:
			out.P, out.PD = append(out.P, tp), append(out.PD, td)
		}
	}
	return out
}

// modelNorm is a value with its lists of drawings as sets by id and without its empty lists, whose
// presence the model doesn't say.
func modelNorm(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, e := range x {
			if l, ok := e.([]any); ok && len(l) == 0 {
				continue
			}
			out[k] = modelNorm(e)
		}
		return out
	case []any:
		if len(x) > 0 {
			if d, ok := x[0].(map[string]any); ok && d["id"] != nil {
				out := map[string]any{}
				for _, e := range x {
					id := e.(map[string]any)["id"].(string)
					if out[id] != nil {
						out["twice "+id] = 1
					}
					out[id] = e
				}
				return out
			}
		}
		out := []any{}
		for _, e := range x {
			out = append(out, modelNorm(e))
		}
		return out
	}
	return v
}

func modelRead(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("%s: %v", b, err)
	}
	return modelNorm(out).(map[string]any)
}

// modelWorking is a read layout's working copy.
func modelWorking(o map[string]any) map[string]any {
	if d, ok := o["draft"].(map[string]any); ok {
		o = d
	}
	delete(o, "name")
	delete(o, "draft")
	return o
}

func modelStart() modelLayout {
	return modelLayout{name: "a", saved: modelCopy{
		F:  map[string]string{"layout": "s", "active": "0", "Sint": "x"},
		P:  []map[string]string{{"symbol": "A", "tf": "1h"}, {"symbol": "B"}},
		PD: []map[string]int{{"p1": 1}, {}},
		LD: map[string]map[string]int{"X": {"x1": 1, "x2": 1}, "Y": {}},
	}}
}

func TestMergeLayoutIsWhatTheModelSays(t *testing.T) {
	seeds := uint64(4000)
	if testing.Short() {
		seeds = 500
	}
	for _, drafts := range []bool{false, true} {
		differ, unruled := 0, 0
		for seed := range seeds {
			r := rand.New(rand.NewPCG(seed, 5))
			n := 0
			base := modelStart()
			for range r.IntN(3) {
				modelEdit(r, &base, drafts, "b", &n)
			}
			mine, theirs := base.clone(), base.clone()
			for range r.IntN(4) {
				modelEdit(r, &mine, drafts, "m", &n)
			}
			for range r.IntN(4) {
				modelEdit(r, &theirs, drafts, "t", &n)
			}
			got, ok := MergeLayout(base.json(), mine.json(), theirs.json())
			if !ok {
				t.Fatal("nothing was merged")
			}
			read := modelRead(t, got)
			wantName := theirs.name
			if mine.name != base.name {
				wantName = mine.name
			}
			if read["name"] != wantName {
				t.Fatalf("seed %d: the name is %v, want %v", seed, read["name"], wantName)
			}
			want := modelRead(t, modelLayout{saved: modelMergeCopies(*base.working(), *mine.working(), *theirs.working())}.json())
			if reflect.DeepEqual(modelWorking(read), modelWorking(want)) {
				continue
			}
			// The model has no rule for a draft that one side saved or discarded while the other went on
			// with it, nor for two saves: mergeDraft's are tested by name.
			savedMine, savedTheirs := !reflect.DeepEqual(base.saved, mine.saved), !reflect.DeepEqual(base.saved, theirs.saved)
			if base.draft != nil && (mine.draft == nil || theirs.draft == nil || savedMine || savedTheirs) {
				unruled++
				continue
			}
			if differ++; differ < 4 {
				t.Errorf("seed %d, drafts %v\n base   %s\n mine   %s\n theirs %s\n is     %s\n want   %v", seed, drafts, base.json(), mine.json(), theirs.json(), got, want)
			}
		}
		if differ > 0 || unruled > int(seeds)/20 {
			t.Errorf("drafts %v: %d of %d merges aren't the model's, and %d have no rule in it", drafts, differ, seeds, unruled)
		}
	}
}

// A layout and its copies as a PATCH has them (PackLayout) merge to what the whole ones merge to, with one
// copy and with several, with drafts and without: what is left out is never taken for a change.
func TestAPackedLayoutMergesAsTheWholeOne(t *testing.T) {
	seeds := uint64(4000)
	if testing.Short() {
		seeds = 500
	}
	for seed := range seeds {
		r := rand.New(rand.NewPCG(seed, 11))
		drafts := seed%2 == 1
		n := 0
		base := modelStart()
		for range r.IntN(3) {
			modelEdit(r, &base, drafts, "b", &n)
		}
		// The copies: the layout before the writer's edits, and after some of them.
		mine, theirs := base.clone(), base.clone()
		copies := []json.RawMessage{base.json()}
		for range r.IntN(3) {
			for range 1 + r.IntN(2) {
				modelEdit(r, &mine, drafts, "m", &n)
			}
			copies = append(copies, mine.json())
		}
		for range r.IntN(3) {
			modelEdit(r, &mine, drafts, "m", &n)
		}
		switch r.IntN(4) {
		case 0:
			theirs = mine.clone() // one of the writer's PATCHes arrived, and something was done since
		case 1: // nothing happened elsewhere
		}
		for range r.IntN(4) {
			modelEdit(r, &theirs, drafts, "t", &n)
		}
		layout, packed := PackLayout(mine.json(), copies)
		for _, under := range []bool{false, true} {
			merge := MergeLayouts
			if under {
				merge = MergeLayoutsUnder
			}
			want, ok := merge(copies, mine.json(), theirs.json())
			if !ok {
				t.Fatal("nothing was merged")
			}
			whole := make([]json.RawMessage, len(packed))
			for i, c := range packed {
				var err error
				if whole[i], err = unpackCopy(readNode(c), readNode(layout)); err != nil {
					t.Fatalf("seed %d: %v", seed, err)
				}
			}
			got, ok := merge(whole, layout, theirs.json())
			if same, err := SameJSON(got, want); !ok || err != nil || !same {
				t.Fatalf("seed %d, under %v\n copies %s\n mine   %s\n theirs %s\n packed %s with %s\n is     %s\n want   %s", seed, under, copies, mine.json(), theirs.json(), layout, packed, got, want)
			}
		}
	}
}

// sameValueByText is sameValue as it was before values were read once, to compare with.
func sameValueByText(a, b json.RawMessage) bool {
	if x, ok := members(a); ok {
		y, ok := members(b)
		if !ok || len(x) != len(y) {
			return false
		}
		inB := make(map[string]json.RawMessage, len(y))
		for _, m := range y {
			inB[m.key] = m.value
		}
		for _, m := range x {
			if v, ok := inB[m.key]; !ok || !sameValueByText(m.value, v) {
				return false
			}
		}
		return true
	}
	if a[0] == '[' && b[0] == '[' {
		var x, y []json.RawMessage
		if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !sameValueByText(x[i], y[i]) {
				return false
			}
		}
		return true
	}
	if a[0] == '"' && b[0] == '"' {
		return unquote(a) == unquote(b)
	}
	if x, ok := readFloat(a); ok {
		y, ok := readFloat(b)
		return ok && x == y
	}
	return string(a) == string(b)
}

// Reading a value once gives what reading it level by level gave: the same values are the same.
func TestSameValueReadsAsBefore(t *testing.T) {
	leaves := []string{`1`, `1.0`, `1e0`, `-0`, `0`, `10000000000000000000000000000000000000000`, `1e999`, `"a"`, `"a"`, `"\ud83d"`, `"😀"`, `"😀"`,
		`true`, `false`, `null`, `""`, `"\\"`, `"\""`, `[]`, `{}`, `[1]`, `{"a":1}`, `{"a":1,"a":2}`, `{"a":2}`, `{"a":2}`, `[ 1 , 2 ]`, `[1,2]`, `{ "k" : [ ] }`, `{"k":[]}`}
	var value func(r *rand.Rand, depth int) string
	value = func(r *rand.Rand, depth int) string {
		switch k := r.IntN(6); {
		case depth == 0 || k < 3:
			return leaves[r.IntN(len(leaves))]
		case k == 3:
			out := "["
			for i := range r.IntN(4) {
				if i > 0 {
					out += ","
				}
				out += value(r, depth-1)
			}
			return out + "]"
		default:
			out := "{"
			for i := range r.IntN(4) {
				if i > 0 {
					out += " ,"
				}
				out += fmt.Sprintf(`"%c": %s`, 'a'+rune(r.IntN(3)), value(r, depth-1))
			}
			return out + "}"
		}
	}
	for seed := range uint64(20000) {
		r := rand.New(rand.NewPCG(seed, 3))
		a, b := value(r, 4), value(r, 4)
		if r.IntN(3) == 0 {
			b = a
		}
		if !json.Valid([]byte(a)) || !json.Valid([]byte(b)) {
			t.Fatalf("not JSON: %s or %s", a, b)
		}
		if got, want := sameValue(json.RawMessage(a), json.RawMessage(b)), sameValueByText(json.RawMessage(a), json.RawMessage(b)); got != want {
			t.Fatalf("sameValue(%s, %s) is %v, and was %v", a, b, got, want)
		}
		if readNode(json.RawMessage(" "+a+"\n")) == nil {
			t.Fatalf("%s isn't read", a)
		}
	}
	for _, bad := range []string{``, `{`, `[1,]`, `{"a"}`, `{"a":}`, `"a`, `1 2`, `[1}`, `{,}`} {
		if readNode(json.RawMessage(bad)) != nil {
			t.Errorf("%s is read as a value", bad)
		}
	}
}
