package std

import (
	"strings"
	"testing"

	. "github.com/Heliodex/coputer/litecode/types"
)

var findSink []Val

// A capture forces the pattern engine and pushCaptures.
func BenchmarkFindCaptures(b *testing.B) {
	for s := strings.Repeat("ab", 1<<16); b.Loop(); {
		r, err := stringFindAux(s, "a(b)a", 1, false, true)
		if err != nil {
			b.Fatal(err)
		}

		findSink = r
	}
}

func TestPatternErrors(t *testing.T) {
	cases := []struct {
		s, p, want string
	}{
		{
			s: "abc",
			p: "[",
			want: "malformed pattern (missing ']')",
		},
		{
			s: "abc",
			p: "%",
			want: "malformed pattern (ends with '%')",
		},
		{
			s: "abc",
			p: "(a",
			want: "unfinished capture",
		},
		{
			s: "abc",
			p: "%2",
			want: "invalid capture index %2",
		},
		{
			s: "abc",
			p: "(",
			want: "unfinished capture",
		},
		{
			s: "abc",
			p: "[%a",
			want: "malformed pattern (missing ']')",
		},
		{
			s: "abc",
			p: "[^",
			want: "malformed pattern (missing ']')",
		},
		{
			s: strings.Repeat("a", 200),
			p: strings.Repeat("a?", 200),
			want: "pattern too complex",
		},
		{
			s: strings.Repeat("a", 200),
			p: strings.Repeat("[a]?", 200),
			want: "pattern too complex",
		},
	}

	for _, c := range cases {
		_, err := stringFindAux(c.s, c.p, 1, false, true)
		if err == nil {
			t.Errorf("find(%q, %q): expected error, got nil", c.s, c.p)
			continue
		}

		if err.Error() != c.want {
			t.Errorf("find(%q, %q) error = %q, want %q", c.s, c.p, err, c.want)
		}
	}
}

// benchFind runs stringFindAux (the engine behind string.find) over a 1 MiB string of 'a's, which is what the bigstring script stresses.
func benchFind(b *testing.B, p string) {
	s := strings.Repeat("a", 1<<20)

	b.SetBytes(int64(len(s)))

	for b.Loop() {
		r, err := stringFindAux(s, p, 1, false, true)
		if err != nil {
			b.Fatal(err)
		}

		findSink = r
	}
}

// Anchored lazy star: expands one byte at a time from the start.
func BenchmarkFindAnchoredLazy(b *testing.B) {
	benchFind(b, "^a-.?$")
}

// Anchored greedy star that succeeds: expands to the whole run, then backs off once.
func BenchmarkFindAnchoredStar(b *testing.B) {
	benchFind(b, "^a*.?$")
}

// Anchored greedy star that fails: expands to the whole run, then backs off over every position.
func BenchmarkFindAnchoredStarMiss(b *testing.B) {
	benchFind(b, "^a*.?b$")
}

// No special characters, so it takes the plain search path.
func BenchmarkFindPlain(b *testing.B) {
	benchFind(b, "b")
}

// renderResults formats a result list the way a Luau caller would see it, for compact assertions.
func renderResults(r []Val) string {
	parts := make([]string, len(r))

	for i, v := range r {
		parts[i] = ToString(v)
	}

	return strings.Join(parts, " ")
}

func findResults(s, p string) (string, error) {
	r, err := stringFindAux(s, p, 1, false, true)
	if err != nil {
		return "", err
	}

	return renderResults(r), nil
}

