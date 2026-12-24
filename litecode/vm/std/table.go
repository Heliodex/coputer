package std

import (
	"errors"
	"fmt"
	"math"
	"strings"

	. "github.com/Heliodex/coputer/litecode/types"
)

// ltablib.cpp
type comp func(a, b Val) (bool, error) // ton, compton, aint no city quite like miiine

var (
	errReadonly = errors.New("attempt to modify a readonly table")
	invalidOrderFunc = errors.New("invalid order function for sorting")
	Libtable = NewLib([]Function{
		MakeFn("clear", table_clear),
		MakeFn("clone", table_clone),
		MakeFn("concat", table_concat),
		MakeFn("create", table_create),
		MakeFn("find", table_find),
		MakeFn("freeze", table_freeze),
		MakeFn("insert", table_insert),
		MakeFn("isfrozen", table_isfrozen),
		MakeFn("maxn", table_maxn),
		MakeFn("move", table_move),
		MakeFn("pack", table_pack),
		MakeFn("remove", table_remove),
		MakeFn("sort", table_sort),
		MakeFn("unpack", table_unpack),
	})
)

func maxHash(hash map[Val]Val) (maxn float64) {
	for k, v := range hash {
		if IsNil(v) {
			continue
		}

		if fk, ok := AsNum(k); ok && fk > maxn {
			maxn = fk
		}
	}

	return
}

func sort_less(t *Table, i, j int, c comp) (res bool, err error) {
	a := t.List
	// LUAU_ASSERT(unsigned(i) < unsigned(n) && unsigned(j) < unsigned(n)) // contract maintained in sort_less after predicate call
	res, err = c(a[i], a[j])

	// predicate call may resize the table, which is invalid
	if len(t.List) != len(a) {
		return false, errors.New("table modified during sorting")
	}

	return
}

func sort_swap(t *Table, i, j int) {
	a := t.List
	// LUAU_ASSERT(unsigned(i) < unsigned(n) && unsigned(j) < unsigned(n)) // contract maintained in sort_less after predicate call

	// no barrier required because both elements are in the array before and after the swap
	a[i], a[j] = a[j], a[i]
}

func sort_siftheap(t *Table, l, u int, c comp, root int) (err error) {
	// LUAU_ASSERT(l <= u)
	count := u - l + 1

	// process all elements with two children
	for root*2+2 < count {
		left, right := root*2+1, root*2+2
		next := root

		if r, err := sort_less(t, l+next, l+left, c); err != nil {
			return err
		} else if r {
			next = left
		}

		if r, err := sort_less(t, l+next, l+right, c); err != nil {
			return err
		} else if r {
			next = right
		}

		if next == root {
			break
		}

		sort_swap(t, l+root, l+next)

		root = next
	}

	// process last element if it has just one child
	if lastleft := root*2 + 1; lastleft != count-1 {
		return
	} else if r, err := sort_less(t, l+root, l+lastleft, c); err != nil {
		return err
	} else if r {
		sort_swap(t, l+root, l+lastleft)
	}

	return
}

func sort_heap(t *Table, l, u int, c comp) (err error) {
	// LUAU_ASSERT(l <= u)
	count := u - l + 1

	for i := count/2 - 1; i >= 0; i-- {
		if err = sort_siftheap(t, l, u, c, i); err != nil {
			return
		}
	}

	for i := count - 1; i > 0; i-- {
		sort_swap(t, l, l+i)

		if err = sort_siftheap(t, l, l+i-1, c, 0); err != nil {
			return
		}
	}

	return
}

