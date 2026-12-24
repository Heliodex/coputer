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
