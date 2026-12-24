// package vm implements Litecode's deterministic Luau virtual machine and standard library toolkit.
package vm

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync/atomic"

	// unsafe code paths removed... for now

	"github.com/Heliodex/coputer/litecode/internal"
	. "github.com/Heliodex/coputer/litecode/types"
	"github.com/Heliodex/coputer/litecode/vm/compile"
	"github.com/Heliodex/coputer/litecode/vm/std"
)

type (
	// var VectorSize = 4
	// var AllowProxyErrors = false

	upval struct {
		Val

		store *Val
	}

	// program is the state shared by every module of a running program.
	program struct {
		alive atomic.Bool
		// requireCache stores the return of each module, as it's the only one that's relevant. A module which is still running has nil.
		requireCache map[string]Val
		// coroutines holds every coroutine that has been started and not finished, whose goroutines would otherwise be left waiting after the program ends.
		coroutines map[*Coroutine]struct{}
		ended bool
	}

	// module is the state shared by every function of a file.
	module struct {
		*program

		// file is never run; its fields are given to the coroutines which run the file's functions.
		file *Coroutine
		protoList []*internal.Proto
	}

	closure struct {
		*module

		proto *internal.Proto
		upvals []*upval
	}
)

const (
	luau_multret = -1
	// maxDepth is the most function calls that can be active in a coroutine, the same as in the reference implementation. The error at the limit can be handled, unlike running out of stack in Go.
	maxDepth = 19999
)

var (
	errReadonly = errors.New("attempt to modify a readonly table")
	errNilIndex = errors.New("table index is nil")
	errNaNIndex = errors.New("table index is NaN")
	errCancelled = errors.New("program execution cancelled")
	errStackOverflow = errors.New("stack overflow")

	// The only global environment, never mutated (yes, it only stores string keys)
	exts = map[string]Val{
		"args": TableVal(std.Libargs), // custom
		"bit32": TableVal(std.Libbit32),
		"buffer": TableVal(std.Libbuffer),
		"coroutine": TableVal(std.Libcoroutine),
		"math": TableVal(std.Libmath),
		"string": TableVal(std.Libstring),
		"table": TableVal(std.Libtable),
		"utf8": TableVal(std.Libutf8),
		"vector": TableVal(std.Libvector),
		// fuck os
		// and debug

		"_VERSION": Str("Luau"), // todo: custom
	}
)

// Small float helpers for the interpreter's arithmetic fast paths. Every one is trivially inlinable, so the common number-on-number case skips the std call, its interface argument/return plumbing, and the error result.
func fadd(a, b float64) float64 {
	return a + b
}

func falsy(v Val) bool {
	if IsNil(v) {
		return true
	}

	b, ok := AsBool(v)

	return ok && !b
}

func init() {
	for _, g := range std.Globals {
		exts[g.Name] = FnVal(g)
	}

	// Traversing a table caches its order in it, which programs running concurrently must not do to the libraries they share
	for _, lib := range exts {
		if t, ok := AsTable(lib); ok {
			t.Next(NilVal)
		}
	}
}

func fdiv(a, b float64) float64 {
	return a / b
}

func fidiv(a, b float64) float64 {
	return math.Floor(a / b)
}

func fmod(a, b float64) float64 {
	return a - float64(b*math.Floor(a/b)) // the conversion prevents a fused multiply-add, which would give different results on different architectures
}

func fmul(a, b float64) float64 {
	return a * b
}

// Functions and Tables are used as pointers normally, as they need to be hashed

func fn(f func(*Coroutine, ...Val) (r []Val, err error)) Function {
	return Function{
		Run: &f,
	}
}

func fsub(a, b float64) float64 {
	return a - b
}

func invalidConcat(t1, t2 string) error {
	return fmt.Errorf("attempt to concatenate %s with %s", t1, t2)
}

func invalidFor(pos, t string) error {
	return fmt.Errorf("invalid 'for' %s (number expected, got %s)", pos, t)
}

func invalidIndex(ta string, v Val) error {
	tb := std.TypeOf(v)

	if s, ok := AsString(v); ok {
		tb = fmt.Sprintf("'%v'", s)
	}

	return fmt.Errorf("attempt to index %v with %v", ta, tb)
}

func gettable(k, v Val) (Val, error) {
	if t, ok := AsTable(v); ok {
		return t.Get(k), nil
	}

	if t, ok := AsVector(v); ok { // direction,,, and mmmagnitude!! oh yeah!!11!!
		switch ks, _ := AsString(k); ks {
		case "X", "x": // yes, we'll allow the capitalised versions anyway
			return Num(float64(t[0])), nil // alright, who's the wise guy whose idea it was to put a float32 on the stack
		case "Y", "y":
			return Num(float64(t[1])), nil
		case "Z", "z":
			return Num(float64(t[2])), nil
			// case "w", "W":
			// 	return Num(float64(t[3])), nil
		}
	}

	return NilVal, invalidIndex(std.TypeOf(v), k)
}

