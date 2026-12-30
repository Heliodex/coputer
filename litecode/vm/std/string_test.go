package std

import (
	"math"
	"strings"
	"testing"

	. "github.com/Heliodex/coputer/litecode/types"
)

var stringSink []Val

// These call the native string functions directly. Each returns a freshly allocated []Val, which is the per-call allocation the VM then copies into registers.

func BenchmarkStringByte(b *testing.B) {
	s := strings.Repeat("abcdefghij", 100)
	args := Args{
		Co: &Coroutine{},
		Name: "byte",
		List: []Val{Str(s), Num(1), Num(10)},
	}

	for b.Loop() {
		args.pos = 0

		r, err := string_byte(args)
		if err != nil {
			b.Fatal(err)
		}

		stringSink = r
	}
}

func BenchmarkStringChar(b *testing.B) {
	args := Args{
		Co: &Coroutine{},
		Name: "char",
		List: []Val{Num(104), Num(105), Num(33)},
	}

	for b.Loop() {
		args.pos = 0

		r, err := string_char(args)
		if err != nil {
			b.Fatal(err)
		}

		stringSink = r
	}
}

func BenchmarkStringFormat(b *testing.B) {
	args := Args{
		Co: &Coroutine{},
		Name: "format",
		List: []Val{Str("%d:%s:%.3f"), Num(42), Str("x"), Num(1.5)},
	}

	for b.Loop() {
		args.pos = 0

		r, err := string_format(args)
		if err != nil {
			b.Fatal(err)
		}

		stringSink = r
	}
}

func BenchmarkStringSub(b *testing.B) {
	s := strings.Repeat("abcdefghij", 100)
	args := Args{
		Co: &Coroutine{},
		Name: "sub",
		List: []Val{Str(s), Num(10), Num(20)},
	}

	for b.Loop() {
		args.pos = 0

		r, err := string_sub(args)
		if err != nil {
			b.Fatal(err)
		}

		stringSink = r
	}
}

func TestStringErrors(t *testing.T) {
	big := Str(strings.Repeat("a", 1<<20))
	constant := func(v Val) Val {
		return FnVal(MakeFn("constant", func(Args) ([]Val, error) {
			return []Val{v}, nil
		}))
	}

	testErrors(t, []errorCase{
		{Libstring, "byte", []Val{big, Num(1), Num(-1)}, "stack overflow (string slice too long)"},
		{Libstring, "char", nums(65, 256), "invalid argument #2 to 'char' (invalid value)"},
		{Libstring, "char", nums(-1), "invalid argument #1 to 'char' (invalid value)"},
		{Libstring, "format", []Val{Str("%"), Num(1)}, "invalid option '%' to 'format'"},
		{Libstring, "format", []Val{Str("%5"), Num(1)}, "invalid option '%' to 'format'"},
		{Libstring, "format", []Val{Str("%d%"), Num(1)}, "missing argument #3 to 'format'"},
		{Libstring, "format", []Val{Str("%++++++d"), Num(1)}, "invalid format (repeated flags)"},
		{Libstring, "format", []Val{Str("%123d"), Num(1)}, "invalid format (width or precision too long)"},
		{Libstring, "gsub", []Val{Str("a"), Str("a"), Str("%")}, "invalid use of '%' in replacement string"},
		{
			Libstring,
			"gsub",
			[]Val{Str("a"), Str("a"), Str("%a")},
			"invalid use of '%' in replacement string",
		},
		{Libstring, "gsub", []Val{Str("a"), Str("a"), Str("%2")}, "invalid capture index"},
		{
			Libstring,
			"gsub",
			[]Val{Str("a"), Str("a"), constant(Bool(true))},
			"invalid replacement value (a boolean)",
		},
		{
			Libstring,
			"gsub",
			[]Val{Str("a"), Str("a"), constant(TableVal(&Table{}))},
			"invalid replacement value (a table)",
		},
		{Libstring, "rep", []Val{Str("ab"), Num(math.MaxInt32)}, "resulting string too large"},
		{Libstring, "split", []Val{Str(strings.Repeat(",", 1<<26))}, "table overflow"},
		{Libstring, "sub", []Val{Str("a")}, "missing argument #2 to 'sub' (number expected)"},
	})
}
