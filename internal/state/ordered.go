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
// don't have it. Set with its key replaces it.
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

// Len is the number of keys.
func (o *Ordered[V]) Len() int {
	if o == nil {
		return 0
	}
	return len(o.vals)
}

func (o *Ordered[V]) clone(value func(V) V) *Ordered[V] {
	if o == nil {
		return nil
	}
	c := &Ordered[V]{keys: slices.Clone(o.keys), vals: maps.Clone(o.vals), odd: cloneExtra(o.odd)}
	for k, v := range c.vals {
		c.vals[k] = value(v)
	}
	return c
}