func getImport(count uint8, ki *[3]string, env Env) (imp Val, err error) {
	if imp = exts[ki[0]]; IsNil(imp) {
		imp = env[ki[0]]
	}

	for i := uint8(1); i < count && err == nil; i++ {
		imp, err = gettable(Str(ki[i]), imp)
	}

	return
}

func invalidIter(t string) error {
	return fmt.Errorf("attempt to iterate over a %s value", t)
}

func invalidLength(t string) error {
	return fmt.Errorf("attempt to get length of a %s value", t)
}

func missingMethod(ta string, v Val) error {
	tb := std.TypeOf(v)

	if s, ok := AsString(v); ok {
		tb = fmt.Sprintf("'%v'", s)
	}

	return fmt.Errorf("attempt to call missing method %v of %v", tb, ta)
}

// moveStack copies b values from src to the stack at t, filling with nils and expanding the stack if necessary. Expanding it moves the registers, so open upvalues are pointed to the new ones.
func moveStack(stack *[]Val, openUpvals []*upval, src []Val, b, t int32) {
	if l := t + b - int32(len(*stack)) + 1; l > 0 { // graah stack expansion
		*stack = append(*stack, make([]Val, l)...)

		for n, uv := range openUpvals {
			if uv != nil {
				uv.store = &(*stack)[n]
			}
		}
	}

	for i := range b {
		if i >= int32(len(src)) {
			(*stack)[t+i] = NilVal
			continue
		}

		(*stack)[t+i] = src[i]
	}
}

// for gloop lel
func forgloop(pc *int32, i *internal.Inst, stack *[]Val, openUpvals []*upval, co *Coroutine) (err error) {
	res := int32(uint8(i.Aux)) // number of loop variables
	v := (*stack)[i.A]

	if s, ok := AsFunction(v); ok {
		// fmt.Println("IT func", fn, (*stack)[A+1], (*stack)[A+2])
		vals, err := (*s.Run)(co, (*stack)[i.A+1], (*stack)[i.A+2])
		if err != nil {
			return err
		}

		moveStack(stack, openUpvals, vals, res, i.A+3)
		// fmt.Println(A+3, (*stack)[i.A+3])
		if IsNil((*stack)[i.A+3]) {
			*pc += 2

			return nil
		}
	} else if s, ok := AsTable(v); ok {
		// Resume from the last key; FORGPREP sets it to nil to start from the first pair.
		nk, nv, _, hasNext := s.Next((*stack)[i.A+2])
		if !hasNext {
			*pc += 2

			return
		}

		// The slice literal's backing array stays on the stack (moveStack does not retain it), so this does not allocate or escape
		moveStack(stack, openUpvals, []Val{nk, nv}, res, i.A+3)
	} else {
		return invalidIter(std.TypeOf(v))
	}

	(*stack)[i.A+2] = (*stack)[i.A+3]
	*pc += i.D + 1

	return
}

func namecall(pc, top *int32, i *internal.Inst, code []internal.Inst, stack *[]Val, openUpvals []*upval, co *Coroutine) (err error) {
	kv := MustString(i.K)
	v := (*stack)[i.B]
	(*stack)[i.A+1] = v

	if t, ok := AsTable(v); ok {
		call := t.GetHash(i.K)
		if IsNil(call) {
			return missingMethod(std.TypeOf(v), i.K)
		}

		(*stack)[i.A] = call

		return
	}

	str, ok := AsString(v)
	if !ok {
		return invalidIndex(std.TypeOf(v), i.K)
	}

	// format is the only string method, as string interpolation compiles to it
	if kv != "format" {
		return missingMethod(std.TypeOf(v), i.K)
	}

	// The call instruction always follows, so handle it here too
	callInst := code[*pc+1]
	end := callInst.A + int32(callInst.B)

	if callInst.B == 0 {
		end = *top
	}

	f, err := std.Fmtstring(str, std.Args{
		Co: co,
		List: (*stack)[callInst.A+2 : end],
		Name: "format",
	})
	if err != nil {
		return
	}

	retCount := int32(callInst.C) - 1

	if retCount == luau_multret {
		retCount = 1
		*top = callInst.A + retCount
	}

	moveStack(stack, openUpvals, co.Rets(Str(f)), retCount, callInst.A)

	*pc += 2 // -- adjust for aux, Skip next CALL instruction

	return
}

func uncallableType(v string) error {
	return fmt.Errorf("attempt to call a %s value", v)
}

