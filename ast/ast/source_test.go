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

// TestSourceStrings checks that strings keep their value through luau-ast's JSON and back to source.
func TestSourceStrings(t *testing.T) {
	checkSources(t, []sourceCase{
		{"escapes", `local x = "a\tb\n\\n\"\0\0001\127\255é"`, `local x = 'a\tb\n\\n"\0\0001\127\255é'`},
		{"a backslash before a u", `local x = "\\u0041"`, `local x = "\\u0041"`},
		{"a multi-line string starting with a newline and ending in a bracket", "local x = \"\\na]\"", "local x = [=[\n\na]]=]"},
		{"an interpolated string", "local x = `a\\n\\{\\`{ {1} }\\0011`", "local x = `a\\n\\{\\`{ { 1 }}\\0011`"},
		{"a string type", `type T = "a\nb"`, "type T = [[a\nb]]"},
	})
}
