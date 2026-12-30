package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Heliodex/coputer/ast/lex"
)

func TestErrorsMatchLuau(t *testing.T) {
	for _, test := range []struct {
		src string
		errors []string
	}{
		// the token found
		{
			src: "x = 1 end",
			errors: {"0,6 - 0,9 Expected <eof>, got 'end'"},
		},
		{
			src: "type x 1",
			errors: {
				"0,7 - 0,8 Expected '=' when parsing type alias, got '1'",
				"0,6 - 0,8 Expected type, got '1'",
				"0,7 - 0,8 Expected identifier when parsing expression, got '1'",
			},
		},
		{
			src: "x = é",
			errors: {"0,4 - 0,6 Expected identifier when parsing expression, got Unicode character U+e9"},
		},
		// where the unclosed token is
		{
			src: "(f",
			errors: {
				"0,2 - 0,2 Expected ')' (to close '(' at column 1), got <eof>",
				"0,0 - 0,2 Incomplete statement: expected assignment or a function call",
			},
		},
		{
			src: "x = (\nf",
			errors: {"1,1 - 1,1 Expected ')' (to close '(' at line 1), got <eof>"},
		},
		{
			src: "if a then\n",
			errors: {"1,0 - 1,0 Expected 'end' (to close 'then' at line 1), got <eof>"},
		},
		{
			src: "while a do\n\tdo\nend\n",
			errors: {
				"3,0 - 3,0 Expected 'end' (to close 'do' at line 1), got <eof>; did you forget to close 'do' at line 2?",
			},
		},
		// what was being parsed
		{
			src: "if a",
			errors: {"0,4 - 0,4 Expected 'then' when parsing if statement, got <eof>"},
		},
		{
			src: "x = if a b",
			errors: {
				"0,9 - 0,10 Expected 'then' when parsing if then else expression, got 'b'",
				"0,10 - 0,10 Expected 'else' when parsing if then else expression, got <eof>",
			},
		},
		// operators from other languages
		{
			src: "x = a && b || c != d",
			errors: {
				"0,6 - 0,8 Unexpected '&&'; did you mean 'and'?",
				"0,11 - 0,13 Unexpected '||'; did you mean 'or'?",
				"0,16 - 0,18 Unexpected '!='; did you mean '~='?",
			},
		},
		{
			src: "x = {1 2}",
			errors: {"0,7 - 0,8 Expected '}' (to close '{' at column 5), got '2'"},
		},
		{
			src: "x = {a = 1\n  b = 2}",
			errors: {"1,2 - 1,3 Expected ',' after table constructor element"},
		},
		// interpolated strings
		{
			src: "x = `a{b",
			errors: {"0,7 - 0,8 Malformed interpolated string; did you forget to add a '}'?"},
		},
		// numbers
		{
			src: "x = 0x1ffffffffffffffffg",
			errors: {"0,4 - 0,24 Malformed number"},
		},
		// there is no integer type, so no suffix for one
		{
			src: "x = 1i",
			errors: {"0,4 - 0,6 Malformed number"},
		},
		{
			src: "x = 0xFFi",
			errors: {"0,4 - 0,9 Malformed number"},
		},
		// types
		{
			src: "type A = b | c & d",
			errors: {"0,9 - 0,18 Mixing union and intersection types is not allowed; consider wrapping in parentheses."},
		},
		{
			src: "local x: = 1",
			errors: {"0,8 - 0,10 Expected type, got '='"},
		},
		{
			src: "type A = @native",
			errors: {
				"0,9 - 0,16 attributes are not allowed in declaration context",
				"0,16 - 0,16 Expected 'function', 'local function', 'const function', 'declare function' or a function type declaration after attribute, but got <eof> instead",
			},
		},
		// constants
		{
			src: "const f = 1 function f() end",
			errors: {"0,21 - 0,22 Variable 'f' is constant and may not be reassigned"},
		},
		{
			src: "const f = {} function f.a() end",
			errors: nil,
		},
		// attributes
		{
			src: "@[native, checked()] function f() end",
			errors: nil,
		},
		{
			src: "@native @[native] function f() end",
			errors: {"0,10 - 0,16 Cannot duplicate attribute '@native'"},
		},
		{
			src: "@[] function f() end",
			errors: {"0,0 - 0,3 Attribute list cannot be empty"},
		},
		{
			src: "@1 function f() end",
			errors: {
				"0,0 - 0,1 Attribute name is missing",
				"0,1 - 0,2 Expected 'function', 'local function', 'const function', 'declare function' or a function type declaration after attribute, but got '1' instead",
			},
		},
		{
			src: `@[deprecated{a = "b"}] function f() end`,
			errors: {
				"0,13 - 0,14 Unknown argument 'a' for @deprecated. Only string constants for 'use' and 'reason' are allowed",
			},
		},
		{
			src: `@[deprecated "a"] function f() end`,
			errors: {"0,13 - 0,16 Unknown argument type for @deprecated"},
		},
		{
			src: "do @native export function f() end end",
			errors: {"0,3 - 0,10 'export' may only be applied to top-level statements"},
		},
	} {
		_, res := Parse(test.src, {})

		var errors []string

		for _, err := range res.Errors {
			errors = append(errors, err.Location.String()+" "+err.Message)
		}

		if !slices.Equal(errors, test.errors) {
			t.Errorf("%q: expected errors\n%s\ngot\n%s", test.src, strings.Join(test.errors, "\n"), strings.Join(errors, "\n"))
		}
	}
}