// enclose wraps and sets upvalues for a closure, and places it on the stack at A
func enclose(pc *int32, A uint8, cl closure, code []internal.Inst, stack *[]Val, openUpvals *[]*upval, upvals []*upval) {
	nups := cl.proto.Nups
	cl.upvals = make([]*upval, nups)
	(*stack)[A] = FnVal(wrapclosure(cl))

	// fmt.Println("WRAPPING WITH", uvs)

	// fmt.Println("nups", nups)
	for n := range nups {
		switch pseudo := code[*pc+1]; pseudo.A {
		case 0: // -- value
			cl.upvals[n] = &upval{
				Val: (*stack)[pseudo.B],
			}
		case 1: // -- reference
			// -- references dont get handled by DUPCLOSURE
			idx := pseudo.B

			// fmt.Println("index", idx, len(openUpvals))
			// for si, sv := range *stack {
			// 	fmt.Printf("  [%d] = %v\n", si, sv)
			// }
			var prev *upval

			if idx < uint8(len(*openUpvals)) {
				prev = (*openUpvals)[idx]
			}

			if prev == nil {
				prev = &upval{
					store: &(*stack)[idx],
				}
				l := int(idx) - len(*openUpvals) + 1
				*openUpvals = append(*openUpvals, make([]*upval, max(l, 0))...)
				(*openUpvals)[idx] = prev
			}

			cl.upvals[n] = prev
			// fmt.Println("set upvalue", i, "to", prev)
		case 2: // -- upvalue
			cl.upvals[n] = upvals[pseudo.B]
		}

		*pc++
	}
}

func handleRequire(pr *program, p compile.Program, co *Coroutine) (rets []Val, err error) {
	if c, ok := pr.requireCache[p.Filepath]; ok {
		if IsNil(c) {
			return nil, errors.New("cyclic module dependency")
		}

		return co.Rets(c), nil
	}

	pr.requireCache[p.Filepath] = NilVal

	// since environments only store global libraries etc, using the same env here should be fine??
	c2 := loadmodule(p, co.Env, pr, co.ProgramArgs)

	reqrets, err := c2.Resume()
	if err != nil {
		return
	}

	if c2.Status != internal.CoDead {
		return nil, errors.New("module can not yield")
	}

	if len(reqrets) != 1 { // i have no reqrets
		return nil, errors.New("module must return a single value")
	}

	// finally, weird reference implementation behaviour fixed
	ret := reqrets[0]
	if !IsTable(ret) && !IsFunction(ret) {
		return nil, errors.New("module must return a table or function")
	}

	pr.requireCache[p.Filepath] = ret

	return co.Rets(ret), nil
}

func call(top *int32, A int32, B, C uint8, pr *program, stack *[]Val, openUpvals []*upval, co *Coroutine) (err error) {
	l := int32(len(*stack))
	if A > l {
		return fmt.Errorf("stack index out of range: %d > %d", A, len(*stack))
	}

	f := (*stack)[A]
	fn, ok := AsFunction(f)

	if !ok {
		return uncallableType(std.TypeOf(f))
	}

	var params int32

	if B == 0 {
		params = *top - A
	} else {
		params = int32(B)
	}

	// fmt.Println(A, B, C, (*stack)[A], params)
	// fmt.Println("calling with", (*stack)[A+1:][:params-1])

	start := A + 1
	if start < 0 {
		return fmt.Errorf("stack start index out of range: %d < 0", start)
	}

	end := params - 1 + start
	if end > l {
		return fmt.Errorf("stack end index out of range: %d > %d", end, len(*stack))
	}

	if start > end {
		return fmt.Errorf("invalid stack bounds: start %d > end %d", start, end)
	}

	retList, err := (*fn.Run)(co, (*stack)[start:end]...) // not inclusive
	// fmt.Println("upvals2", len(upvals))
	if err != nil {
		return
	}

	// the program ended while this coroutine was suspended
	if co.Status == internal.CoDead {
		return errCancelled
	}

	// fmt.Println("retlist", retList)
	// fmt.Println("resultt", retList)
	retCount := int32(len(retList))

	// fmt.Println("COUNT", retCount)
	if retCount == 1 { // require() calls should return only 1 value anyway
		// by which I mean that compile.Program is the value type returned by the require() implementation. The script has been compiled and packaged as this value.
		// This never goes on the stack; it's intercepted here to run the coroutine of the require()'d script and get its returns.
		// Internally, require() therefore looks like it returns just one value. The required script itself, when run, could return more than one value, though if this happens it'll get smited in handleRequire().
		if p, ok := AsObject(retList[0]).(compile.Program); ok {
			// it's a require
			// fmt.Println("REQUIRE", lc.filepath)

			// When require() is itself the body of a coroutine, it doesn't know the caller's compiler
			if p.Compiler = co.Compiler; !compile.Within(p.Compiler.Root, p.Filepath) {
				return errors.New("module is outside the program's directory")
			}

			// We intercept here, rather than in the require() implementation itself (global_require()), because we have the toWrap value available here which includes the require cache and all that useful jazz
			if retList, err = handleRequire(pr, p, co); err != nil {
				return
			}
		}
	}

	if C == 0 {
		*top = A + retCount
	} else {
		retCount = int32(C - 1)
	}

	moveStack(stack, openUpvals, retList, retCount, A)

	return
}

