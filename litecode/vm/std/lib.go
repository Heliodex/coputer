package std

import (
	"errors"
	"fmt"
	"math"

	. "github.com/Heliodex/coputer/litecode/types"
)

// Args represents the arguments passed to a user-defined native function.
//
// A number of helper functions are provided to extract arguments from the list. If these functions fail to extract the argument, the coroutine yields an invalid/missing argument error.
type Args struct {
	// Co is the coroutine that the function is running.
	Co *Coroutine
	// List is the list of all arguments passed to the function.
	List []Val
	Name string
	pos int
}

const (
	maxResults = 8000

	// size limits of strings and tables in the reference implementation
	maxStringSize = 1 << 30
	maxTableSize = 1 << 26
)

var (
	errTooBig = errors.New("memory allocation error: block too big")
	errTableOverflow = errors.New("table overflow")
	errSliceTooLong = errors.New("stack overflow (string slice too long)")
)

// Rets returns a reusable buffer containing vals, so a native function can return a small result list without allocating. The caller must consume it before the next native call.
func (a *Args) Rets(vals ...Val) []Val {
	return a.Co.Rets(vals...)
}

// invalidArg is the error for an argument with the right type but an unacceptable value.
func (a *Args) invalidArg(n int, reason string) error {
	return fmt.Errorf("invalid argument #%d to '%s' (%s)", n, a.Name, reason)
}

// MakeFn creates a new function with a given name and body. Functions created by MakeFn can be added to a library using NewLib.
func MakeFn(name string, f func(Args) ([]Val, error)) Function {
	return fn(name, func(co *Coroutine, vargs ...Val) ([]Val, error) {
		return f(Args{
			Co: co,
			List: vargs,
			Name: name,
		})
	})
}

// NewLib creates a new library with a given table of functions and other values, such as constants. Functions can be created using MakeFn.
func NewLib(functions []Function, other ...map[string]Val) *Table {
	// remember, no duplicates
	hash := make(map[Val]Val, len(functions)+len(other))

	for _, f := range functions {
		hash[Str(f.Name)] = FnVal(f)
	}

	if len(other) > 0 {
		for k, v := range other[0] {
			hash[Str(k)] = v
		}
	}

	return &Table{
		Hash: hash,
		Readonly: true,
	}
}

func invalidArgType(i int, fn, tx, tg string) error {
	return fmt.Errorf("invalid argument #%d to '%s' (%s expected, got %s)", i, fn, tx, tg)
}

func invalidNumArgs(f string, nx int) error {
	return fmt.Errorf("missing argument #%d to '%s'", nx, f)
}

// CheckNextArg ensures that there is at least one more argument to be read. If there isn't, the coroutine yields a missing argument error.
func (a *Args) CheckNextArg() {
	if a.pos >= len(a.List) {
		a.Co.Error(invalidNumArgs(a.Name, a.pos+1))
	}
}

// GetAny returns the next argument.
func (a *Args) GetAny(optV ...Val) (arg Val) {
	a.pos++

	if a.pos > len(a.List) {
		if len(optV) == 0 {
			a.Co.Error(invalidNumArgs(a.Name, a.pos))
		}

		return optV[0]
	}

	return a.List[a.pos-1]
}

func invalidNumArgsExpected(f string, nx int, tx string) error {
	return fmt.Errorf("missing argument #%d to '%s' (%s expected)", nx, f, tx)
}

// fallback handles the current argument not being of the expected type. An absent or nil argument takes the optional value if there is one, and anything else yields an error.
func fallback[T any](a *Args, expected string, optV []T) (v T) {
	missing := a.pos > len(a.List)
	if len(optV) > 0 && (missing || IsNil(a.List[a.pos-1])) {
		return optV[0]
	}

	if missing {
		a.Co.Error(invalidNumArgsExpected(a.Name, a.pos, expected))
	}

	a.Co.Error(invalidArgType(a.pos, a.Name, expected, TypeOf(a.List[a.pos-1])))

	return // never reached, as Error does not return
}