// TestPatternFindUnit pins the matcher's behaviour without needing to compile and diff against reference Luau, so regressions surface in a plain go test.
func TestPatternFindUnit(t *testing.T) {
	cases := []struct {
		s, p, want string
	}{
		{
			s: "hello world",
			p: "o w",
			want: "5 7",
		},
		{
			s: "hello",
			p: "l+",
			want: "3 4",
		},
		{
			s: "hello",
			p: "(l+)",
			want: "3 4 ll",
		},
		{
			s: "hello",
			p: "()ll()",
			want: "3 4 3 5",
		},
		{
			s: "abc123",
			p: "%d+",
			want: "4 6",
		},
		{
			s: "abc",
			p: "^b",
			want: "nil",
		},
		{
			s: "abc",
			p: "c$",
			want: "3 3",
		},
		{
			s: "abc",
			p: "b$",
			want: "nil",
		},
		{
			s: "abc",
			p: "[a-c]+",
			want: "1 3",
		},
		{
			s: "abc",
			p: "a.c",
			want: "1 3",
		},
		{
			s: "(abc)",
			p: "%(abc%)",
			want: "1 5",
		},
		{
			s: "a%b",
			p: "%%",
			want: "2 2",
		},
		{
			s: "(nested (x))",
			p: "%b()",
			want: "1 12",
		},
		{
			s: "hello world",
			p: "%f[%w]world",
			want: "7 11",
		},
		{
			s: "abcabc",
			p: "(abc)%1",
			want: "1 6 abc",
		},
		{
			s: "hello",
			p: ".",
			want: "1 1",
		},
		{
			s: "a.b",
			p: "%.",
			want: "2 2",
		},
		{
			s: "abc",
			p: "",
			want: "1 0",
		},
		{
			s: "",
			p: "",
			want: "1 0",
		},
		{
			s: "aaa",
			p: "^a*$",
			want: "1 3",
		},
		{
			s: "aaa",
			p: "b*",
			want: "1 0",
		},
		{
			s: "aaab",
			p: "a*",
			want: "1 3",
		},
		{
			s: "aaab",
			p: "a-",
			want: "1 0",
		},
		{
			s: "abc",
			p: "%a+",
			want: "1 3",
		},
		{
			s: "abc",
			p: "%A+",
			want: "nil",
		},
		{
			s: "a b",
			p: "%s",
			want: "2 2",
		},
		{
			s: "Hello",
			p: "%u",
			want: "1 1",
		},
		{
			s: "Hello",
			p: "%l",
			want: "2 2",
		},
		{
			s: "abc",
			p: "[^b]+",
			want: "1 1",
		},
		{
			s: "abc",
			p: "b-",
			want: "1 0",
		},
		// '?' on a literal, both the taken and skipped paths of the inlined optional
		{
			s: "a",
			p: "a?",
			want: "1 1",
		},
		{
			s: "b",
			p: "a?",
			want: "1 0",
		},
		{
			s: "ab",
			p: "^a?b$",
			want: "1 2",
		},
		{
			s: "b",
			p: "^a?b$",
			want: "1 1",
		},
		{
			s: "abc",
			p: "^a?b?c$",
			want: "1 3",
		},
		{
			s: "ac",
			p: "^a?b?c$",
			want: "1 2",
		},
		{
			s: "bc",
			p: "^a?b?c$",
			want: "1 2",
		},
		{
			s: "xbc",
			p: "^a?b?c$",
			want: "nil",
		},
		// '$' as a literal rather than an anchor, and as the end anchor
		{
			s: "a$b",
			p: "a$",
			want: "nil",
		},
		{
			s: "a$a",
			p: "$",
			want: "4 3",
		},
		{
			s: "a$a",
			p: ".$",
			want: "3 3",
		},
		{
			s: "a$a",
			p: ".%$",
			want: "1 2",
		},
		{
			s: "a$a",
			p: ".$.",
			want: "1 3",
		},
		{
			s: "a$a",
			p: "$$",
			want: "nil",
		},
		// balanced match against an empty subject, which used to index out of range
		{
			s: "",
			p: "a*%b()",
			want: "nil",
		},
		{
			s: "()",
			p: "%b()",
			want: "1 2",
		},
		{
			s: "a(b)c",
			p: "a%b()c",
			want: "1 5",
		},
		{
			s: "deadbeef",
			p: "%x+",
			want: "1 8",
		},
		{
			s: "hello",
			p: "%z",
			want: "nil",
		},
		{
			s: "12345712301-helloworld8yeah",
			p: "([0-7%l%-]+)",
			want: "1 22 12345712301-helloworld",
		},
	}

	for _, c := range cases {
		got, err := findResults(c.s, c.p)
		if err != nil {
			t.Errorf("find(%q, %q): unexpected error %v", c.s, c.p, err)
			continue
		}

		if got != c.want {
			t.Errorf("find(%q, %q) = %q, want %q", c.s, c.p, got, c.want)
		}
	}
}

func gsubResults(s, p, repl string) (string, error) {
	r, err := string_gsub({
		Co: {},
		Name: "gsub",
		List: {Str(s), Str(p), Str(repl)},
	})
	if err != nil {
		return "", err
	}

	return renderResults(r), nil
}

func TestPatternGsubUnit(t *testing.T) {
	cases := []struct {
		s, p, repl, want string
	}{
		{
			s: "hello",
			p: "l+",
			repl: "L",
			want: "heLo 1",
		},
		{
			s: "hello",
			p: "l",
			repl: "L",
			want: "heLLo 2",
		},
		{
			s: "abc",
			p: "%a",
			repl: "x",
			want: "xxx 3",
		},
		{
			s: "hello world",
			p: "(%w+)",
			repl: "<%1>",
			want: "<hello> <world> 2",
		},
		{
			s: "abc",
			p: ".",
			repl: "%0%0",
			want: "aabbcc 3",
		},
	}

	for _, c := range cases {
		got, err := gsubResults(c.s, c.p, c.repl)
		if err != nil {
			t.Errorf("gsub(%q, %q, %q): unexpected error %v", c.s, c.p, c.repl, err)
			continue
		}

		if got != c.want {
			t.Errorf("gsub(%q, %q, %q) = %q, want %q", c.s, c.p, c.repl, got, c.want)
		}
	}
}