func execute(cl closure, stack, vargsList []Val, co *Coroutine) (r []Val, err error) {
	p, upvals, alive := cl.proto, cl.upvals, &cl.alive

	var (
		// int32 > uint32 lel
		pc, top int32
		openUpvals []*upval
	)

	// a a a a
	// stayin' alive
	// fmt.Println("starting with upvals", upvals)
	code, lineInfo, protos := p.Code, p.InstLineInfo, p.Protos

	// Recording the line on every instruction is measurable, so only write it when an error escapes. Errors raised by std functions go through co.Error and never return, so those call sites set the line explicitly before calling.
	defer func() {
		if err != nil {
			co.Dbg.Line = lineInfo[pc]
		}
	}()

	// Cancellation is checked only at loop back-edges and calls rather than on every instruction. Every loop reaches one of JUMPBACK/FORNLOOP/FORGLOOP (JUMPX for very large bodies), and recursion goes through a call, so a runaway program still stops promptly while the hot path stops loading the flag.
	for co.Dbg.Name = p.Dbgname; ; {
		// fmt.Println(top)

		// if len(upvals) > 0 {
		// 	fmt.Println("upval", upvals[0])
		// }

		// Take a pointer rather than copying the whole 48-byte instruction on every dispatch; the code slice is immutable during execution.
		i := &code[pc]

		// fmt.Println("OP", i.Opcode, "at pc", pc)
		switch op := i.Opcode; op {
		case 0: // NOP
			// -- Do nothing
			pc++
		case 2: // LOADNIL
			stack[i.A] = NilVal
			pc++
		case 3: // LOADB
			stack[i.A] = Bool(i.B == 1)
			pc += int32(i.C) + 1
		case 4: // LOADN
			stack[i.A] = Num(float64(i.D)) // never put an int on the stack
			pc++
		case 5: // LOADK
			// fmt.Println("LOADK", i.A, i.K)
			stack[i.A] = i.K
			pc++
		case 6: // MOVE
			// we should (ALMOST) never have to change the size of the stack (p.maxstacksize)
			stack[i.A] = stack[i.B]
			pc++
		case 7: // GETGLOBAL
			kv, ok := AsString(i.K)
			if !ok {
				return nil, fmt.Errorf("invalid constant type for GETGLOBAL: %T", i.K)
			}

			// fmt.Println("GETTING GLOBAL", kv, "from", co.Env)
			if e, ok := exts[kv]; ok {
				stack[i.A] = e
			} else {
				stack[i.A] = co.Env[kv]
			}

			pc += 2 // -- adjust for aux
		case 8: // SETGLOBAL
			// LOL
			kv, ok := AsString(i.K)
			if !ok {
				return nil, fmt.Errorf("invalid constant type for SETGLOBAL: %T", i.K)
			}

			if _, ok := exts[kv]; ok {
				return nil, fmt.Errorf("attempt to redefine global '%s'", kv)
			}

			return nil, fmt.Errorf("attempt to set global '%s'", kv)
		case 9: // GETUPVAL
			if uv := upvals[i.B]; uv.store == nil {
				stack[i.A] = uv.Val
			} else {
				// fmt.Println("GETTING UPVAL", uv)
				// fmt.Println("Setting stacka to", uv.store[uv.index])
				stack[i.A] = *uv.store
			}

			pc++
		case 10: // SETUPVAL
			if uv := upvals[i.B]; uv.store == nil {
				uv.Val = stack[i.A]
			} else {
				*uv.store = stack[i.A]
			}

			pc++
		case 11: // CLOSEUPVALS
			// only the variables from A up are going out of scope
			for n := int(i.A); n < len(openUpvals); n++ {
				uv := openUpvals[n]
				if uv == nil {
					continue
				}

				// fmt.Println("closing upvalue", uv)
				uv.Val = *uv.store
				uv.store = nil
				openUpvals[n] = nil
				// fmt.Println("closed", uv)
			}

			pc++
		case 12: // GETIMPORT
			if stack[i.A], err = getImport(i.KC, i.KI, co.Env); err != nil {
				return
			}

			pc += 2 // -- adjust for aux
		case 13: // GETTABLE
			if stack[i.A], err = gettable(stack[i.C], stack[i.B]); err != nil {
				return
			}

			pc++
		case 14: // SETTABLE
			idx := stack[i.C]
			t, ok := AsTable(stack[i.B]) // SETTABLE or SETTABLEKS on a Vector actually does return "attempt to index vector with 'whatever'"

			if !ok {
				return nil, invalidIndex(std.TypeOf(stack[i.B]), idx)
			}

			if t.Readonly {
				return nil, errReadonly
			}

			if IsNil(idx) {
				return nil, errNilIndex
			}

			if f, ok := AsNum(idx); ok && math.IsNaN(f) {
				return nil, errNaNIndex
			}

			// fmt.Println("SETTABLE", idx, stack[i.A])
			t.Set(idx, stack[i.A])

			pc++
		case 15: // GETTABLEKS
			if stack[i.A], err = gettable(i.K, stack[i.B]); err != nil {
				return
			}

			pc += 2 // -- adjust for aux
		case 16: // SETTABLEKS
			idx := i.K
			t, ok := AsTable(stack[i.B])

			if !ok {
				// fmt.Println("indexing", std.TypeOf(stack[i.B]), "with", idx)
				return nil, invalidIndex(std.TypeOf(stack[i.B]), idx)
			}

			if t.Readonly {
				return nil, errReadonly
			}

			if IsNil(idx) {
				return nil, errNilIndex
			}

			t.Set(idx, stack[i.A])

			pc += 2 // -- adjust for aux
		case 17: // GETTABLEN
			idx := int(i.C) + 1
			t, ok := AsTable(stack[i.B])

			if !ok {
				// fmt.Println("gettableninvalidindex")
				return nil, invalidIndex(std.TypeOf(stack[i.B]), Num(float64(idx)))
			}

			stack[i.A] = t.GetInt(idx)
			pc++
		case 18: // SETTABLEN
			idx := int(i.C) + 1
			t, ok := AsTable(stack[i.B])

			if !ok {
				// fmt.Println("gettableninvalidindex")
				return nil, invalidIndex(std.TypeOf(stack[i.B]), Num(float64(idx)))
			}

			if t.Readonly {
				return nil, errReadonly
			}

			// fmt.Println("SETTABLEN", i.C+1, stack[i.A])
			t.SetInt(idx, stack[i.A])

			pc++
		case 19: // NEWCLOSURE
			cl.proto = cl.protoList[protos[i.D]]

			enclose(&pc, uint8(i.A), cl, code, &stack, &openUpvals, upvals)

			pc++
		case 20: // NAMECALL
			if !alive.Load() {
				return nil, errCancelled
			}

			co.Dbg.Line = lineInfo[pc]
			pc++

			if err = namecall(&pc, &top, i, code, &stack, openUpvals, co); err != nil {
				return
			}
		case 21: // CALL
			if !alive.Load() {
				return nil, errCancelled
			}

			co.Dbg.Line = lineInfo[pc]

			if err = call(&top, i.A, i.B, i.C, cl.program, &stack, openUpvals, co); err != nil {
				return
			}

			pc++
		case 22: // RETURN
			b := int32(i.B) - 1

			// nresults
			if b == luau_multret {
				b = top - i.A
			}

			// execute() should pretty much always exit through here
			return stack[i.A:max(i.A+b, 0)], nil
		case 23, 24: // JUMP, JUMPBACK
			pc += i.D + 1

			if !alive.Load() {
				return nil, errCancelled
			}
		case 25: // JUMPIF
			if falsy(stack[i.A]) {
				pc++
			} else {
				pc += i.D + 1
			}
		case 26: // JUMPIFNOT
			if falsy(stack[i.A]) {
				pc += i.D + 1
			} else {
				pc++
			}
		case 27: // jump
			if fa, ok := AsNum(stack[i.A]); ok {
				if fb, ok := AsNum(stack[i.Aux]); ok {
					if fa == fb {
						pc += i.D + 1
					} else {
						pc += 2
					}

					continue
				}
			}

			if stack[i.A] == stack[i.Aux] {
				pc += i.D + 1
			} else {
				pc += 2
			}
		case 28:
			if j, err := std.Le(stack[i.A], stack[i.Aux]); err != nil {
				return nil, err
			} else if j {
				pc += i.D + 1
			} else {
				pc += 2
			}
		case 29:
			if j, err := std.Lt(stack[i.A], stack[i.Aux]); err != nil {
				return nil, err
			} else if j {
				pc += i.D + 1
			} else {
				pc += 2
			}
		case 30:
			if fa, ok := AsNum(stack[i.A]); ok {
				if fb, ok := AsNum(stack[i.Aux]); ok {
					if fa != fb {
						pc += i.D + 1
					} else {
						pc += 2
					}

					continue
				}
			}

			if stack[i.A] != stack[i.Aux] {
				pc += i.D + 1
			} else {
				pc += 2
			}
		case 31:
			if j, err := std.Gt(stack[i.A], stack[i.Aux]); err != nil {
				return nil, err
			} else if j {
				pc += i.D + 1
			} else {
				pc += 2
			}
		case 32:
			if j, err := std.Ge(stack[i.A], stack[i.Aux]); err != nil {
				return nil, err
			} else if j {
				pc += i.D + 1
			} else {
				pc += 2
			}
		case 33: // arithmetic
			// fmt.Println("adding", stack[i.B], stack[i.C])
			if fa, ok := AsNum(stack[i.B]); ok {
				if fb, ok := AsNum(stack[i.C]); ok {
					stack[i.A] = Num(fadd(fa, fb))
					pc++

					continue
				}
			}

			if stack[i.A], err = std.Add(stack[i.B], stack[i.C]); err != nil {
				return
			}

			pc++
		case 34:
			if fa, ok := AsNum(stack[i.B]); ok {
				if fb, ok := AsNum(stack[i.C]); ok {
					stack[i.A] = Num(fsub(fa, fb))
					pc++

					continue
				}
			}

			if stack[i.A], err = std.Sub(stack[i.B], stack[i.C]); err != nil {
				return
			}

			pc++
		case 35:
			if fa, ok := AsNum(stack[i.B]); ok {
				if fb, ok := AsNum(stack[i.C]); ok {
					stack[i.A] = Num(fmul(fa, fb))
					pc++

					continue
				}
			}

			if stack[i.A], err = std.Mul(stack[i.B], stack[i.C]); err != nil {
				return
			}

			pc++
		case 36:
			if fa, ok := AsNum(stack[i.B]); ok {
				if fb, ok := AsNum(stack[i.C]); ok {
					stack[i.A] = Num(fdiv(fa, fb))
					pc++

					continue
				}
			}

			if stack[i.A], err = std.Div(stack[i.B], stack[i.C]); err != nil {
				return
			}

			pc++
		case 37:
			if fa, ok := AsNum(stack[i.B]); ok {
				if fb, ok := AsNum(stack[i.C]); ok {
					stack[i.A] = Num(fmod(fa, fb))
					pc++

					continue
				}
			}

			if stack[i.A], err = std.Mod(stack[i.B], stack[i.C]); err != nil {
				return
			}

			pc++
		case 38:
			if stack[i.A], err = std.Pow(stack[i.B], stack[i.C]); err != nil {
				return
			}

			pc++
		case 81:
			if fa, ok := AsNum(stack[i.B]); ok {
				if fb, ok := AsNum(stack[i.C]); ok {
					stack[i.A] = Num(fidiv(fa, fb))
					pc++

					continue
				}
			}

			if stack[i.A], err = std.Idiv(stack[i.B], stack[i.C]); err != nil {
				return
			}

			pc++
		case 39: // arithmetik
			if fa, ok := AsNum(stack[i.B]); ok {
				if fb, ok := AsNum(i.K); ok {
					stack[i.A] = Num(fadd(fa, fb))
					pc++

					continue
				}
			}

			if stack[i.A], err = std.Add(stack[i.B], i.K); err != nil {
				return
			}

			pc++
		case 40:
			if fa, ok := AsNum(stack[i.B]); ok {
				if fb, ok := AsNum(i.K); ok {
					stack[i.A] = Num(fsub(fa, fb))
					pc++

					continue
				}
			}

			if stack[i.A], err = std.Sub(stack[i.B], i.K); err != nil {
				return
			}

			pc++
		case 41:
			if fa, ok := AsNum(stack[i.B]); ok {
				if fb, ok := AsNum(i.K); ok {
					stack[i.A] = Num(fmul(fa, fb))
					pc++

					continue
				}
			}

			if stack[i.A], err = std.Mul(stack[i.B], i.K); err != nil {
				return
			}

			pc++
		case 42:
			if fa, ok := AsNum(stack[i.B]); ok {
				if fb, ok := AsNum(i.K); ok {
					stack[i.A] = Num(fdiv(fa, fb))
					pc++

					continue
				}
			}

			if stack[i.A], err = std.Div(stack[i.B], i.K); err != nil {
				return
			}

			pc++
		case 43:
			if fa, ok := AsNum(stack[i.B]); ok {
				if fb, ok := AsNum(i.K); ok {
					stack[i.A] = Num(fmod(fa, fb))
					pc++

					continue
				}
			}

			if stack[i.A], err = std.Mod(stack[i.B], i.K); err != nil {
				return
			}

			pc++
		case 44:
			if stack[i.A], err = std.Pow(stack[i.B], i.K); err != nil {
				return
			}

			pc++
		case 82:
			if fa, ok := AsNum(stack[i.B]); ok {
				if fb, ok := AsNum(i.K); ok {
					stack[i.A] = Num(fidiv(fa, fb))
					pc++

					continue
				}
			}

			if stack[i.A], err = std.Idiv(stack[i.B], i.K); err != nil {
				return
			}

			pc++
		case 71: // SUBRK
			if fa, ok := AsNum(i.K); ok {
				if fb, ok := AsNum(stack[i.C]); ok {
					stack[i.A] = Num(fsub(fa, fb))
					pc++

					continue
				}
			}

			if stack[i.A], err = std.Sub(i.K, stack[i.C]); err != nil {
				return
			}

			pc++
		case 72: // DIVRK
			if fa, ok := AsNum(i.K); ok {
				if fb, ok := AsNum(stack[i.C]); ok {
					stack[i.A] = Num(fdiv(fa, fb))
					pc++

					continue
				}
			}

			if stack[i.A], err = std.Div(i.K, stack[i.C]); err != nil {
				return
			}

			pc++
		case 45: // logic AND
			if a, b := stack[i.B], stack[i.C]; falsy(a) {
				stack[i.A] = a
			} else {
				stack[i.A] = b
			}

			pc++
		case 46: // logic OR
			if a, b := stack[i.B], stack[i.C]; falsy(a) {
				stack[i.A] = b
			} else {
				stack[i.A] = a
			}

			pc++
		case 47: // logik AND
			// fmt.Println("LOGIK")
			if a, b := stack[i.B], i.K; falsy(a) {
				stack[i.A] = a
			} else {
				stack[i.A] = b
			}

			pc++
		case 48: // logik OR
			// fmt.Println("LOGIK")
			if a, b := stack[i.B], i.K; falsy(a) {
				stack[i.A] = b
			} else {
				stack[i.A] = a
			}

			pc++
		case 49: // CONCAT
			var b strings.Builder

			for first, n := uint8(0), i.B; n <= i.C; n, first = n+1, 1 {
				toWrite, ok := AsString(stack[n])
				if !ok {
					// ensure correct order of operands in error message
					return nil, invalidConcat(std.TypeOf(stack[n-first]), std.TypeOf(stack[n+1-first]))
				}

				b.WriteString(toWrite)
			}

			stack[i.A] = Str(b.String())
			pc++
		case 50: // NOT
			stack[i.A] = Bool(falsy(stack[i.B]))
			pc++
		case 51: // MINUS
			if stack[i.A], err = std.Unm(stack[i.B]); err != nil {
				return
			}

			pc++
		case 52: // LENGTH
			if t, ok := AsTable(stack[i.B]); ok {
				stack[i.A] = Num(float64(t.Len()))
			} else if s, ok := AsString(stack[i.B]); ok {
				stack[i.A] = Num(float64(len(s)))
			} else {
				return nil, invalidLength(std.TypeOf(stack[i.B]))
			}

			pc++
		case 53: // NEWTABLE
			stack[i.A] = TableVal(&Table{})
			pc += 2 // -- adjust for aux
		case 54: // DUPTABLE
			if tmpl, ok := AsTable(i.K); ok {
				stack[i.A] = TableVal(tmpl.Clone())
			} else {
				stack[i.A] = TableVal(&Table{}) // doesn't really apply here...
			}

			pc++
		case 55: // SETLIST
			B := int32(i.B)
			c := int32(i.C) - 1

			if c == luau_multret {
				c = top - B
			}

			s := MustTable(stack[i.A])
			if s.Readonly {
				return nil, errReadonly
			}

			// one-indexed lol
			s.SetList(int(i.Aux), stack[B:min(B+c, int32(len(stack)))])

			// stack[A] = s // in-place
			pc += 2 // -- adjust for aux
		case 56: // FORNPREP
			init, ok := AsNum(stack[i.A+2])
			if !ok {
				return nil, invalidFor("initial value", std.TypeOf(stack[i.A+2]))
			}

			limit, ok := AsNum(stack[i.A])
			if !ok {
				return nil, invalidFor("limit", std.TypeOf(stack[i.A]))
			}

			step, ok := AsNum(stack[i.A+1])
			if !ok {
				return nil, invalidFor("step", std.TypeOf(stack[i.A+1]))
			}

			// a NaN never satisfies either comparison, so it skips the loop
			if s := step > 0; s && init <= limit || !s && init >= limit {
				pc++
			} else {
				pc += i.D + 1
			}
		case 57: // FORNLOOP
			if !alive.Load() {
				return nil, errCancelled
			}

			// all checked in FORNPREP
			init := MustNum(stack[i.A+2])
			limit := MustNum(stack[i.A])
			step := MustNum(stack[i.A+1])
			init += step
			stack[i.A+2] = Num(init)

			if s := step > 0; s && init <= limit || !s && init >= limit {
				pc += i.D + 1
			} else {
				pc++
			}
		case 58: // forgloop
			if !alive.Load() {
				return nil, errCancelled
			}

			co.Dbg.Line = lineInfo[pc]

			if err = forgloop(&pc, i, &stack, openUpvals, co); err != nil {
				return
			}
		case 59, 61: // FORGPREP_INEXT, FORGPREP_NEXT
			if _, ok := AsFunction(stack[i.A]); !ok {
				return nil, invalidIter(std.TypeOf(stack[i.A])) // -- encountered non-function value
			}

			pc += i.D + 1
		case 60: // FASTCALL3
			// Skipped
			pc += 2 // adjust for aux
		case 63: // GETVARARGS
			b := int32(i.B) - 1

			// fmt.Println("MULTRET", b, vargsLen)
			if b == luau_multret {
				b = int32(len(vargsList))
				top = i.A + b
			}

			// stack may get expanded here
			// (MAX STACK SIZE IS A LIE!!!!!!!!!!!!!!!!!!!!!!!)
			moveStack(&stack, openUpvals, vargsList, b, i.A)

			pc++
		case 64: // DUPCLOSURE
			// wrap is reused for closures
			cl.proto = cl.protoList[uint32(MustNum(i.K))] // 6 closure

			enclose(&pc, uint8(i.A), cl, code, &stack, nil, upvals)

			pc++
		case 65: // PREPVARARGS
			// Handled by wrapper
			pc++
		case 66: // LOADKX
			stack[i.A] = i.K
			pc += 2 // -- adjust for aux
		case 67: // JUMPX
			pc += i.A + 1 // lmfao

			if !alive.Load() {
				return nil, errCancelled
			}
		case 68, 73: // FASTCALL, FASTCALL1
			// Skipped
			pc++
		case 74, 75: // FASTCALL2, FASTCALL2K
			// Skipped
			pc += 2 // adjust for aux
		case 76: // FORGPREP
			// a table's traversal starts from its first pair, whatever was given as the initial key
			if IsTable(stack[i.A]) {
				stack[i.A+2] = NilVal
			}

			pc += i.D + 1
		case 77: // JUMPXEQKNIL
			if ra := stack[i.A]; IsNil(ra) != i.KN {
				pc += i.D + 1
			} else {
				pc += 2
			}
		case 78, 79, 80: // JUMPXEQKB, JUMPXEQKN, JUMPXEQKS
			// actually the same apart from types (which aren't even correct anyway)
			if kv, ra := i.K, stack[i.A]; ra == kv != i.KN {
				pc += i.D + 1
			} else {
				pc += 2
			}
		// case 83: // GETUDATAKS
		// case 84: // SETUDATAKS
		// case 85: // NAMECALLUDATA
		// case 86: // NEWCLASSMEMBER
		case 87: // CALLFB
			if !alive.Load() {
				return nil, errCancelled
			}

			co.Dbg.Line = lineInfo[pc]

			if err = call(&top, i.A, i.B, i.C, cl.program, &stack, openUpvals, co); err != nil {
				return
			}

			pc += 2 // adjust for aux
		case 89: // FASTPCALL
			// Fast protected call hint; the fallback GETIMPORT + CALL that follows executes normally
			pc++
		// case 88: // CMPPROTO
		default:
			return nil, fmt.Errorf("unsupported opcode: %d", op)
		}
	}
}