func sort_rec(t *Table, l, u, limit int, c comp) (err error) {
	// sort range [l..u] (inclusive, 0-based)
	for l < u {
		// if the limit has been reached, quick sort is going over the permitted nlogn complexity, so we fall back to heap sort
		if limit == 0 {
			return sort_heap(t, l, u, c)
		}

		if r, err := sort_less(t, u, l, c); err != nil {
			return err
		} else if r { // a[u] < a[l]?
			// sort elements a[l], a[(l+u)/2] and a[u]
			// note: this simultaneously acts as a small sort and a median selector
			sort_swap(t, u, l) // swap a[l] - a[u]
		}

		if u-l == 1 {
			break // only 2 elements
		}

		m := l + (u-l)>>1 // midpoint

		if r, err := sort_less(t, m, l, c); err != nil {
			return err
		} else if r { // a[m]<a[l]?
			sort_swap(t, m, l)
		} else if r, err := sort_less(t, u, m, c); err != nil {
			return err
		} else if r { // a[u]<a[m]?
			sort_swap(t, m, u)
		}

		if u-l == 2 {
			break // only 3 elements
		}

		// here l, m, u are ordered; m will become the new pivot
		p := u - 1

		sort_swap(t, m, u-1) // pivot is now (and always) at u-1

		// a[l] <= P == a[u-1] <= a[u], only need to sort from l+1 to u-2

		i := l
		j := u - 1

		for {
			// invariant: a[l..i] <= P <= a[j..u]
			// repeat ++i until a[i] >= P
			i++

			for {
				if r, err := sort_less(t, i, p, c); err != nil {
					return err
				} else if !r {
					break
				} else if i >= u {
					return invalidOrderFunc
				}

				i++
			}

			// repeat --j until a[j] <= P
			j--

			for {
				if r, err := sort_less(t, p, j, c); err != nil {
					return err
				} else if !r {
					break
				} else if j <= l {
					return invalidOrderFunc
				}

				j--
			}

			if j < i {
				break
			}

			sort_swap(t, i, j)
		}

		// swap pivot a[p] with a[i], which is the new midpoint
		sort_swap(t, p, i)

		// adjust limit to allow 1.5 log2N recursive steps
		limit = limit>>1 + limit>>2

		// a[l..i-1] <= a[i] == P <= a[i+1..u]
		// sort smaller half recursively; the larger half is sorted in the next loop iteration
		if i-l < u-i {
			if err := sort_rec(t, l, i-1, limit, c); err != nil {
				return err
			}

			l = i + 1
		} else {
			if err := sort_rec(t, i+1, u, limit, c); err != nil {
				return err
			}

			u = i - 1
		}
	}

	return
}

func table_clear(args Args) (r []Val, err error) {
	t := args.GetTable()
	if t.Readonly {
		return nil, errReadonly
	}

	*t = Table{}

	return
}

func table_clone(args Args) (r []Val, err error) {
	t := args.GetTable()

	return args.Rets(TableVal(t.Clone())), nil
}

func table_concat(args Args) (r []Val, err error) {
	t := args.GetTable()
	sep := args.GetString("")
	i, j := args.getInt(1), args.getInt(float64(t.Len()))

	var b strings.Builder

	for ; i <= j; i++ {
		v := t.GetInt(i)

		sv, ok := AsString(v)
		if !ok {
			return nil, fmt.Errorf("invalid value (%s) at index %d in table for 'concat'", TypeOf(v), i)
		}

		if i < j {
			sv += sep
		}

		if err = writeString(&b, sv); err != nil {
			return
		}
	}

	return args.Rets(Str(b.String())), nil
}

func table_create(args Args) (r []Val, err error) {
	s := args.getInt()
	if s < 0 {
		return nil, args.invalidArg(1, "size out of range")
	}

	if s > maxTableSize {
		return nil, errTableOverflow
	}

	val := args.GetAny(NilVal)
	if IsNil(val) {
		// no value fill or fill with nil (tests/niltable.luau)
		a := make([]Val, 0, s)

		return args.Rets(TableVal(&Table{
			List: a,
		})), nil
	}

	a := make([]Val, s)

	for i := range a {
		a[i] = val
	}

	return args.Rets(TableVal(&Table{
		List: a,
	})), nil
}

func table_find(args Args) (r []Val, err error) {
	haystack := args.GetTable()
	needle := args.GetAny()
	init := args.getInt(1)

	if init < 1 {
		return nil, args.invalidArg(3, "index out of range")
	}

	// stops at the first nil
	for i := init; ; i++ {
		switch v := haystack.GetInt(i); {
		case IsNil(v):
			return args.Rets(NilVal), nil
		case v == needle:
			return args.Rets(Num(float64(i))), nil
		}
	}
}

func table_freeze(args Args) (r []Val, err error) {
	t := args.GetTable()
	if t.Readonly {
		return nil, args.invalidArg(1, "table is already frozen")
	}

	t.Readonly = true

	return args.Rets(TableVal(t)), nil
}