func TestFatalErrors(t *testing.T) {
	ok, res := Parse("x = "+strings.Repeat("(", RecursionLimit+1), {})
	if ok || len(res.Errors) != 1 || !strings.HasPrefix(res.Errors[0].Message, "Exceeded allowed recursion depth; simplify your expression") {
		t.Errorf("expected only a recursion depth error, got %v", res.Errors)
	}

	// the partial result can still be printed
	if res.String() == "" {
		t.Error("expected a printable result")
	}

	if ok, res = Parse(strings.Repeat("do ", RecursionLimit+1), {}); ok || !strings.HasPrefix(res.Errors[0].Message, "Exceeded allowed recursion depth; simplify your block") {
		t.Errorf("expected a recursion depth error for nested blocks, got %v", res.Errors)
	}

	_, res = Parse(strings.Repeat("local\n1\n", ErrorLimit), {})

	if last := res.Errors[len(res.Errors)-1]; len(res.Errors) != ErrorLimit+1 || last.Message != fmt.Sprintf("Reached error limit (%d)", ErrorLimit) {
		t.Errorf("expected the last error to report the error limit, got %d errors ending in %q", len(res.Errors), last.Message)
	}
}

func TestHotComments(t *testing.T) {
	_, res := Parse("--!strict \nlocal x --!native\n", {})
	if len(res.HotComments) != 2 {
		t.Fatalf("expected 2 hot comments, got %v", res.HotComments)
	}

	if hot := res.HotComments[0]; hot.Content != "strict" || !hot.Header {
		t.Errorf("unexpected header comment %v", hot)
	}

	if hot := res.HotComments[1]; hot.Content != "native" || hot.Header {
		t.Errorf("unexpected comment after the header %v", hot)
	}
}

// TestLongTypes checks that types next to each other don't add up to the recursion depth.
func TestLongTypes(t *testing.T) {
	for _, src := range []string{
		"type A = { " + strings.Repeat("a: number, ", RecursionLimit) + "}",
		"type A = (" + strings.Repeat("(a), ", RecursionLimit) + "b) -> ()",
		"type A = B<" + strings.Repeat("{a}, ", RecursionLimit) + "b>",
	} {
		if ok, res := Parse(src, {}); !ok {
			t.Errorf("%.20q...: %v", src, res.Errors)
		}
	}
}