// setFile gives a coroutine the fields which depend on the file whose code it is running.
func setFile(co, file *Coroutine) {
	co.File = file
	co.Env = file.Env
	co.Filepath = file.Filepath
	co.Dbgpath = file.Dbgpath
	co.RequireHistory = file.RequireHistory
	co.Compiler = file.Compiler
	co.ProgramArgs = file.ProgramArgs
}

func wrapclosure(cl closure) Function {
	proto := cl.proto
	maxs, np := int(proto.MaxStackSize), int(proto.NumParams) // maxs 2 lel

	return fn(func(co *Coroutine, args ...Val) (r []Val, err error) {
		if co.Depth >= maxDepth {
			return nil, errStackOverflow
		}

		params := min(np, len(args))
		list := args[params:]

		// fmt.Println("MAX STACK SIZE", maxs)
		stack := make([]Val, max(maxs, len(list))) // at least not have to resize *as* much when getting vargs

		copy(stack, args[:params])

		// prevent line mismatches (error/loc.luau)
		initDbg, initFile := co.Dbg, co.File

		co.Depth++

		if initFile == nil {
			cl.coroutines[co] = struct{}{}
		}

		// make sure any function is run with the paths of its own file
		if initFile != cl.file {
			setFile(co, cl.file)
		}

		defer func() {
			co.Dbg = initDbg

			co.Depth--

			if initFile == nil {
				// coroutines stopped by the end of the program finish concurrently
				if !cl.ended {
					delete(cl.coroutines, co)
				}
			} else if initFile != cl.file {
				setFile(co, initFile)
			}
		}()

		// fmt.Println("starting in coroutine", co.Dbgpath, "with args", args)
		// fmt.Println("started on", co.Dbg.Line)
		r, err = execute(cl, stack, list, co)

		// fmt.Println("ended on", co.Dbg.Line)
		if !cl.alive.Load() {
			return nil, errCancelled
		}

		if err != nil {
			// fmt.Println("BAM!  error coroutine", co.Dbgpath, "with args", args)
			return nil, &internal.CoError{
				Line: co.Dbg.Line,
				Dbgname: co.Dbg.Name,
				Path: co.Dbgpath,
				Sub: err,
			}
		}

		return
	})
}