func table_insert(args Args) (r []Val, err error) {
	t := args.GetTable()
	if t.Readonly {
		return nil, errReadonly
	}

	var pos int

	switch n := t.Len(); len(args.List) {
	case 2:
		pos = n + 1
	case 3:
		pos = args.getInt() // 2nd argument is the position

		// move elements up if necessary
		if 1 <= pos && pos <= n {
			t.SetInt(n+1, t.List[n-1])

			copy(t.List[pos:n], t.List[pos-1:])
		}
	default:
		return nil, errors.New("wrong number of arguments to 'insert'")
	}

	v := args.GetAny()

	t.SetInt(pos, v)

	return
}

func table_isfrozen(args Args) (r []Val, err error) {
	t := args.GetTable()

	return args.Rets(Bool(t.Readonly)), nil
}

func table_maxn(args Args) (r []Val, err error) {
	t := args.GetTable()

	return args.Rets(Num(max(float64(t.Len()), maxHash(t.Hash)))), nil
}

func table_move(args Args) (r []Val, err error) {
	src := args.GetTable()
	a, b, t := args.getInt(), args.getInt(), args.getInt()
	dst := args.GetTable(src)

	n := b - a + 1
	if n <= 0 {
		return args.Rets(TableVal(dst)), nil
	}

	if n > math.MaxInt32 {
		return nil, args.invalidArg(3, "too many elements to move")
	}

	if t > math.MaxInt32-n+1 {
		return nil, args.invalidArg(4, "destination wrap around")
	}

	if n > maxTableSize {
		return nil, errTableOverflow
	}

	if dst.Readonly {
		return nil, errReadonly
	}

	if src == dst && a < t && t <= b {
		// moving up over the source, so go backwards to not overwrite values before they are moved
		for i := n - 1; i >= 0; i-- {
			dst.SetInt(t+i, src.GetInt(a+i))
		}
	} else {
		for i := range n {
			dst.SetInt(t+i, src.GetInt(a+i))
		}
	}

	return args.Rets(TableVal(dst)), nil
}

func table_pack(args Args) (r []Val, err error) {
	t := &Table{
		Hash: map[Val]Val{Str("n"): Num(float64(len(args.List)))},
	}

	t.SetList(1, args.List)

	return args.Rets(TableVal(t)), nil
}

func table_remove(args Args) (r []Val, err error) {
	t := args.GetTable()
	l := t.Len()

	pos := args.getInt(float64(l))
	if pos < 1 || pos > l {
		return
	}

	if t.Readonly {
		return nil, errReadonly
	}

	v := t.List[pos-1]

	copy(t.List[pos-1:], t.List[pos:])

	t.SetInt(l, NilVal)

	return args.Rets(v), nil
}

func table_sort(args Args) (r []Val, err error) {
	t := args.GetTable()
	if t.Readonly {
		return nil, errReadonly
	}

	c := Lt

	if f := args.GetFunction(Function{}); f.Run != nil {
		c = func(a, b Val) (r bool, err error) {
			res, err := (*f.Run)(args.Co, a, b)

			return err == nil && len(res) > 0 && !falsy(res[0]), err
		}
	}

	err = sort_rec(t, 0, t.Len()-1, t.Len(), c)

	// nils may have been moved to the end, where the list part cannot have them
	if n := t.Len(); n > 0 && IsNil(t.List[n-1]) {
		t.SetInt(n, NilVal)
	}

	return
}

func table_unpack(args Args) (r []Val, err error) {
	list := args.GetTable()
	ui, uj := args.getInt(1), args.getInt(float64(list.Len()))

	if ui > uj {
		return // empty range
	}

	if uj-ui >= maxResults { // it's over 8000!!!!!!!!! (or =)
		return nil, errors.New("too many results to unpack") // a limit we don't have to impose, but no real reason to not. who says it's truly "too many" anyway?
	}

	if ui >= 1 && uj <= len(list.List) {
		return list.List[ui-1 : uj], nil
	}

	r = make([]Val, uj-ui+1)

	for k := ui; k <= uj; k++ {
		r[k-ui] = list.GetInt(k)
	}

	return
}
