// package types holds type definitions used for interfacing with the Litecode VM.
package types

import (
	"sync"

	"github.com/Heliodex/coputer/litecode/internal"
)

type (
	// Compiler allows programs to be compiled and deserialised with a cache and given optimisation level. Copies share the cache, and can be used concurrently.
	Compiler struct {
		// Cache maps paths to their internal.Deserpath.
		Cache *sync.Map
		O uint8
		// Root is the directory that required modules must be in. It is empty for a compiler that hasn't compiled a main file.
		Root string
	}

	// Luau types

	// Val represents any possible Luau value. Luau type `any`
	Val = internal.Val

	// Function represents a native or wrapped Luau function. Luau type `function`
	Function struct {
		// Run is the native body of the function. Its coroutine argument is used to run the function in a coroutine.
		Run *func(*Coroutine, ...Val) ([]Val, error)
		Name string
		Co *Coroutine // if in a different coroutine
	}

	// Buffer represents a Luau byte buffer. Luau type`buffer`
	// As buffers are compared by reference, this type must always be used as a pointer.
	Buffer []byte

	// Vector represents a 3-wide or 4-wide vector value. Luau type `vector`
	Vector [4]float32

	// Env represents a global Luau environment.
	Env map[string]Val
)

// AddFn adds a function to the environment.
func (e *Env) AddFn(f Function) {
	if *e != nil {
		(*e)[f.Name] = FnVal(f)

		return
	}

	*e = Env{
		f.Name: FnVal(f),
	}
}
