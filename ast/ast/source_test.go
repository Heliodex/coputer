package ast

import (
	"errors"
	"os/exec"
	"testing"
)

// sourceCase is a source and the source it is converted to through its AST.
type sourceCase struct {
	name, src, want string
}

// checkSources checks the source generated for each case, and that the result is stable when converted again.
func checkSources(t *testing.T, cases []sourceCase) {
	t.Helper()

	convert := func(src string) (string, error) {
		out, err := LuauAstInput([]byte(src))
		if err != nil {
			return "", err
		}

		ast, err := DecodeAST(out)
		if err != nil {
			return "", err
		}

		return ast.Source(src)
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := convert(tc.src)
			if errors.Is(err, exec.ErrNotFound) {
				t.Skip("luau-ast isn't installed")
			}

			if err != nil {
				t.Fatal("error converting source:", err)
			}

			if got != tc.want+"\n" {
				t.Fatalf("expected\n%s\ngot\n%s", tc.want, got)
			}

			if again, err := convert(got); err != nil || again != got {
				t.Errorf("converting again gave an error or a different result: %v\n%s", err, again)
			}
		})
	}
}

// TestSourceKeepsMeaning checks the parts of a program that a careless conversion loses or breaks.
func TestSourceKeepsMeaning(t *testing.T) {
	checkSources(t, {
		{
			name: "declared types",
			src: "const x: number = 1\nlocal function f(a: b.C, ...: string): ...any\n\treturn a\nend",
			want: "const x: number = 1\nlocal function f(a: b.C, ...: string): ...any\n\treturn a\nend",
		},
		{
			name: "an exported type",
			src: "export type T<U> = A & (B | U)",
			want: "export type T<U> = A & (B | U)",
		},
		{
			name: "type table keys",
			src: `type T = { ["a b"]: number, ["end"]: string, c: any }`,
			want: `type T = { ["a b"]: number, ["end"]: string, c: any }`,
		},
		{
			name: "an attribute on an anonymous function",
			src: "local f = @native function()\n\treturn 1\nend",
			want: "local f = @native function()\n\treturn 1\nend",
		},
		{
			name: "a condition with a local",
			src: "if local x = f() then\n\tg(if const y = x then y else 1)\nend",
			want: "if local x = f() then\n\tg(if const y = x then y else 1)\nend",
		},
		{
			name: "a nested elseif",
			src: "do\n\tif a then\n\t\tb()\n\telse\n\t\tif c then\n\t\t\td()\n\t\tend\n\tend\nend",
			want: "do\n\tif a then\n\t\tb()\n\telseif c then\n\t\td()\n\tend\nend",
		},
		{
			name: "an else with a comment",
			src: "if a then\n\tb()\nelse\n\t-- why\n\tif c then\n\t\td()\n\tend\nend",
			want: "if a then\n\tb()\nelse\n\t-- why\n\tif c then\n\t\td()\n\tend\nend",
		},
		{
			name: "statements starting with parentheses",
			src: "local x = f;\n(g or h)()\ndo\n\t-- why\n\t(g or h)()\nend",
			want: "local x = f\n;(g or h)()\ndo\n\t-- why\n\t(g or h)()\nend",
		},
		{
			name: "comments at the edges",
			src: "-- first\nf()\n-- last",
			want: "-- first\nf()\n-- last",
		},
	})
}

// TestSourceStrings checks that strings keep their value through luau-ast's JSON and back to source.
func TestSourceStrings(t *testing.T) {
	checkSources(t, {
		{
			name: "escapes",
			src: `local x = "a\tb\n\\n\"\0\0001\127\255é"`,
			want: `local x = 'a\tb\n\\n"\0\0001\127\255é'`,
		},
		{
			name: "a backslash before a u",
			src: `local x = "\\u0041"`,
			want: `local x = "\\u0041"`,
		},
		{
			name: "a multi-line string starting with a newline and ending in a bracket",
			src: `local x = "\na]"`,
			want: "local x = [=[\n\na]]=]",
		},
		{
			name: "an interpolated string",
			src: "local x = `a\\n\\{\\`{ {1} }\\0011`",
			want: "local x = `a\\n\\{\\`{ { 1 }}\\0011`",
		},
		{
			name: "a string type",
			src: `type T = "a\nb"`,
			want: "type T = [[a\nb]]",
		},
	})
}
