package std

import (
	"errors"
	"math"
	"testing"

	"github.com/Heliodex/coputer/litecode/internal"
	. "github.com/Heliodex/coputer/litecode/types"
)

type errorCase struct {
	lib *Table
	name string
	args []Val
	want string
}

// run calls a library function in a coroutine of its own, as argument errors never return to the caller.
func run(lib *Table, name string, args ...Val) ([]Val, error) {
	co := newCoroutine(MustFunction(lib.GetHash(Str(name))), &Coroutine{})

	r, err := co.Resume(args...)
	if ce, ok := errors.AsType[*internal.CoError](err); ok {
		err = ce.Sub
	}

	return r, err
}

func nums(ns ...float64) (vs []Val) {
	for _, n := range ns {
		vs = append(vs, Num(n))
	}

	return
}

func testErrors(t *testing.T, cases []errorCase) {
	t.Helper()

	for _, c := range cases {
		if r, err := run(c.lib, c.name, c.args...); err == nil {
			t.Errorf("%s(%v): expected error %q, got %v", c.name, c.args, c.want, r)
		} else if err.Error() != c.want {
			t.Errorf("%s(%v) error = %q, want %q", c.name, c.args, err, c.want)
		}
	}
}

func TestToInt(t *testing.T) {
	for f, want := range map[float64]int{
		1.9: 1,
		-1.9: -1,
		math.MaxInt32 + 0.5: math.MaxInt32,
		math.MaxInt32 + 1: math.MinInt32,
		math.MinInt32 - 0.5: math.MinInt32,
		-1e300: math.MinInt32,
		1e300: math.MinInt32,
		math.Inf(1): math.MinInt32,
	} {
		if got := toInt(f); got != want {
			t.Errorf("toInt(%v) = %d, want %d", f, got, want)
		}
	}

	if got := toInt(math.NaN()); got != math.MinInt32 {
		t.Errorf("toInt(nan) = %d", got)
	}
}

func TestToUint32(t *testing.T) {
	for f, want := range map[float64]uint32{
		-1: math.MaxUint32,
		-1.5: math.MaxUint32,
		1 << 32: 0,
		1<<40 + 5: 5,
		1 << 63: 0,
		1e300: 0,
		math.Inf(-1): 0,
	} {
		if got := toUint32(f); got != want {
			t.Errorf("toUint32(%v) = %d, want %d", f, got, want)
		}
	}
}
