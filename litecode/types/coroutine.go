package types

import (
	"errors"
	"fmt"
	"runtime"
	"slices"

	"github.com/Heliodex/coputer/litecode/internal"
)

type (
	// debugging stores debugging information for a coroutine.
	debugging struct {
		Line uint32
		// enabled bool
		// opcode  uint8
		Name string
	}

	// Coroutine represents a Luau coroutine, including the main coroutine. Luau type `thread`
	// As coroutines are compared by reference, this type must always be used as a pointer.
	Coroutine struct {
		Function
		Env

		Filepath, Dbgpath string // actually does well here
		RequireHistory []string // prevents cyclic module dependencies
		YieldChan chan internal.Yield
		ResumeChan chan []Val
		Dbg debugging
		Compiler // for require()
		internal.Status
		ProgramArgs // idk how

		// File is the source of the fields that depend on the file whose code is running: Env, Filepath, Dbgpath, RequireHistory, Compiler, and ProgramArgs. It is nil until the coroutine runs its first Luau function.
		File *Coroutine
		// Depth is the number of active calls of Luau functions.
		Depth int
		// err is the error that ended the coroutine, if it was raised with Error.
		err error
		// rets is a reusable buffer for native function results, so returning a small list does not allocate. The caller must consume the returned slice before the next native call on this coroutine.
		rets []Val
	}
)

var errNotSuspended = errors.New("cannot resume non-suspended coroutine")

// Error ends the coroutine with an error. It never returns, and must be called from the coroutine's own goroutine.
func (co *Coroutine) Error(err error) {
	co.err = &internal.CoError{
		Line: co.Dbg.Line,
		Dbgname: co.Dbg.Name,
		Path: co.Dbgpath,
		Sub: err,
	}

	runtime.Goexit() // startCoroutine yields the error
}

// Rets returns a shared result buffer containing vals, for native functions to return without allocating. Only valid until the next native call on this coroutine.
func (co *Coroutine) Rets(vals ...Val) []Val {
	co.rets = append(co.rets[:0], vals...)

	return co.rets
}

func startCoroutine(co *Coroutine, args []Val) {
	var y internal.Yield

	// deferred, so that it also runs when the coroutine ends through Error or a panic
	defer func() {
		// a panic in any goroutine would stop the whole process, including every other program
		if p := recover(); p != nil {
			y = internal.Yield{
				Err: fmt.Errorf("internal error: %v", p),
			}
		} else if co.err != nil {
			y.Err = co.err
		}

		co.Status = internal.CoDead
		co.YieldChan <- y
	}()

	y.Rets, y.Err = (*co.Run)(co, args...)
}

// Resume executes the coroutine with the provided arguments, starting it with the given arguments if it is not already started, otherwise resuming it and passing the argument values back to the yielded function.
func (co *Coroutine) Resume(args ...Val) (r []Val, err error) {
	switch co.Status {
	case internal.CoNotStarted:
		co.Status = internal.CoRunning

		// args may be registers of the caller, which it can change while the coroutine is suspended
		go startCoroutine(co, slices.Clone(args))
	case internal.CoSuspended:
		co.Status = internal.CoRunning
		co.ResumeChan <- args
	default:
		return nil, errNotSuspended
	}

	y := <-co.YieldChan

	return y.Rets, y.Err
}
