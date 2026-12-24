package types

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestTableOrder(t *testing.T) {
	ref := TableVal(&Table{})
	tests := map[string][]Val{
		"empty string": {Str(""), Str("a")},
		"strings": {Str(""), Str("B"), Str("a"), Str("ab"), Str("b")},
		"mixed": {
			Str(""),
			Num(-1),
			Num(0),
			Num(0.5),
			ref,
			Num(1.5),
			Str("1.5"),
			Num(10),
			Num(5),
			Str("a"),
			Bool(false),
			Str("falser"),
			Bool(true),
			Str("z"),
		},
	}

	for name, want := range tests {
		t.Run(name, func(t *testing.T) {
			tb := &Table{}

			for _, i := range rand.Perm(len(want)) {
				tb.Set(want[i], Bool(true))
			}

			var got []Val

			for k := range tb.Iter() {
				got = append(got, k)
			}

			if !slices.Equal(got, want) {
				t.Errorf("expected order %v, got %v", want, got)
			}
		})
	}
}

// Keys compared by reference must be ordered by insertion, as their addresses differ between runs.
func TestTableRefOrder(t *testing.T) {
	keys := make([]Val, 100)

	for i := range keys {
		keys[i] = TableVal(&Table{})
	}

	rand.Shuffle(len(keys), func(i, j int) {
		keys[i], keys[j] = keys[j], keys[i]
	})

	tb := &Table{}

	for _, k := range keys {
		tb.Set(k, Bool(true))
	}

	for _, tb := range []*Table{tb, tb.Clone()} {
		var got []Val

		for k := range tb.Iter() {
			got = append(got, k)
		}

		if !slices.Equal(got, keys) {
			t.Error("reference keys not in insertion order")
		}
	}
}

func randomKey(r *rand.Rand, refs []Val) Val {
	switch r.IntN(8) {
	case 0:
		return Str(string(rune('a' + r.IntN(8))))
	case 1:
		return refs[r.IntN(len(refs))]
	case 2:
		return Num(float64(r.IntN(8)) - 3.5)
	}

	return Num(float64(r.IntN(24)))
}

// TestTableModel runs random operations on a table and on a Go map, which must always agree.
func TestTableModel(t *testing.T) {
	refs := []Val{
		TableVal(&Table{}),
		TableVal(&Table{}),
		CoVal(&Coroutine{}),
		BufVal(&Buffer{}),
		Bool(true),
		Bool(false),
	}

	for seed := range uint64(300) {
		r := rand.New(rand.NewPCG(seed, 0))
		tb, model := &Table{}, map[Val]Val{}

		if r.IntN(2) == 0 {
			vals := make([]Val, r.IntN(20))

			for i := range vals {
				if r.IntN(4) > 0 {
					vals[i] = Num(float64(i))
					model[Num(float64(i+1))] = vals[i]
				}
			}

			tb.SetList(1, vals)
		}

		for step := range 200 {
			k, v := randomKey(r, refs), Num(float64(step))

			if r.IntN(2) == 0 {
				v = NilVal

				delete(model, k)
			} else {
				model[k] = v
			}

			tb.Set(k, v)

			if tb.Get(k) != v {
				t.Fatalf("seed %d step %d: got %v at %v, expected %v", seed, step, tb.Get(k), k, v)
			}

			if l := tb.Len(); l > 0 && IsNil(tb.GetInt(l)) || !IsNil(tb.GetInt(l+1)) {
				t.Fatalf("seed %d step %d: length %d is not a border", seed, step, l)
			}

			if r.IntN(10) > 0 {
				continue
			}

			seen := map[Val]Val{}

			for k, v := range tb.Iter() {
				seen[k] = v
			}

			for k, v := range model {
				if seen[k] != v {
					t.Fatalf("seed %d step %d: iterated %v at %v, expected %v", seed, step, seen[k], k, v)
				}
			}

			if len(seen) != len(model) {
				t.Fatalf("seed %d step %d: iterated %d keys, expected %d", seed, step, len(seen), len(model))
			}
		}

		// clear every field during a traversal
		var n int

		for k, _, _, ok := tb.Next(NilVal); ok; n++ {
			tb.Set(k, NilVal)

			var found bool
			if k, _, found, ok = tb.Next(k); !found {
				t.Fatalf("seed %d: cleared key %v not found", seed, k)
			}
		}

		if n != len(model) {
			t.Fatalf("seed %d: cleared %d keys, expected %d", seed, n, len(model))
		}

		if _, _, _, ok := tb.Next(NilVal); ok || tb.Len() != 0 {
			t.Fatalf("seed %d: table not empty after clearing", seed)
		}
	}
}