// end stops the goroutines of the coroutines which are still suspended after the main coroutine has finished.
func (pr *program) end() {
	pr.ended = true

	for co := range pr.coroutines {
		co.Status = internal.CoDead

		// a suspended coroutine sees that it is dead when it is resumed
		select {
		case co.ResumeChan <- nil:
		default:
		}
	}
}

func loadmodule(p compile.Program, env Env, pr *program, args ProgramArgs) Coroutine {
	file := &Coroutine{
		Env: env,
		Filepath: p.Filepath,
		Dbgpath: p.Dbgpath,
		RequireHistory: slices.Clip(p.RequireHistory), // every module this one requires appends to it
		Compiler: p.Compiler,
		ProgramArgs: args,
	}

	return Coroutine{
		Function: wrapclosure(closure{
			module: &module{
				program: pr,
				file: file,
				protoList: p.ProtoList,
			},
			proto: p.MainProto,
		}),
		YieldChan: make(chan internal.Yield, 1),
		ResumeChan: make(chan []Val, 1),
	}
}

// Load prepares a program to be run by resuming its main coroutine. Calling cancel stops the program, whether it is running or suspended.
func Load(p compile.Program, env Env, args ProgramArgs) (co Coroutine, cancel func()) {
	pr := &program{
		requireCache: map[string]Val{
			p.Filepath: NilVal,
		},
		coroutines: map[*Coroutine]struct{}{},
	}

	pr.alive.Store(true)

	co = loadmodule(p, env, pr, args)
	run, resume := co.Run, co.ResumeChan
	co.Function = fn(func(co *Coroutine, args ...Val) ([]Val, error) {
		defer pr.end()

		return (*run)(co, args...)
	})

	return co, func() {
		pr.alive.Store(false)

		// the main coroutine may itself have yielded
		select {
		case resume <- nil:
		default:
		}
	}
}
