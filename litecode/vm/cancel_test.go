package vm

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Heliodex/coputer/litecode/internal"
	. "github.com/Heliodex/coputer/litecode/types"
	"github.com/Heliodex/coputer/litecode/vm/compile"
)

// Programs share the libraries and a compiler's cache, and run at the same time. This is only useful with the race detector.
func TestConcurrent(t *testing.T) {
	dir := t.TempDir()

	for name, src := range map[string]string{
		"main": "local n = 0\nfor _, lib in { math, string, table } do for k in lib do n += 1 end end\nreturn require('./module') and n\n",
		"module": "return {}\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name)+compile.Ext, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	c := compile.MakeCompiler(1)

	var wg sync.WaitGroup

	for range 8 {
		wg.Go(func() {
			p, err := compile.Compile(c, filepath.Join(dir, "main"))
			if err != nil {
				t.Error(err)
				return
			}

			co, _ := Load(p, nil, TestArgs{})

			if _, err := co.Resume(); err != nil {
				t.Error(err)
			}
		})
	}

	wg.Wait()
}

func TestPanic(t *testing.T) {
	co := Coroutine{
		YieldChan: make(chan internal.Yield, 1),
		Function: fn(func(*Coroutine, ...Val) ([]Val, error) {
			panic("oh no")
		}),
	}

	if _, err := co.Resume(); err == nil || err.Error() != "internal error: oh no" {
		t.Errorf("expected internal error, got %v", err)
	}
}

// expectGoroutines waits for the number of goroutines to go back down to n.
func expectGoroutines(t *testing.T, n int) {
	t.Helper()

	for range 200 {
		if runtime.NumGoroutine() <= n {
			return
		}

		time.Sleep(10 * time.Millisecond)
	}

	t.Errorf("%d goroutines left, expected %d", runtime.NumGoroutine(), n)
}

// loadSource loads a program from its files, the first of which is called main.
func loadSource(t *testing.T, files map[string]string) (*Coroutine, func()) {
	t.Helper()

	dir := t.TempDir()

	for name, src := range files {
		if err := os.WriteFile(filepath.Join(dir, name)+compile.Ext, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	p, err := compile.Compile(compile.MakeCompiler(1), filepath.Join(dir, "main"))
	if err != nil {
		t.Fatal(err)
	}

	co, cancel := Load(p, nil, TestArgs{})

	return &co, cancel
}

// A cancelled program must stop even if it never calls anything. The cancellation check lives at loop back-edges, so this covers each loop form the compiler emits: JUMPBACK (while/repeat), FORNLOOP (numeric for) and FORGLOOP (generic for). It must also stop wherever the loop is.
func TestCancel(t *testing.T) {
	const loop = "local n = 0\nwhile true do n += 1 end\n"

	programs := map[string]map[string]string{
		"coroutine": {
			"main": "coroutine.wrap(function() " + loop + " end)()\n",
		},
		"forgen": {
			"main": "local function it() return 1 end\nlocal n = 0\nfor v in it do n += v end\n",
		},
		"fornum": {
			"main": "local n = 0\nfor i = 1, math.huge do n += 1 end\n",
		},
		"module": {
			"main": "require('./module')\n",
			"module": loop,
		},
		"repeat": {
			"main": "local n = 0\nrepeat n += 1 until false\n",
		},
		"while": {
			"main": loop,
		},
	}

	for name, files := range programs {
		t.Run(name, func(t *testing.T) {
			before := runtime.NumGoroutine()
			co, cancel := loadSource(t, files)
			done := make(chan error)

			go func() {
				_, err := co.Resume()
				done <- err
			}()

			time.Sleep(20 * time.Millisecond)
			cancel()

			select {
			case err := <-done:
				if !errors.Is(err, errCancelled) {
					t.Errorf("expected cancellation error, got %v", err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("program did not stop after cancel")
			}

			expectGoroutines(t, before)
		})
	}
}

// No goroutines may be left behind by a program, whichever way it ends.
func TestGoroutinesEnd(t *testing.T) {
	const suspend = "for i = 1, 50 do coroutine.wrap(function() coroutine.yield() error() end)() end\n"

	programs := map[string]string{
		"call error": suspend + "local x = nil\nx()\n",
		"library error": suspend + "string.rep()\n",
		"library error in coroutine": suspend + "coroutine.wrap(function() string.rep() end)()\n",
		"return": suspend,
		"yield": suspend + "coroutine.yield(1)\n",
	}

	for name, src := range programs {
		t.Run(name, func(t *testing.T) {
			before := runtime.NumGoroutine()
			co, cancel := loadSource(t, map[string]string{"main": src})

			if _, err := co.Resume(); strings.Contains(name, "error") != (err != nil) {
				t.Errorf("unexpected error: %v", err)
			}

			cancel()
			expectGoroutines(t, before)
		})
	}
}

// Running out of stack can't be recovered from in Go, so recursion must be stopped before that, including through library functions.
func TestStackOverflow(t *testing.T) {
	programs := map[string]string{
		"coroutine": "local function f() return 1 + f() end\ncoroutine.wrap(f)()\n",
		"gsub": "local function f(s) return string.gsub(s, 'a', f) end\nf('a')\n",
		"main": "local function f() return 1 + f() end\nf()\n",
		"sort": "local t = { 1, 2 }\nlocal function f() table.sort(t, f) return true end\nf()\n",
	}

	for name, src := range programs {
		t.Run(name, func(t *testing.T) {
			co, _ := loadSource(t, map[string]string{"main": src})

			if _, err := co.Resume(); err == nil || !strings.HasSuffix(err.Error(), "\nstack overflow") {
				t.Error("expected stack overflow")
			}
		})
	}
}
