package main

import "testing"

// fidelityCase is a source together with its formatted and minified forms. An empty form isn't checked.
type fidelityCase struct {
	name, src, want, minified string
}

// checkFidelity checks the formatted and minified forms of each case, and that both parse and are stable when rendered again.
func checkFidelity(t *testing.T, cases []fidelityCase) {
	t.Helper()

	minify := func(src string) (string, error) {
		ok, res := Parse(src, Options{})
		if !ok {
			return "", parseErrors(res.Errors)
		}

		return res.Root.Minify(), nil
	}

	check := func(name, src, want string, render func(string) (string, error)) {
		if want == "" {
			return
		}

		got, err := render(src)
		if err != nil {
			t.Errorf("%s: error rendering: %v", name, err)
			return
		}

		if got != want {
			t.Errorf("%s: expected\n%s\ngot\n%s", name, want, got)
			return
		}

		if again, err := render(got); err != nil {
			t.Errorf("%s: output failed to parse: %v", name, err)
		} else if again != got {
			t.Errorf("%s: rendering again changed the output, expected\n%s\ngot\n%s", name, got, again)
		}
	}

	for _, tc := range cases {
		check(tc.name, tc.src, tc.want, formatSource)
		check(tc.name+" minified", tc.src, tc.minified, minify)
	}
}

// TestLongBracketTerminators checks that the content of a raw string or block comment ending in a bracket doesn't close it early.
func TestLongBracketTerminators(t *testing.T) {
	checkFidelity(t, []fidelityCase{
		{
			name: "a raw string ending in a bracket",
			src: "local x = [=[a]]=]",
			want: `local x = "a]"`,
			minified: "local x=[=[a]]=]",
		},
		{
			name: "a multi-line raw string ending in a bracket",
			src: "local x = [=[\na\nb]]=]",
			want: "local x = [=[\na\nb]]=]",
			minified: `local x="a\nb]"`,
		},
		{
			name: "a block comment ending in a bracket",
			src: "--[=[ a]]=]\nf()",
			want: "--[=[ a]]=]\nf()",
		},
	})
}

// TestCastBeforeLessThan checks that a cast at the end of the left operand of < is closed off by parentheses, since its type would otherwise take the < as the start of its type arguments.
func TestCastBeforeLessThan(t *testing.T) {
	checkFidelity(t, []fidelityCase{
		{
			name: "a cast",
			src: "f((a :: number) < b)",
			want: "f((a :: number) < b)",
			minified: "f((a::number)<b)",
		},
		{
			name: "a cast ending an operand",
			src: "f(a + (b :: number) < c)",
			want: "f((a + b :: number) < c)",
			minified: "f((a+b::number)<c)",
		},
		{
			name: "a cast in a parenthesised right operand",
			src: "f(a * (b + (c :: number)) < d)",
			want: "f(a * (b + c :: number) < d)",
			minified: "f(a*(b+c::number)<d)",
		},
		{
			name: "a cast under a unary operator",
			src: "f(-(a :: number) < b)",
			want: "f(-(a :: number) < b)",
			minified: "f(-(a::number)<b)",
		},
		{
			name: "a cast before another comparison",
			src: "f((a :: number) <= b)",
			want: "f(a :: number <= b)",
			minified: "f(a::number<=b)",
		},
	})
}

// TestInterpolatedTable checks that a table in an interpolated string is kept apart from the brace before it, since Luau rejects double braces.
func TestInterpolatedTable(t *testing.T) {
	checkFidelity(t, []fidelityCase{
		{
			name: "a table",
			src: "f(`a{ {1} }b`)",
			want: "f(`a{ { 1 }}b`)",
			minified: "f(`a{ {1}}b`)",
		},
	})
}

// TestTypeTableStringKeys checks that a type table key that isn't a valid identifier stays a string key.
func TestTypeTableStringKeys(t *testing.T) {
	checkFidelity(t, []fidelityCase{
		{
			name: "string keys",
			src: `type T = { ["a b"]: number, ["end"]: string, ["c"]: any, read ["1"]: nil }`,
			want: `type T = { ["a b"]: number, ["end"]: string, c: any, read ["1"]: nil }`,
			minified: `type T={["a b"]:number,["end"]:string,c:any,read["1"]:nil}`,
		},
	})
}

// TestArrayTypeAccess checks that an array type with a read or write indexer keeps its keyword.
func TestArrayTypeAccess(t *testing.T) {
	checkFidelity(t, []fidelityCase{
		{
			name: "read and write",
			src: "type A = { [number]: string }",
			want: "type A = { string }",
			minified: "type A={string}",
		},
		{
			name: "read only",
			src: "type A = { read [number]: string }",
			want: "type A = { read [number]: string }",
			minified: "type A={read[number]:string}",
		},
		{
			name: "write only shorthand",
			src: "type A = { write string }",
			want: "type A = { write [number]: string }",
			minified: "type A={write[number]:string}",
		},
	})
}

