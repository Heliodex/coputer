package compile

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"

	"github.com/Heliodex/coputer/litecode/internal"
	. "github.com/Heliodex/coputer/litecode/types"
)

type Program struct {
	internal.Deserpath

	Filepath string
	Compiler Compiler
	RequireHistory []string
}

const Ext = ".luau"

var errOutsideRoot = errors.New("path is outside the program's directory")

// MakeCompiler creates a new compiler with the given optimisation level.
func MakeCompiler(o uint8) Compiler {
	return Compiler{
		Cache: &sync.Map{},
		O: o,
	}
}

func luauCompile(path string, o uint8) (bytecode []byte, err error) {
	cmd := exec.Command("luau-compile", "--binary", fmt.Sprintf("-O%d", o), path)

	return cmd.Output()
}

// Within reports whether a path is in a root directory.
func Within(root, path string) bool {
	rel, err := filepath.Rel(root, path)

	return err == nil && filepath.IsLocal(rel)
}

func compilePath(c Compiler, path string) (dp internal.Deserpath, err error) {
	if c.Cache != nil {
		if dp, ok := c.Cache.Load(path); ok {
			return dp.(internal.Deserpath), nil
		}
	}

	dp.Dbgpath = path + Ext

	// find if file at path exists
	if _, err := os.Stat(dp.Dbgpath); err != nil {
		if _, err := os.Stat(path); err != nil {
			return dp, errors.New("error finding file")
		}

		// main.luau directory
		dp.Dbgpath = path + "/main" + Ext
	}

	b, err := luauCompile(dp.Dbgpath, c.O)
	if err != nil {
		return dp, fmt.Errorf("compile file: %w", err)
	}

	// dbgpath has the extension and all
	if dp.Deserialised, err = Deserialise(b); err != nil {
		return dp, fmt.Errorf("deserialise bytecode: %w", err)
	}

	if c.Cache != nil {
		c.Cache.Store(path, dp)
	}

	return
}

// Compile compiles a program at a specific path to bytecode and returns its deserialised form. The first path compiled is that of a main file, and the program's own compiler then only compiles files in the same directory.
func Compile(c Compiler, path string) (p Program, err error) {
	if c.Root != "" && !Within(c.Root, path) {
		return p, errOutsideRoot
	}

	dp, err := compilePath(c, path)
	if err != nil {
		return
	}

	if c.Root == "" {
		c.Root = filepath.Dir(dp.Dbgpath)
	}

	return Program{
		Deserpath: dp,
		Filepath: path,
		Compiler: c,
	}, nil
}
