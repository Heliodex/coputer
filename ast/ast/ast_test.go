package ast

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"time"
)

type NumberTest struct {
	In float64
	Out string
}

const (
	AstDir = "../test/ast"
	// AstDumpDir has the expected descriptions of ASTs from luau-ast. Those in AstDir are descriptions of the ASTs from the parser in ../parse, which have a different format.
	AstDumpDir = "../test/ast2"
	BenchmarkDir = "../test/benchmark"
	ConformanceDir = "../test/conformance"
	Ext = ".luau"
)

// Numbers in AST will never be negative (they'll be a positive number with a unary minus operator)
var numberTests = []NumberTest{
	{
		In: 0,
		Out: "0",
	},
	{
		In: math.Copysign(0, -1),
		Out: "-0",
	}, // luau does have support for -0 but it's equal (==) to 0 (unless stringified or written in a buffer)
	{
		In: 1,
		Out: "1",
	},
	{
		In: 1 / float64(3),
		Out: "0.3333333333333333",
	},
	{
		In: 1 / float64(7),
		Out: "0.14285714285714285",
	},
	{
		In: 4e7,
		Out: "4e7",
	},
	{
		In: 4e99,
		Out: "4e99",
	},
	{
		In: 0.1 + 0.2,
		Out: "0.3",
	},
	{
		In: 0.5,
		Out: "0.5",
	},
	{
		In: 1e308,
		Out: "1e308",
	},
	{
		In: 1e-308,
		Out: "1e-308",
	},
	{
		In: 3e-308,
		Out: "3e-308",
	},
	{
		In: 5e-324,
		Out: "5e-324",
	},
	{
		In: 3e-324,
		Out: "5e-324",
	}, // precision
	{
		In: 2e-324,
		Out: "0",
	},
	// {1<<20, "1048576"},
	{
		In: math.Inf(1),
		Out: "math.huge",
	},
	{
		In: math.Inf(-1),
		Out: "-math.huge",
	},
	{
		In: 600_851_475_143,
		Out: "600851475143",
	},
	{
		In: 6_008_514_751_430,
		Out: "6.00851475143e12",
	},
}

func TestNumberToSource(t *testing.T) {
	for _, tt := range numberTests {
		fmt.Println(tt.Out)

		if out := NumberToSource(Number(tt.In)); tt.Out != out {
			t.Errorf("expected %q, got %q", tt.Out, out)
		}
	}
}

// decodeFile gets the AST of the file at path from luau-ast, reporting false when luau-ast can't write it.
func decodeFile(t *testing.T, path string) (AST, bool) {
	t.Helper()

	out, err := LuauAst(path)
	if err != nil {
		t.Fatal("error running luau-ast:", err)
	}

	ast, err := DecodeAST(out)

	if _, ok := errors.AsType[*json.SyntaxError](err); ok {
		// luau-ast leaves out the commas around the types of an explicit type instantiation
		t.Logf("skipping %s, luau-ast wrote invalid JSON: %v", path, err)
		return {}, false
	}

	if err != nil {
		t.Fatalf("error decoding AST of %s: %v", path, err)
	}

	return ast, true
}

func trimext(s string) string {
	return strings.TrimSuffix(s, Ext)
}

func TestAST(t *testing.T) {
	files, err := os.ReadDir("../" + AstDumpDir)
	if err != nil {
		t.Fatal("error reading AST tests directory:", err)
	}

	for _, f := range files {
		fn := f.Name()
		if !strings.HasSuffix(fn, Ext) {
			continue
		}

		name := trimext(fn)

		t.Run(name, func(t *testing.T) {
			filename := fmt.Sprintf("../%s/%s", AstDumpDir, name)

			out, err := LuauAst(filename + Ext)
			if err != nil {
				// the old declare class syntax is rejected by newer versions of luau-ast
				if strings.Contains(err.Error(), "Parse errors were encountered") {
					t.Skip("syntax not supported by this version of luau-ast:", err)
				}

				t.Fatal("error running luau-ast:", err)
			}

			ast, err := DecodeAST(out)
			if err != nil {
				t.Fatal("error decoding AST:", err)
			}

			expected, err := os.ReadFile(filename + ".txt")
			if err != nil {
				t.Fatal("error reading expected output:", err)
			}

			if got := ast.String(); got != string(expected) {
				t.Errorf("output mismatch:\n-- Expected\n%s\n-- Got\n%s\n", expected, got)
			}
		})
	}
}

func parseFile(t *testing.T, f os.DirEntry, dir string) {
	fn := f.Name()
	if !strings.HasSuffix(fn, Ext) {
		return
	}

	name := trimext(fn)

	t.Log(" -- Testing", name, "--")

	filename := fmt.Sprintf("../%s/%s", dir, name)

	if name == "luauception" {
		return
		// fmt.Println("⚠️ WARNING! ⚠️ This test takes about a minute to run. It will also eat all of your RAM.")
	}

	st := time.Now()

	decodeFile(t, filename+Ext)
	fmt.Println("decoded in", time.Since(st))
}

func TestParsing(t *testing.T) {
	files1, err := os.ReadDir("../" + BenchmarkDir)
	if err != nil {
		t.Fatal("error reading benchmark tests directory:", err)
	}

	files2, err := os.ReadDir("../" + ConformanceDir)
	if err != nil {
		t.Fatal("error reading conformance tests directory:", err)
	}

	for _, f := range files1 {
		parseFile(t, f, BenchmarkDir)
	}

	for _, f := range files2 {
		parseFile(t, f, ConformanceDir)
	}
}

func sourceFiles(t *testing.T, dir string) {
	files, err := os.ReadDir("../" + dir)
	if err != nil {
		t.Fatal("error reading benchmark tests directory:", err)
	}

	for _, f := range files {
		fn := f.Name()
		if !strings.HasSuffix(fn, Ext) {
			continue
		}

		name := trimext(fn)

		// yk the deal, this one takes forever
		// if name == "abomination" {
		// continue
		// }
		t.Log(" -- Testing", name, "--")

		filename := fmt.Sprintf("../%s/%s", dir, name)

		content, err := os.ReadFile(filename + Ext)
		if err != nil {
			t.Fatal("error reading test file:", err)
		}

		ast, ok := decodeFile(t, filename+Ext)
		if !ok {
			continue
		}

		src, err := ast.Source(string(content))
		if err != nil {
			t.Fatal("error getting source from AST:", err)
		}

		fmt.Println(src)
	}
}

func TestSourceAST(t *testing.T) {
	sourceFiles(t, AstDir)
}

func TestSourceConformance(t *testing.T) {
	sourceFiles(t, ConformanceDir)
}
