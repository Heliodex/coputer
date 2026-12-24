package std

import (
	"errors"
	"math/bits"

	. "github.com/Heliodex/coputer/litecode/types"
)

const (
	allones = ^uint32(0)
	nbits = 32
)

var Libbit32 = NewLib([]Function{
	MakeFn("arshift", bit32_arshift),
	MakeFn("band", bit32_band),
	MakeFn("bnot", bit32_bnot),
	MakeFn("bor", bit32_bor),
	MakeFn("btest", bit32_btest),
	MakeFn("bxor", bit32_bxor),
	MakeFn("byteswap", bit32_byteswap),
	MakeFn("countlz", bit32_countlz),
	MakeFn("countrz", bit32_countrz),
	MakeFn("extract", bit32_extract),
	MakeFn("lrotate", bit32_lrotate),
	MakeFn("lshift", bit32_lshift),
	MakeFn("replace", bit32_replace),
	MakeFn("rrotate", bit32_rrotate),
	MakeFn("rshift", bit32_rshift),
})

func andaux(args Args) uint32 {
	x := allones

	for range args.List {
		x &= args.getUint32()
	}

	return x
}

func b_shift(r uint32, i int) uint32 {
	if i < 0 { // shift right?
		return r >> -i
	}

	return r << i
}

func bit32_arshift(args Args) (r []Val, err error) {
	x := args.getUint32()
	i := args.getInt()

	if i < 0 || x&(1<<(nbits-1)) == 0 {
		return args.Rets(Num(float64(b_shift(x, -i)))), nil
	}

	if i >= nbits {
		// arithmetic shift for 'negative' number
		return args.Rets(Num(float64(allones))), nil
	}

	return args.Rets(Num(float64(x>>i | ^(allones >> i)))), nil
}

func bit32_band(args Args) (r []Val, err error) {
	return args.Rets(Num(float64(andaux(args)))), nil
}

func bit32_bnot(args Args) (r []Val, err error) {
	x := ^args.getUint32()

	return args.Rets(Num(float64(x))), nil
}

func bit32_bor(args Args) (r []Val, err error) {
	var x uint32

	for range args.List {
		x |= args.getUint32()
	}

	return args.Rets(Num(float64(x))), nil
}

func bit32_btest(args Args) (r []Val, err error) {
	return args.Rets(Bool(andaux(args) != 0)), nil
}

func bit32_bxor(args Args) (r []Val, err error) {
	var x uint32

	for range args.List {
		x ^= args.getUint32()
	}

	return args.Rets(Num(float64(x))), nil
}

func bit32_byteswap(args Args) (r []Val, err error) {
	n := args.getUint32()

	return args.Rets(Num(float64(bits.ReverseBytes32(n)))), nil
}

func bit32_countlz(args Args) (r []Val, err error) {
	v := args.getUint32()

	return args.Rets(Num(float64(bits.LeadingZeros32(v)))), nil
}

func bit32_countrz(args Args) (r []Val, err error) {
	v := args.getUint32()

	return args.Rets(Num(float64(bits.TrailingZeros32(v)))), nil
}

func bit32_lrotate(args Args) (r []Val, err error) {
	x := args.getUint32()
	i := args.getInt()

	return args.Rets(Num(float64(bits.RotateLeft32(x, i)))), nil
}

func bit32_lshift(args Args) (r []Val, err error) {
	x := args.getUint32()
	disp := args.getInt()

	return args.Rets(Num(float64(b_shift(x, disp)))), nil
}

func bit32_rrotate(args Args) (r []Val, err error) {
	x := args.getUint32()
	i := args.getInt()

	return args.Rets(Num(float64(bits.RotateLeft32(x, -i)))), nil
}

func bit32_rshift(args Args) (r []Val, err error) {
	x := args.getUint32()
	disp := args.getInt()

	return args.Rets(Num(float64(b_shift(x, -disp)))), nil
}

// builds a number with 'n' ones (1 <= n <= nbits)
func bitmask(n int) uint32 {
	return 1<<n - 1
}

// get field and width arguments for field-manipulation functions, checking whether they are valid.
func fieldargs(args *Args) (f, w int, err error) {
	f = args.getInt()
	w = args.getInt(1)

	if f < 0 {
		return 0, 0, args.invalidArg(args.pos-1, "field cannot be negative")
	}

	if w < 1 {
		return 0, 0, args.invalidArg(args.pos, "width must be positive")
	}

	if f+w > nbits {
		return 0, 0, errors.New("trying to access non-existent bits")
	}

	return f, w, nil
}

func bit32_extract(args Args) (r []Val, err error) {
	x := args.getUint32()

	f, w, err := fieldargs(&args)
	if err != nil {
		return
	}

	return args.Rets(Num(float64(x >> f & bitmask(w)))), nil
}

func bit32_replace(args Args) (r []Val, err error) {
	x := args.getUint32()
	v := args.getUint32()

	f, w, err := fieldargs(&args)
	if err != nil {
		return
	}

	m := bitmask(w)
	v &= m // erase bits outside given width

	return args.Rets(Num(float64(x & ^(m<<f) | v<<f))), nil
}
