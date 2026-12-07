package state

import (
	"maps"
	"slices"
)

// Ordered is a JSON object whose keys keep their order. A new key goes last. A nil *Ordered reads as
// an empty one.
type Ordered[V any] struct {
	keys []string
	vals map[string]V
}

// NewOrdered is an empty object.
func NewOrdered[V any]() *Ordered[V] { return &Ordered[V]{vals: map[string]V{}} }

// Keys is a copy of the keys, in order.
func (o *Ordered[V]) Keys() []string {
	if o == nil {
		return nil
	}
	return slices.Clone(o.keys)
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
	if _, ok := o.vals[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.vals[k] = v
}

// Delete removes k.
func (o *Ordered[V]) Delete(k string) {
	if _, ok := o.Get(k); ok {
		delete(o.vals, k)
		o.keys = slices.DeleteFunc(o.keys, func(x string) bool { return x == k })
	}
}

// Len is the number of keys.
func (o *Ordered[V]) Len() int {
	if o == nil {
		return 0
	}
	return len(o.keys)
}

func (o *Ordered[V]) clone(value func(V) V) *Ordered[V] {
	if o == nil {
		return nil
	}
	c := &Ordered[V]{keys: slices.Clone(o.keys), vals: maps.Clone(o.vals)}
	for k, v := range c.vals {
		c.vals[k] = value(v)
	}
	return c
}