// TestLocalFunctionScope checks that a function using an outer variable with its own name isn't rewritten as a declaration, which would make it call itself.
func TestLocalFunctionScope(t *testing.T) {
	checkFidelity(t, []fidelityCase{
		{
			name: "a global",
			src: "local print = function(x) print(x) end",
			want: "local print = function(x)\n\tprint(x)\nend",
		},
		{
			name: "an outer local",
			src: "local f = g\nlocal f = function() return function() return f end end",
			want: "local f = g\nlocal f = function()\n\treturn function()\n\t\treturn f\n\tend\nend",
		},
		{
			name: "a parameter, a field, and a local of the same name inside",
			src: "local f = function(f) local f = f.f end",
			want: "local function f(f)\n\tlocal f = f.f\nend",
		},
	})
}

// TestDependentRequiresKeepOrder checks that requires that depend on their order aren't sorted.
func TestDependentRequiresKeepOrder(t *testing.T) {
	checkFidelity(t, []fidelityCase{
		{
			name: "a require using another",
			src: "local Z = require(script.Z)\nlocal A = require(Z.A)",
			want: "local Z = require(script.Z)\nlocal A = require(Z.A)",
		},
		{
			name: "requires sharing a name",
			src: "local x = require \"b\"\nlocal x = require \"a\"",
			want: "local x = require \"b\"\nlocal x = require \"a\"",
		},
		{
			name: "independent requires",
			src: "local b = require(script.b)\nlocal a = require \"z\"",
			want: "local a = require \"z\"\nlocal b = require(script.b)",
		},
	})
}

// TestStatementsStaySeparate checks that statements brought together by formatting aren't parsed as one call.
func TestStatementsStaySeparate(t *testing.T) {
	checkFidelity(t, []fidelityCase{
		{
			name: "an empty block between them",
			src: "local x = f do end (a or b)()",
			want: "local x = f;\n(a or b)()",
			minified: "local x=f\ndo end(a or b)()",
		},
		{
			name: "an empty block with a comment between them",
			src: "f()\ndo --[[c]] end\n(a or b)()",
			want: "f();\n--[[c]]\n(a or b)()",
		},
		{
			name: "an empty block in a function",
			src: "function f() x = -a.b do end; (a or b).c = 1 end",
			want: "function f()\n\tx = -a.b;\n\t(a or b).c = 1\nend",
		},
		{
			name: "sorted requires",
			src: "local b = require \"b\"\nlocal a = require \"a\";\n(a or b)()",
			want: "local a = require \"a\";\nlocal b = require \"b\";\n\n(a or b)()",
		},
		{
			name: "statements that don't end in a callable expression",
			src: "local x = 1 do end (a or b)() local y = f :: T do end (a or b)() x = f do end (a)()",
			want: "local x = 1\n(a or b)()\nlocal y = f :: T\n(a or b)()\nx = f\na()",
		},
	})
}

// TestMinifyStatementCalls checks that a minified statement ending in a call without parentheses isn't merged with the one after it.
func TestMinifyStatementCalls(t *testing.T) {
	checkFidelity(t, []fidelityCase{
		{
			name: "a string call",
			src: "f \"x\";\n(a or b)()",
			minified: "f\"x\";(a or b)()",
		},
		{
			name: "a table call",
			src: "local x = f {};\n(a or b)()",
			minified: "local x=f{};(a or b)()",
		},
		{
			name: "a type instantiation",
			src: "local x = f<<number>>;\n(a or b)()",
			minified: "local x=f<<number>>;(a or b)()",
		},
		{
			name: "statements that don't end in a callable expression",
			src: "type T = A\n(a or b)()\nlocal x\n(a or b)()\nlocal y = f :: T\n(a or b)()",
			minified: "type T=A(a or b)()local x(a or b)()local y=f::T(a or b)()",
		},
	})
}

// TestMinifyVarargConcat checks that a concatenation with ... isn't merged into one token.
func TestMinifyVarargConcat(t *testing.T) {
	checkFidelity(t, []fidelityCase{
		{
			name: "on each side",
			src: "f(... .. a .. ...)",
			minified: "f(... ..a.. ...)",
		},
	})
}

// TestWindowsLineEndings checks that a file with Windows line endings is written with one kind of line ending.
func TestWindowsLineEndings(t *testing.T) {
	checkFidelity(t, []fidelityCase{
		{
			name: "comments and strings",
			src: "f() -- a\r\n--[[ b\r\nc ]]\r\nlocal x = [[\r\na\r\nb]]\r\n",
			want: "f() -- a\n--[[ b\nc ]]\nlocal x = [[\na\nb]]",
		},
	})
}