// The expected errors, locations and nodes in this file come from Luau 0.745's luau-ast.
func parseOne[T any](t *testing.T, src string) (T, Result) {
	t.Helper()

	_, res := Parse(src, {
		StoreCstData: true,
	})
	if len(res.Root.Body) == 0 {
		t.Fatalf("%q: expected a statement, got errors %v", src, res.Errors)
	}

	stat, ok := any(res.Root.Body[0]).(T)
	if !ok {
		t.Fatalf("%q: unexpected statement %T", src, res.Root.Body[0])
	}

	return stat, res
}

func TestCstPositions(t *testing.T) {
	loop, res := parseOne[*AstStatForIn](t, "for a, b in c, d, e do end")
	cst, ok := res.Cst(loop)

	if !ok {
		t.Fatal("expected the loop to have a CST")
	}

	if want := []lex.Position{
		{
			Column: 13,
		},
		{
			Column: 16,
		},
	}; !slices.Equal(cst.(CstStatForIn).ValuesCommaPositions, want) {
		t.Errorf("expected value commas at %v, got %v", want, cst.(CstStatForIn).ValuesCommaPositions)
	}

	for src, style := range map[string]CstQuotes{`x = "a"`: CstQuotes_Double, "x = 'a'": CstQuotes_Single} {
		assign, res := parseOne[*AstStatAssign](t, src)
		cst, _ := res.Cst(assign.Values[0])

		if got := CstQuotes(cst.(CstExprConstantString).QuoteStyle); got != style {
			t.Errorf("%s: expected %v quotes, got %v", src, style, got)
		}
	}
}

func TestLocations(t *testing.T) {
	check := func(name string, got lex.Location, want string) {
		t.Helper()

		if got.String() != want {
			t.Errorf("%s: expected location %s, got %s", name, want, got)
		}
	}
	assign, _ := parseOne[*AstStatAssign](t, "x = 1;")

	check("statement with a semicolon", assign.Location, "0,0 - 0,6")

	call, _ := parseOne[*AstStatExpr](t, "f();")

	check("call statement with a semicolon", call.Location, "0,0 - 0,4")
	check("call", call.Expr.GetLocation(), "0,0 - 0,3")

	function, _ := parseOne[*AstStatLocalFunction](t, "local function f() end")

	check("local function name", function.Name.Location, "0,15 - 0,16")
	check("local function body", function.Func.Location, "0,0 - 0,22")

	alias, _ := parseOne[*AstStatTypeAlias](t, "type A = (a)")

	check("type group", alias.Type.GetLocation(), "0,9 - 0,12")

	attributed, _ := parseOne[*AstStatFunction](t, "@[deprecated{}] function f() end")

	check("attribute with arguments", attributed.Func.Attributes[0].Location, "0,2 - 0,14")
}

func TestLoopErrorStatements(t *testing.T) {
	broken, _ := parseOne[*AstStatError](t, "break")

	if _, ok := broken.Statements[0].(*AstStatBreak); !ok {
		t.Errorf("expected break to give a break statement, got %T", broken.Statements[0])
	}

	continued, _ := parseOne[*AstStatError](t, "continue")

	if _, ok := continued.Statements[0].(*AstStatContinue); !ok {
		t.Errorf("expected continue to give a continue statement, got %T", continued.Statements[0])
	}
}

// TestRepeatScope checks that the condition of a repeat loop can use the locals of its block.
func TestRepeatScope(t *testing.T) {
	stat, res := parseOne[*AstStatRepeat](t, "repeat local a = 1 until a")

	if _, ok := stat.Condition.(AstExprLocal); !ok {
		t.Errorf("expected the condition to be a local, got %T", stat.Condition)
	}

	if len(res.Errors) > 0 {
		t.Errorf("unexpected errors %v", res.Errors)
	}
}
