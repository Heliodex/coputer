package std

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"testing"

	. "github.com/Heliodex/coputer/litecode/types"
)

const tableBenchN = 1024

var tableSink Val

func BenchmarkEmptyTableClone(b *testing.B) {
	t := &Table{}

	for b.Loop() {
		t.Clone()
	}
}

func BenchmarkTableCloneHash(b *testing.B) {
	t := &Table{}

	t.Set(Str("key"), Str("value"))

	for b.Loop() {
		t.Clone()
	}
}

func BenchmarkTableCloneHashBig(b *testing.B) {
	t := &Table{}

	for i := range 100 {
		t.Set(Str(fmt.Sprintf("key%d", i)), Num(float64(i)))
	}

	for b.Loop() {
		t.Clone()
	}
}

func BenchmarkTableCloneList(b *testing.B) {
	t := &Table{}

	t.SetInt(1, Str("a"))

	for b.Loop() {
		t.Clone()
	}
}

func BenchmarkTableCloneListBig(b *testing.B) {
	t := &Table{}

	for i := range 100 {
		t.SetInt(i+1, Num(float64(i)))
	}

	for b.Loop() {
		t.Clone()
	}
}

func BenchmarkTableCloneMixed(b *testing.B) {
	t := &Table{}

	for i := range 100 {
		t.SetInt(i+1, Num(float64(i)))
	}

	for i := range 100 {
		t.Set(Str(fmt.Sprintf("key%d", i)), Num(float64(i)))
	}

	for b.Loop() {
		t.Clone()
	}
}

// BenchmarkTableCreate fills a fresh table the way table.create(size, value) does.
func BenchmarkTableCreate(b *testing.B) {
	const n = 1 << 20

	args := Args{
		Co: &Coroutine{},
		List: []Val{Num(n), Num(0)},
	}

	for b.Loop() {
		args.pos = 0

		r, err := table_create(args)
		if err != nil {
			b.Fatal(err)
		}

		tableSink = r[0]
	}
}

func BenchmarkTableGetHash(b *testing.B) {
	const n = 256

	keys := make([]Val, n)

	for i := range keys {
		keys[i] = Str(strconv.Itoa(i))
	}

	t := &Table{
		Hash: make(map[Val]Val, n),
	}

	for i := range n {
		t.Set(keys[i], Num(float64(i)))
	}

	var i int

	for b.Loop() {
		i = i % n
		tableSink = t.Get(keys[i])
	}
}

// BenchmarkTableGetIntList hits GetInt directly.
func BenchmarkTableGetIntList(b *testing.B) {
	var i int

	t := &Table{
		List: make([]Val, tableBenchN),
	}

	for b.Loop() {
		i = i % tableBenchN
		tableSink = t.GetInt(i)
	}
}

// BenchmarkTableGetNumKey goes through Get and the listKey path.
func BenchmarkTableGetNumKey(b *testing.B) {
	var i int

	t := &Table{
		List: make([]Val, tableBenchN),
	}

	for b.Loop() {
		i = i % tableBenchN
		tableSink = t.Get(Num(float64(i)))
	}
}

func BenchmarkTableSetHash(b *testing.B) {
	const n = 256

	keys := make([]Val, n)

	for i := range keys {
		keys[i] = Str(strconv.Itoa(i))
	}

	var i int

	t := &Table{
		Hash: make(map[Val]Val, n),
	}

	for b.Loop() {
		i = i % n

		t.Set(keys[i], Num(float64(i)))
	}
}

// BenchmarkTableSetIntList hits SetInt directly, the way SETTABLEN and list appends do.
func BenchmarkTableSetIntList(b *testing.B) {
	var i int

	t := &Table{
		List: make([]Val, tableBenchN),
	}

	for b.Loop() {
		i = i%tableBenchN + 1

		t.SetInt(i, Num(float64(i)))
	}
}

// BenchmarkTableSetNumKey goes through Set and the listKey path, the way SETTABLE with a number key does.
func BenchmarkTableSetNumKey(b *testing.B) {
	var i int

	t := &Table{
		List: make([]Val, tableBenchN),
	}

	for b.Loop() {
		i = i%tableBenchN + 1

		t.Set(Num(float64(i)), Num(float64(i)))
	}
}

// The heap sort is a fallback for when quicksort does badly, so give it no depth at all.
func TestHeapSort(t *testing.T) {
	const n = 100

	tb := &Table{}

	for i := range n {
		tb.SetInt(i+1, Num(float64(i*37%n)))
	}

	if err := sort_rec(tb, 0, n-1, 0, Lt); err != nil {
		t.Fatal(err)
	}

	for i := range n {
		if v := tb.GetInt(i + 1); v != Num(float64(i)) {
			t.Fatalf("element %d is %v", i+1, v)
		}
	}

	fail := errors.New("comparison failed")
	if err := sort_rec(tb, 0, n-1, 0, func(a, b Val) (bool, error) {
		return false, fail
	}); err != fail {
		t.Fatalf("error = %v, want %v", err, fail)
	}
}

func TestTableErrors(t *testing.T) {
	list := func() Val {
		return TableVal(&Table{
			List: nums(3, 1, 2),
		})
	}
	frozen := TableVal(&Table{
		List: nums(1),
		Readonly: true,
	})
	modified := list()

	testErrors(t, []errorCase{
		{Libtable, "create", nums(1<<26 + 1), "table overflow"},
		{Libtable, "create", nums(1 << 31), "invalid argument #1 to 'create' (size out of range)"},
		{Libtable, "create", nums(math.NaN()), "invalid argument #1 to 'create' (size out of range)"},
		{
			Libtable,
			"find",
			[]Val{list(), Num(1), Num(1e300)},
			"invalid argument #3 to 'find' (index out of range)",
		},
		{Libtable, "freeze", []Val{frozen}, "invalid argument #1 to 'freeze' (table is already frozen)"},
		{Libtable, "insert", []Val{frozen, Num(1)}, "attempt to modify a readonly table"},
		{Libtable, "move", append([]Val{list()}, nums(1, 1<<31-1, 1)...), "table overflow"},
		{
			Libtable,
			"move",
			append([]Val{list()}, nums(-5, 1<<31-1, 1)...),
			"invalid argument #3 to 'move' (too many elements to move)",
		},
		{
			Libtable,
			"move",
			append([]Val{list()}, nums(1, 10, 1<<31-1)...),
			"invalid argument #4 to 'move' (destination wrap around)",
		},
		{Libtable, "remove", []Val{frozen}, "attempt to modify a readonly table"},
		{
			Libtable,
			"sort",
			[]Val{
				modified,
				FnVal(MakeFn("insert", func(Args) ([]Val, error) {
					tb := MustTable(modified)

					tb.SetInt(tb.Len()+1, Num(1))

					return nil, nil
				})),
			},
			"table modified during sorting",
		},
		{
			Libtable,
			"sort",
			[]Val{
				modified,
				FnVal(MakeFn("clear", func(Args) ([]Val, error) {
					MustTable(modified).List = nil

					return nil, nil
				})),
			},
			"table modified during sorting",
		},
		{Libtable, "unpack", []Val{list(), Num(-1e300), Num(1)}, "too many results to unpack"},
	})
}
