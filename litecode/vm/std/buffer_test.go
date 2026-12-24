package std

import (
	"math"
	"testing"

	. "github.com/Heliodex/coputer/litecode/types"
)

func TestBufferErrors(t *testing.T) {
	const oob = "buffer access out of bounds"

	b := BufVal(&Buffer{1, 2, 3})
	with := func(vs ...Val) []Val {
		return append([]Val{b}, vs...)
	}
	cases := []errorCase{
		{Libbuffer, "create", nums(-1), "invalid argument #1 to 'create' (size)"},
		{Libbuffer, "create", nums(math.NaN()), "invalid argument #1 to 'create' (size)"},
		{Libbuffer, "create", nums(1<<30 + 1), "memory allocation error: block too big"},
		{Libbuffer, "readstring", with(nums(0, -1)...), "invalid argument #3 to 'readstring' (size)"},
		{Libbuffer, "readstring", with(nums(0, 4)...), oob},
		{Libbuffer, "writestring", with(Num(0), Str("a"), Num(-1)), "invalid argument #4 to 'writestring' (count)"},
		{Libbuffer, "writestring", with(Num(0), Str("a"), Num(2)), "string length overflow"},
		{Libbuffer, "writestring", with(Num(3), Str("a")), oob},
		{Libbuffer, "fill", with(nums(1, 1, -1)...), oob},
		{Libbuffer, "fill", with(nums(0, 1, 4)...), oob},
		{Libbuffer, "copy", with(Num(0), b, Num(1), Num(-1)), oob},
		{Libbuffer, "copy", with(Num(1), b), oob},
		{Libbuffer, "readbits", with(nums(0, 25)...), oob},
		{Libbuffer, "readbits", with(nums(-1, 1)...), oob},
		{Libbuffer, "readbits", with(nums(0, 33)...), "bit count is out of range of [0; 32]"},
		{Libbuffer, "writebits", with(nums(0, -1, 1)...), "bit count is out of range of [0; 32]"},
	}

	for _, kind := range []string{"i8", "u8", "i16", "u16", "i32", "u32", "f32", "f64"} {
		for _, offset := range []float64{-1, 3, 1 << 32, 1e300, math.NaN()} {
			cases = append(
				cases,
				errorCase{Libbuffer, "read" + kind, with(Num(offset)), oob},
				errorCase{Libbuffer, "write" + kind, with(nums(offset, 1)...), oob},
			)
		}
	}

	testErrors(t, cases)
}