// GetBool returns the next argument as a boolean value. An optional value can be passed if the argument is not required.
func (a *Args) GetBool(optV ...bool) bool {
	a.pos++

	if a.pos <= len(a.List) {
		if v, ok := AsBool(a.List[a.pos-1]); ok {
			return v
		}
	}

	return fallback(a, "boolean", optV)
}

// GetBuffer returns the next argument as a buffer value. An optional value can be passed if the argument is not required.
func (a *Args) GetBuffer(optV ...*Buffer) *Buffer {
	a.pos++

	if a.pos <= len(a.List) {
		if v, ok := AsBuffer(a.List[a.pos-1]); ok {
			return v
		}
	}

	return fallback(a, "buffer", optV)
}

// GetCoroutine returns the next argument as a coroutine value. An optional value can be passed if the argument is not required.
func (a *Args) GetCoroutine(optV ...*Coroutine) *Coroutine {
	a.pos++

	if a.pos <= len(a.List) {
		if v, ok := AsCoroutine(a.List[a.pos-1]); ok {
			return v
		}
	}

	return fallback(a, "thread", optV)
}

// GetFunction returns the next argument as a function value. An optional value can be passed if the argument is not required.
func (a *Args) GetFunction(optV ...Function) Function {
	a.pos++

	if a.pos <= len(a.List) {
		if v, ok := AsFunction(a.List[a.pos-1]); ok {
			return v
		}
	}

	return fallback(a, "function", optV)
}

// GetNumber returns the next argument as a float64 number value. An optional value can be passed if the argument is not required.
func (a *Args) GetNumber(optV ...float64) float64 {
	a.pos++

	if a.pos <= len(a.List) {
		if v, ok := AsNum(a.List[a.pos-1]); ok {
			return v
		}
	}

	return fallback(a, "number", optV)
}

// GetString returns the next argument as a string value. An optional value can be passed if the argument is not required.
func (a *Args) GetString(optV ...string) string {
	a.pos++

	if a.pos <= len(a.List) {
		if v, ok := AsString(a.List[a.pos-1]); ok {
			return v
		}
	}

	return fallback(a, "string", optV)
}

// GetTable returns the next argument as a table value. An optional value can be passed if the argument is not required.
func (a *Args) GetTable(optV ...*Table) *Table {
	a.pos++

	if a.pos <= len(a.List) {
		if v, ok := AsTable(a.List[a.pos-1]); ok {
			return v
		}
	}

	return fallback(a, "table", optV)
}

// GetVector returns the next argument as a vector value. An optional value can be passed if the argument is not required.
func (a *Args) GetVector(optV ...Vector) Vector {
	a.pos++

	if a.pos <= len(a.List) {
		if v, ok := AsVector(a.List[a.pos-1]); ok {
			return v
		}
	}

	return fallback(a, "vector", optV)
}

// Go leaves converting an out-of-range or NaN float to an integer up to the architecture, so these give the results the reference implementation has on x86-64 everywhere.

// toInt converts a number to a 32-bit integer, or the minimum one if it is out of range.
func toInt(f float64) int {
	if f > math.MinInt32-1 && f < math.MaxInt32+1 {
		return int(f)
	}

	return math.MinInt32
}

// getInt returns the next argument as a 32-bit integer.
func (a *Args) getInt(optV ...float64) int {
	return toInt(a.GetNumber(optV...))
}

// toInt64 converts a number to a 64-bit integer, or the minimum one if it is out of range.
func toInt64(f float64) int64 {
	if f >= math.MinInt64 && f < math.MaxInt64 {
		return int64(f)
	}

	return math.MinInt64
}

// toUint32 converts a number to an integer modulo 2^32.
func toUint32(f float64) uint32 {
	return uint32(toInt64(f))
}

// getUint32 returns the next argument as an integer modulo 2^32.
func (a *Args) getUint32() uint32 {
	return toUint32(a.GetNumber())
}
