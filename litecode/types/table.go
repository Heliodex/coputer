package types

import (
	"fmt"
	"iter"
	"maps"
	"slices"
	"strconv"
	"strings"
)

type (
	// orderedKey is a hash key paired with its printed form, so sorting compares strings rather than formatting on every comparison.
	orderedKey struct {
		k Val
		s string
	}

	// keyOrder holds what a table needs to walk its hash part in a deterministic order.
	keyOrder struct {
		// keys caches the sorted keys. It is nil when it must be rebuilt, which only a new key requires: keys removed since it was built stay in it, so that a traversal can clear fields and still continue from them.
		keys []orderedKey
		// refs numbers the keys that are compared by reference in order of insertion, as their addresses differ between runs.
		refs map[Val]uint64
		lastRef uint64
	}

	// Q why are tables like this
	// A:
	// 1: the reference implementation of tables is too complex: rehashing and resizing is a pain but not too bad, list boundaries are worse and I don't want 1.5k lines of code just for that, and Go does a resizing-like thing automatically with slices anyway
	// 2: the way nodes are implemented works well in C++ and not in Go (plus I don't know if it's actually O(1) for node lookups??)
	// 3: rehashing etc is slower than just using a slice... somehow. most of this program is between 10-20x slower than the reference implementation, but the tables (which were previously like 50x slower) are now only like 2-3x slower for large allocations (bench/largealloc.luau)
	// 4: having a list part is actually nice for iteration and for large tables (as opposed to the lua4 way, where it's *just* a hash part), the way it's done here is simpler though we have to move stuff around and between the list and node parts more explicitly
	// 5: very weird quirks arise from table length implementations etc. the nil stuff can easily be forgiven, it's the stuff with creating a table and getting a length afterwards (see tests/clear.luau) that is fucking devilish; this is one of the few parts that puts Luau, as the language at the top of my favourites list, in jeopardy
	// 6: we don't actually break *that* much compatibility doing it this way, right??
	// 7: if anyone tells you tables are simple THEY ARE LYING, CALL THEM OUT ON THEIR SHIT

	// Table represents a Luau table, with resizeable list and hash parts. Luau type `table`
	// As tables are compared by reference, this type must always be used as a pointer.
	Table struct {
		List []Val
		Hash map[Val]Val
		Readonly bool
		// order is nil until the hash part is walked or gets a reference key.
		order *keyOrder
	}
)

// Clone returns a shallow copy of the table, mirroring the reference implementation's luaH_clone used to instantiate DUPTABLE templates.
func (t *Table) Clone() *Table {
	n := &Table{}

	if t.List != nil {
		n.List = slices.Clone(t.List)
	}

	if t.Hash != nil {
		n.Hash = make(map[Val]Val, len(t.Hash))

		maps.Copy(n.Hash, t.Hash)
	}

	if t.order != nil && len(t.order.refs) > 0 {
		n.order = &keyOrder{
			refs: maps.Clone(t.order.refs),
			lastRef: t.order.lastRef,
		}
	}

	return n
}

// GetHash returns a value at a key, only searching the hash part of the table.
func (t *Table) GetHash(k Val) (v Val) {
	if t.Hash == nil {
		return
	}

	return t.Hash[k]
}

func listKeyFloat(fk float64) (int, bool) {
	ik := int(fk)

	return ik, 1 <= ik && float64(ik) == fk
}

func listKey(k Val) (ik int, ok bool) {
	fk, ok := AsNum(k)
	if !ok {
		return
	}

	return listKeyFloat(fk)
}

// Get returns a value at a key in the table.
func (t *Table) Get(k Val) Val {
	if ik, ok := listKey(k); ok && ik <= len(t.List) {
		// fast path: list element
		return t.List[ik-1]
	}

	return t.GetHash(k)
}

// Len returns the length of the list part of the table. As in the reference implementation, elements before the last may be nil.
func (t *Table) Len() int {
	return len(t.List)
}

// GetInt returns a value at an integer key in the table.
func (t *Table) GetInt(k int) Val {
	if 1 <= k && k <= len(t.List) {
		return t.List[k-1]
	}

	return t.GetHash(Num(float64(k)))
}

// isRef reports whether v is a key that is compared by reference.
func isRef(v Val) bool {
	switch v.Ref.(type) {
	case nil, *byte, string, int64, Vector:
		return false
	}

	return true
}

