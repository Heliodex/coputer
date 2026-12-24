package vm

import (
	"fmt"
	"os"
	"os/exec"
	"runtime/pprof"
	"strings"
	"testing"
	"time"

	. "github.com/Heliodex/coputer/litecode/types"
	"github.com/Heliodex/coputer/litecode/vm/compile"
	"github.com/Heliodex/coputer/litecode/vm/std"
)

const (
	benchDir = "../../test/benchmark"
	conformanceDir = "../../test/conformance"
	errorsDir = "../../test/error"
)

// litecodeE runs a program, returning its output, how long it took, and its error.
func litecodeE(t *testing.T, f string, c Compiler) (string, time.Duration, error) {
	t.Helper()

	p, err := compile.Compile(c, f)
	if err != nil {
		t.Fatal(err)
	}

	var b strings.Builder

	luau_print := std.MakeFn("print", func(args std.Args) (r []Val, err error) {
		for i, arg := range args.List {
			if i > 0 {
				b.WriteString("\t")
			}

			b.WriteString(std.ToString(arg))
		}

		b.WriteString("\n")

		return
	})

	var env Env

	env.AddFn(luau_print)

	co, _ := Load(p, env, TestArgs{})
	startTime := time.Now()
	_, err = co.Resume()

	return strings.ReplaceAll(b.String(), "\r\n", "\n"), time.Since(startTime), err
}

func litecode(t *testing.T, f string, c Compiler) (string, time.Duration) {
	t.Helper()

	o, d, err := litecodeE(t, f, c)
	if err != nil {
		t.Fatal(err)
	}

	return o, d
}

func luau(f string) (string, error) {
	cmd := exec.Command("luau", f+compile.Ext)

	o, err := cmd.Output()
	if err != nil {
		return "", err
	}

	return string(o), nil
}

func trimext(s string) string {
	return strings.TrimSuffix(s, compile.Ext)
}

// not using benchmark because i can do what i want
func TestBenchmark(t *testing.T) {
	files, err := os.ReadDir(benchDir)
	if err != nil {
		t.Fatal("error reading benchmark tests directory:", err)
	}

	f, err := os.Create("cpu.prof")
	if err != nil {
		t.Fatal(err)
	}

	pprof.StartCPUProfile(f)

	defer pprof.StopCPUProfile()

	// const onlyBench = "luauception"
	compilers := []Compiler{compile.MakeCompiler(0), compile.MakeCompiler(1), compile.MakeCompiler(2)}

	for _, f := range files {
		name := trimext(f.Name())

		// if name != onlyBench {
		// 	continue
		// }
		fmt.Println()
		t.Log("-- Benchmarking", name, "--")

		filename := fmt.Sprintf("%s/%s", benchDir, name)

		for o, compiler := range compilers {
			output, time := litecode(t, filename, compiler)

			t.Log("  --", o, "Time:", time, "--\n")
			fmt.Println(output)
		}
	}
}

func TestConformance(t *testing.T) {
	files, err := os.ReadDir(conformanceDir)
	if err != nil {
		t.Fatal("error reading conformance tests directory:", err)
	}

	// const onlyTest = "doubleloop"
	compilers := []Compiler{compile.MakeCompiler(0), compile.MakeCompiler(1), compile.MakeCompiler(2)}

	for _, f := range files {
		if f.IsDir() {
			continue
		}

		name := trimext(f.Name())

		// if name != onlyTest {
		// 	continue
		// }
		t.Log(" -- Testing", name, "--")

		filename := fmt.Sprintf("%s/%s", conformanceDir, name)

		og, err := luau(filename)
		if err != nil {
			fmt.Println("failed on filename", filename)
			t.Fatal("error running luau:", err)
		}

		// fix all newlines to be \n
		og = strings.ReplaceAll(og, "\r\n", "\n")

		for i, c := range compilers {
			fmt.Println("\no", i)

			o, _ := litecode(t, filename, c)
			if o != og {
				t.Errorf("%d output mismatch:\n-- Expected\n%s\n-- Got\n%s\n", i, og, o)
				fmt.Println()

				// print mismatch
				oLines := strings.Split(o, "\n")
				ogLines := strings.Split(og, "\n")

				for i, line := range ogLines[:min(len(ogLines), len(oLines))] {
					if line != oLines[i] {
						t.Errorf("mismatched line: \n%s\n%v\n%s\n%v\n", line, []byte(line), oLines[i], []byte(oLines[i]))
					}
				}

				t.FailNow()
			}
		}

		fmt.Println(og)
	}
}

func TestErrors(t *testing.T) {
	files, err := os.ReadDir(errorsDir)
	if err != nil {
		t.Fatal("error reading error tests directory:", err)
	}

	c1 := compile.MakeCompiler(1) // just test O1 for the time being

	// const onlyTest = "rfirst"

	for _, f := range files {
		fn := f.Name()
		if !strings.HasSuffix(fn, compile.Ext) {
			continue
		}

		name := trimext(fn)

		// if name != onlyTest {
		// 	continue
		// }
		t.Log(" -- Testing", name, "--\n")

		filename := fmt.Sprintf("%s/%s", errorsDir, name)

		_, _, lerr := litecodeE(t, filename, c1)
		if lerr == nil {
			t.Fatal("expected error, got nil")
		}

		errorname := fmt.Sprintf("%s/%s.txt", errorsDir, name)

		og, err := os.ReadFile(errorname)
		if err != nil {
			t.Fatal("error reading error file (meta lol):", err)
		}

		strog := strings.ReplaceAll(string(og), "{PATH}", errorsDir)
		strog = strings.ReplaceAll(strog, "\r\n", "\n")

		fmt.Println(lerr)
		fmt.Println()

		if lerr.Error() != strog {
			t.Fatalf("error mismatch:\n-- Expected\n%s\n-- Got\n%s", strog, lerr)
		}
	}
}
