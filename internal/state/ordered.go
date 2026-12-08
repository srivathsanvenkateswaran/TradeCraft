package state

import (
	"encoding/json"
	"maps"
	"slices"
)

// Ordered is a JSON object whose keys keep their order. A new key goes last. A nil *Ordered reads as
// an empty one.
//
// A member of the file whose value isn't a V is kept and written back in its place, but Keys, Get and Len
// don't have it. Set or Rename with its key replaces it. To keep such members, change an object from the
// file in place, or a Clone of it, and don't build a new one from Keys and Get.
type Ordered[V any] struct {
	keys []string // of vals and odd
	vals map[string]V
	odd  map[string]json.RawMessage // values that aren't a V. One that Set replaced stays until the state is read again
}

// NewOrdered is an empty object.
func NewOrdered[V any]() *Ordered[V] { return &Ordered[V]{vals: map[string]V{}} }

// Keys is a copy of the keys, in order.
func (o *Ordered[V]) Keys() []string {
	if o == nil {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(o.keys), func(k string) bool {
		_, ok := o.vals[k]
		return !ok
	})
}

// Get is the value of k and whether there is one.
func (o *Ordered[V]) Get(k string) (V, bool) {
	if o == nil {
		var none V
		return none, false
	}
	v, ok := o.vals[k]
	return v, ok
}

// Taken is whether the object has a member called k: a value, or one of the file's that isn't a V. A new
// value under such a name would replace what the file has there.
func (o *Ordered[V]) Taken(k string) bool {
	if o == nil {
		return false
	}
	_, typed := o.vals[k]
	_, odd := o.odd[k]
	return typed || odd
}

// Set replaces the value of k where it is, or adds k at the end.
func (o *Ordered[V]) Set(k string, v V) {
	if o.vals == nil {
		o.vals = map[string]V{}
	}
	o.addKey(k)
	o.vals[k] = v
}

// setOdd gives k, which is new, a value that isn't a V.
func (o *Ordered[V]) setOdd(k string, v json.RawMessage) {
	if o.odd == nil {
		o.odd = map[string]json.RawMessage{}
	}
	o.addKey(k)
	o.odd[k] = v
}

func (o *Ordered[V]) addKey(k string) {
	_, typed := o.vals[k]
	_, odd := o.odd[k]
	if !typed && !odd {
		o.keys = append(o.keys, k)
	}
}

// Delete removes k.
func (o *Ordered[V]) Delete(k string) {
	if _, ok := o.Get(k); !ok {
		return
	}
	delete(o.vals, k)
	if _, odd := o.odd[k]; !odd {
		o.keys = slices.DeleteFunc(o.keys, func(x string) bool { return x == k })
	}
}

// Rename gives k's value the key to, in k's place. It does nothing and reports false when there is no k
// or when to has a value already.
func (o *Ordered[V]) Rename(k, to string) bool {
	v, ok := o.Get(k)
	if _, taken := o.Get(to); !ok || taken {
		return false
	}
	o.keys = slices.DeleteFunc(o.keys, func(x string) bool { return x == to })
	o.keys[slices.Index(o.keys, k)] = to
	for _, x := range []string{k, to} {
		delete(o.vals, x)
		delete(o.odd, x)
	}
	o.vals[to] = v
	return true
}

// Move puts k at place i of Keys, or at the nearest place there is. It reports false when there is no k
// or k is there already.
func (o *Ordered[V]) Move(k string, i int) bool {
	others := o.Keys()
	from := slices.Index(others, k)
	i = max(0, min(i, len(others)-1))
	if from < 0 || from == i {
		return false
	}
	others = slices.Delete(others, from, from+1)
	o.keys = slices.DeleteFunc(o.keys, func(x string) bool { return x == k })
	at := len(o.keys)
	if i < len(others) {
		at = slices.Index(o.keys, others[i])
	}
	o.keys = slices.Insert(o.keys, at, k)
	return true
}

// lost reports whether a member of odd, which o had before a change, is gone or has a V in its place. One
// with another odd value isn't lost: whoever wrote that knows what it is.
func (o *Ordered[V]) lost(odd map[string]json.RawMessage) bool {
	for k, v := range odd {
		if !isOdd(v) {
			continue
		}
		if o == nil || o.odd[k] == nil {
			return true
		}
		if _, replaced := o.vals[k]; replaced {
			return true
		}
	}
	return false
}

// Len is the number of keys.
func (o *Ordered[V]) Len() int {
	if o == nil {
		return 0
	}
	return len(o.vals)
}

// Clone is a copy of o, with the members that aren't a V. value copies a V.
func (o *Ordered[V]) Clone(value func(V) V) *Ordered[V] {
	if o == nil {
		return nil
	}
	c := &Ordered[V]{keys: slices.Clone(o.keys), vals: maps.Clone(o.vals), odd: cloneExtra(o.odd)}
	for k, v := range c.vals {
		c.vals[k] = value(v)
	}
	return c
}
