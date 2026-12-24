package std

import (
	"errors"
	"fmt"

	"github.com/Heliodex/coputer/litecode/internal"
	. "github.com/Heliodex/coputer/litecode/types"
)

// resumeDepth is how many function calls starting a coroutine counts as, which bounds how deep coroutines can start each other.
const resumeDepth = 100

var (
	errClosed = errors.New("coroutine closed")
	Libcoroutine = NewLib([]Function{
		MakeFn("close", coroutine_close),
		MakeFn("create", coroutine_create),
		MakeFn("isyieldable", coroutine_isyieldable),
		MakeFn("resume", coroutine_resume),
		MakeFn("running", coroutine_running),
		MakeFn("status", coroutine_status),
		MakeFn("wrap", coroutine_wrap),
		MakeFn("yield", coroutine_yield),
	})
)

func coroutine_isyieldable(args Args) (r []Val, err error) {
	return args.Rets(Bool(true)), nil // phuck yo metamethod/C-call boundary
}

func coroutine_running(args Args) (r []Val, err error) {
	// fmt.Println("RUNNING")
	return args.Rets(CoVal(args.Co)), nil
}

func coroutine_yield(args Args) (r []Val, err error) {
	co := args.Co
	if co.Status == internal.CoRunning {
		// fmt.Println("C.Y suspending coroutine")
		co.Status = internal.CoSuspended
	}

	// fmt.Println("C.Y yielding")
	co.YieldChan <- internal.Yield{
		Rets: args.List,
	}

	// fmt.Println("C.Y yielded", "waiting for resume")
	r = <-co.ResumeChan

	// fmt.Println("C.Y resumed")
	if co.Status == internal.CoDead { // woken by being closed
		return nil, errClosed
	}

	return
}

func newCoroutine(body Function, currentCo *Coroutine) *Coroutine {
	// first time i actually ran into the channel axiom issues
	return &Coroutine{
		Function: body,
		Filepath: currentCo.Filepath,
		Dbgpath: currentCo.Dbgpath,
		YieldChan: make(chan internal.Yield, 1),
		ResumeChan: make(chan []Val, 1),
	}
}

func coroutine_create(args Args) (r []Val, err error) {
	f := args.GetFunction()

	return args.Rets(CoVal(newCoroutine(f, args.Co))), nil
}

// ngl this might be the easiest library yet (or at least because most of its functionality is coroutines in the main file instead of here)

func statusName(co *Coroutine) string {
	switch co.Status {
	case internal.CoNotStarted, internal.CoSuspended:
		return "suspended"
	case internal.CoRunning:
		return "running"
	case internal.CoNormal:
		return "normal"
	}

	return "dead"
}

func coroutine_close(args Args) (r []Val, err error) {
	co := args.GetCoroutine()

	switch co.Status {
	case internal.CoSuspended:
		// wake the coroutine so that it finishes, as its goroutine would otherwise be left waiting
		co.Status = internal.CoDead
		co.ResumeChan <- nil

		<-co.YieldChan
	case internal.CoRunning, internal.CoNormal:
		return nil, fmt.Errorf("cannot close %s coroutine", statusName(co))
	}

	co.Status = internal.CoDead

	return args.Rets(Bool(true)), nil
}

func coroutine_status(args Args) (r []Val, err error) {
	return args.Rets(Str(statusName(args.GetCoroutine()))), nil
}

// resume runs a coroutine from another one. ok is false if it is not in a state to be resumed.
func resume(caller, co *Coroutine, args []Val) (r []Val, ok bool, err error) {
	if co.Status != internal.CoNotStarted && co.Status != internal.CoSuspended {
		return nil, false, fmt.Errorf("cannot resume %s coroutine", statusName(co))
	}

	if co.Status == internal.CoNotStarted {
		co.Depth = caller.Depth + resumeDepth
	}

	caller.Status = internal.CoNormal
	r, err = co.Resume(args...)
	caller.Status = internal.CoRunning

	return r, true, err
}

func coroutine_resume(args Args) (r []Val, err error) {
	co := args.GetCoroutine()
	res, ok, err := resume(args.Co, co, args.List[1:])

	if !ok {
		return args.Rets(Bool(false), Str(err.Error())), nil
	}

	if err != nil {
		return
	}

	return append([]Val{Bool(true)}, res...), nil
}

func coroutine_wrap(args Args) (r []Val, err error) {
	f := args.GetFunction()
	co := newCoroutine(f, args.Co)

	return args.Rets(FnVal(fn("wrap", func(caller *Coroutine, args ...Val) (r []Val, err error) {
		r, _, err = resume(caller, co, args)

		return
	}))), nil
}