// addRef numbers a reference key, if it is not already.
func (o *keyOrder) addRef(k Val) {
	if _, ok := o.refs[k]; ok {
		return
	}

	if o.refs == nil {
		o.refs = make(map[Val]uint64, 1)
	}

	o.lastRef++
	o.refs[k] = o.lastRef
}

// deleteHash removes a key from the hash part of the table.
func (t *Table) deleteHash(k Val) {
	delete(t.Hash, k)

	// a cached key order still needs the number to find the removed key's position
	if t.order != nil && t.order.keys == nil {
		delete(t.order.refs, k)
	}
}

// setHash updates or deletes a key-value pair in the hash part of the table.
func (t *Table) setHash(k, v Val) {
	if IsNil(v) {
		t.deleteHash(k)

		return
	}

	if isRef(k) {
		if t.order == nil {
			t.order = &keyOrder{}
		}

		t.order.addRef(k)
	}

	if t.Hash == nil {
		t.Hash = map[Val]Val{}
	}

	if t.order != nil && t.order.keys != nil {
		if _, ok := t.Hash[k]; !ok {
			t.order.keys = nil
		}
	}

	t.Hash[k] = v
}

// check if we can move some stuff from the hash part to the list part
func (t *Table) moveToList() {
	// a key removed from the hash part must not be found there once it is in the list part
	if t.order != nil {
		t.order.keys = nil
	}

	for len(t.Hash) > 0 {
		k := Num(float64(len(t.List) + 1))

		v, ok := t.Hash[k]
		if !ok {
			return
		}

		t.List = append(t.List, v)

		t.deleteHash(k)
	}
}

// trimList removes nils from the end of the list part.
func (t *Table) trimList() {
	l := len(t.List)

	for l > 0 && IsNil(t.List[l-1]) {
		l--
	}

	t.List = t.List[:l]
}

// SetInt sets a value at an integer index, placing it into the List part or the Hash part and resizing each as appropriate.
func (t *Table) SetInt(i int, v Val) {
	l := len(t.List)

	if 1 <= i && i <= l {
		t.List[i-1] = v

		if i == l && IsNil(v) {
			t.trimList()
		}

		return
	}

	if i != l+1 || IsNil(v) {
		t.setHash(Num(float64(i)), v)

		return
	}

	// append to the end
	t.List = append(t.List, v)

	t.moveToList()
}

// SetList sets consecutive values starting at an integer index, as a table constructor does. Unlike with SetInt, nils between the values are kept in the List part.
func (t *Table) SetList(start int, vals []Val) {
	if t.List == nil {
		t.List = make([]Val, 0, start-1+len(vals))
	}

	// earlier values may have ended with nils, which were trimmed
	for len(t.List) < start-1 {
		t.List = append(t.List, NilVal)
	}

	for i, v := range vals {
		if k := start + i; k <= len(t.List) {
			t.List[k-1] = v
		} else {
			t.List = append(t.List, v)

			t.deleteHash(Num(float64(k)))
		}
	}

	t.trimList()
	t.moveToList()
}

// Set sets a table value at a key. Make sure to check if the table is readonly beforehand.
func (t *Table) Set(k, v Val) {
	ik, ok := listKey(k)
	if !ok {
		t.setHash(k, v)

		return
	}

	if ik <= len(t.List) && !IsNil(v) {
		// fast path: overwrite an existing list element in place
		t.List[ik-1] = v

		return
	}

	t.SetInt(ik, v)
}

func iterList(l []Val, y func(Val, Val) bool) (completed bool) {
	for i, v := range l {
		if !IsNil(v) && !y(Num(float64(i+1)), v) {
			return false
		}
	}

	return true
}

func keyKind(v Val) int {
	switch {
	case IsNil(v):
		return 0
	case IsBool(v):
		return 1
	case IsNum(v):
		return 2
	case IsInt(v):
		return 3
	case IsString(v):
		return 4
	}

	return 5
}

func compareOrderedKeys(a, b orderedKey) int {
	// It doesn't have to be pretty for map keys
	// (in fact, the reference implementation of Luau has a rather insane sort order)
	// It just has to be DETERMINISTIC
	if c := strings.Compare(a.s, b.s); c != 0 {
		return c
	}

	// Printed forms can collide (the number 1 and the string "1"), so break ties by kind to keep the order total for binary search.
	return keyKind(a.k) - keyKind(b.k)
}

