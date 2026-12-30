package std

import (
	"math"
	"testing"

	. "github.com/Heliodex/coputer/litecode/types"
)

func TestGlobalErrors(t *testing.T) {
	globals := NewLib(Globals)
	cases := []errorCase{
		{
			globals,
			"tonumber",
			[]Val{Bool(true), Num(16)},
			"invalid argument #1 to 'tonumber' (string expected, got boolean)",
		},
	}

	for _, base := range []float64{-1, 0, 1, 37, 1e300, math.NaN()} {
		cases = append(cases, errorCase{
			globals,
			"tonumber",
			[]Val{Str("1"), Num(base)},
			"invalid argument #2 to 'tonumber' (base out of range)",
		})
	}

	for _, path := range []string{"", "a", ".", "..", "x/", "/"} {
		cases = append(cases, errorCase{
			globals,
			"require",
			[]Val{Str(path)},
			"require path must start with a valid prefix: ./ or ../",
		})
	}

	testErrors(t, cases)
}

func TestMathErrors(t *testing.T) {
	const want = "invalid argument #3 to 'clamp' (max must be greater than or equal to min)"

	testErrors(t, []errorCase{
		{Libmath, "clamp", nums(5, 3, 1), want},
		{Libmath, "clamp", nums(5, math.NaN(), 3), want},
		{Libmath, "clamp", nums(5, 1, math.NaN()), want},
	})
}

func TestUtf8Errors(t *testing.T) {
	testErrors(t, []errorCase{
		{Libutf8, "char", nums(65, 0x110000), "invalid argument #2 to 'char' (value out of range)"},
		{Libutf8, "char", nums(-1), "invalid argument #1 to 'char' (value out of range)"},
		{
			Libutf8,
			"codepoint",
			[]Val{Str("abc"), Num(0)},
			"invalid argument #2 to 'codepoint' (out of range)",
		},
		{
			Libutf8,
			"codepoint",
			[]Val{Str("abc"), Num(-10)},
			"invalid argument #2 to 'codepoint' (out of range)",
		},
		{
			Libutf8,
			"codepoint",
			[]Val{Str("abc"), Num(10)},
			"invalid argument #3 to 'codepoint' (out of range)",
		},
		{Libutf8, "codepoint", []Val{Str("")}, "invalid argument #3 to 'codepoint' (out of range)"},
		{Libutf8, "codepoint", []Val{Str("\xff")}, "invalid UTF-8 code"},
		{
			Libutf8,
			"len",
			[]Val{Str("abc"), Num(5)},
			"invalid argument #2 to 'len' (initial position out of string)",
		},
		{
			Libutf8,
			"len",
			[]Val{Str("abc"), Num(0)},
			"invalid argument #2 to 'len' (initial position out of string)",
		},
		{
			Libutf8,
			"len",
			[]Val{Str("abc"), Num(1), Num(10)},
			"invalid argument #3 to 'len' (final position out of string)",
		},
		{
			Libutf8,
			"offset",
			[]Val{Str("abc"), Num(1), Num(5)},
			"invalid argument #3 to 'offset' (position out of range)",
		},
		{
			Libutf8,
			"offset",
			[]Val{Str("abc"), Num(1), Num(1e300)},
			"invalid argument #3 to 'offset' (position out of range)",
		},
		{Libutf8, "offset", []Val{Str("é"), Num(1), Num(2)}, "initial position is a continuation byte"},
	})
}

func TestVectorErrors(t *testing.T) {
	v := VecVal(Vector{5, 5, 5})

	testErrors(t, []errorCase{
		{
			Libvector,
			"clamp",
			[]Val{v, VecVal(Vector{4, 1, 1}), VecVal(Vector{3, 3, 3})},
			"invalid argument #3 to 'clamp' (max.x must be greater than or equal to min.x)",
		},
		{
			Libvector,
			"clamp",
			[]Val{v, VecVal(Vector{1, 1, 4}), VecVal(Vector{3, 3, 3})},
			"invalid argument #3 to 'clamp' (max.z must be greater than or equal to min.z)",
		},
	})
}