// GetFloat returns a value at a float key in the table.
func (t *Table) GetFloat(k float64) Val {
	if ak, ok := listKeyFloat(k); ok && ak <= t.Len() {
		return t.List[ak-1]
	}

	return t.GetHash(Num(k))
}

// newOrderedKey returns k with its printed form, using the number of a reference key in place of its address.
func (o *keyOrder) newOrderedKey(k Val) orderedKey {
	var s string

	if str, ok := AsString(k); ok {
		s = str
	} else if f, ok := AsNum(k); ok {
		if f == 0 {
			f = 0 // -0 is the same key as 0
		}

		s = fmt.Sprint(f)
	} else if b, ok := AsBool(k); ok {
		s = strconv.FormatBool(b)
	} else if isRef(k) {
		s = fmt.Sprintf("0x%016x", o.refs[k])
	} else {
		s = fmt.Sprint(k.Ref)
	}

	return orderedKey{
		k: k,
		s: s,
	}
}

// addUnnumbered numbers the reference keys that were put straight into the Hash rather than set. Only their addresses are left to order them by.
func (o *keyOrder) addUnnumbered(hash map[Val]Val) {
	var keys []orderedKey

	for k := range hash {
		if _, ok := o.refs[k]; !ok && isRef(k) {
			keys = append(keys, orderedKey{
				k: k,
				s: fmt.Sprint(k),
			})
		}
	}

	slices.SortFunc(keys, compareOrderedKeys)

	for _, k := range keys {
		o.addRef(k.k)
	}
}

// orderedKeys returns the hash part's deterministic key order, rebuilding it only after a key is added. It may contain keys which have since been removed.
func (t *Table) orderedKeys() []orderedKey {
	if t.Hash == nil {
		return nil
	}

	if t.order == nil {
		t.order = &keyOrder{}
	}

	o := t.order
	if o.keys != nil {
		return o.keys
	}

	maps.DeleteFunc(o.refs, func(k Val, _ uint64) bool {
		_, ok := t.Hash[k]

		return !ok
	})
	o.addUnnumbered(t.Hash)

	o.keys = make([]orderedKey, 0, len(t.Hash))

	for k := range t.Hash {
		o.keys = append(o.keys, o.newOrderedKey(k))
	}

	slices.SortFunc(o.keys, compareOrderedKeys)

	return o.keys
}

// Iter returns an iterator over the table, yielding key-value pairs in a deterministic order.
func (t *Table) Iter() iter.Seq2[Val, Val] {
	return func(y func(Val, Val) bool) {
		if !iterList(t.List, y) {
			return
		}

		for _, hk := range t.orderedKeys() {
			if v, ok := t.Hash[hk.k]; ok && !y(hk.k, v) {
				return
			}
		}
	}
}

// nextHash returns the pair after fk in the sorted hash part, or the first pair when fk is nil. When fk is not found, the pair is the one after where it would be.
func (t *Table) nextHash(fk Val) (k, v Val, found, ok bool) {
	keys := t.orderedKeys()
	found = true

	if !IsNil(fk) {
		if t.order == nil {
			return NilVal, NilVal, false, false
		}

		if _, ok := t.order.refs[fk]; !ok && isRef(fk) {
			return NilVal, NilVal, false, false
		}

		var idx int

		if idx, found = slices.BinarySearchFunc(keys, t.order.newOrderedKey(fk), compareOrderedKeys); found {
			idx++
		}

		keys = keys[idx:]
	}

	for _, hk := range keys {
		if v, ok = t.Hash[hk.k]; ok {
			return hk.k, v, found, true
		}
	}

	return NilVal, NilVal, found, false
}

// Next returns the pair after fk in the table's iteration order, starting from the first pair when fk is nil. found reports whether fk was nil or a key that is or was in the table, and ok whether a pair was returned.
func (t *Table) Next(fk Val) (k, v Val, found, ok bool) {
	var from int

	if !IsNil(fk) {
		i, isList := listKey(fk)

		if !isList || i > len(t.List) {
			// an element may also have been removed from the end of the list during the traversal, leaving its space
			if k, v, found, ok = t.nextHash(fk); found || !isList || i > cap(t.List) {
				return
			}
		}

		from = i // 0-based index i is the element after the key at i-1
	}

	for j := from; j < len(t.List); j++ {
		if !IsNil(t.List[j]) {
			return Num(float64(j + 1)), t.List[j], true, true
		}
	}

	return t.nextHash(NilVal)
}
