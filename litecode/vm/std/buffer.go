package std

import (
	"encoding/binary"
	"errors"
	"math"

	. "github.com/Heliodex/coputer/litecode/types"
)

// the size limit in the reference implementation
const maxBufferSize = 1 << 30

var (
	errBufferBounds = errors.New("buffer access out of bounds")
	errBitCount = errors.New("bit count is out of range of [0; 32]")
	Libbuffer = NewLib([]Function{
		MakeFn("create", buffer_create),
		MakeFn("fromstring", buffer_fromstring),
		MakeFn("tostring", buffer_tostring),
		MakeFn("len", buffer_len),
		MakeFn("readi8", buffer_readi8),
		MakeFn("readu8", buffer_readu8),
		MakeFn("readi16", buffer_readi16),
		MakeFn("readu16", buffer_readu16),
		MakeFn("readi32", buffer_readi32),
		MakeFn("readu32", buffer_readu32),
		MakeFn("readf32", buffer_readf32),
		MakeFn("readf64", buffer_readf64),
		MakeFn("writei8", buffer_write8),
		MakeFn("writeu8", buffer_write8),
		MakeFn("writei16", buffer_write16),
		MakeFn("writeu16", buffer_write16),
		MakeFn("writei32", buffer_write32),
		MakeFn("writeu32", buffer_write32),
		MakeFn("writef32", buffer_writef32),
		MakeFn("writef64", buffer_writef64),
		MakeFn("readbits", buffer_readbits),
		MakeFn("writebits", buffer_writebits),
		MakeFn("readstring", buffer_readstring),
		MakeFn("writestring", buffer_writestring),
		MakeFn("copy", buffer_copy),
		MakeFn("fill", buffer_fill),
	})
)

// bitsAt returns the bytes of a buffer containing a range of bits, and the offset of the range within them.
func bitsAt(b Buffer, bitoffset int64, bitcount int) (bs []byte, sub int, err error) {
	if bitoffset < 0 {
		return nil, 0, errBufferBounds
	}

	if bitcount < 0 || bitcount > 32 {
		return nil, 0, errBitCount
	}

	end := bitoffset + int64(bitcount)
	if end > int64(len(b))*8 {
		return nil, 0, errBufferBounds
	}

	return b[bitoffset/8 : (end+7)/8], int(bitoffset % 8), nil
}

func buffer_create(args Args) (r []Val, err error) {
	size := args.getInt()
	if size < 0 {
		return nil, args.invalidArg(1, "size")
	}

	if size > maxBufferSize {
		return nil, errTooBig
	}

	b := make(Buffer, size)

	return args.Rets(BufVal(&b)), nil
}

func buffer_fromstring(args Args) (r []Val, err error) {
	str := args.GetString()
	b := Buffer(str)

	return args.Rets(BufVal(&b)), nil
}

func buffer_len(args Args) (r []Val, err error) {
	b := *args.GetBuffer()

	return args.Rets(Num(float64(len(b)))), nil
}

func buffer_tostring(args Args) (r []Val, err error) {
	b := *args.GetBuffer()

	return args.Rets(Str(string(b))), nil
}

// bytesAt returns the size bytes of a buffer starting at offset.
func bytesAt(b Buffer, offset, size int) ([]byte, error) {
	if offset < 0 || size < 0 || offset > len(b)-size {
		return nil, errBufferBounds
	}

	return b[offset:][:size], nil
}

func buffer_copy(args Args) (r []Val, err error) {
	target, targetOffset := *args.GetBuffer(), args.getInt()
	source, sourceOffset := *args.GetBuffer(), args.getInt(0)
	count := args.getInt(float64(len(source) - sourceOffset))

	from, err := bytesAt(source, sourceOffset, count)
	if err != nil {
		return
	}

	to, err := bytesAt(target, targetOffset, count)
	if err != nil {
		return
	}

	copy(to, from)

	return
}

func buffer_fill(args Args) (r []Val, err error) {
	b, offset, value := *args.GetBuffer(), args.getInt(), byte(args.getUint32())
	count := args.getInt(float64(len(b) - offset))

	bs, err := bytesAt(b, offset, count)
	if err != nil {
		return
	}

	for i := range bs {
		bs[i] = value
	}

	return
}

func buffer_readstring(args Args) (r []Val, err error) {
	b, offset, count := *args.GetBuffer(), args.getInt(), args.getInt()
	if count < 0 {
		return nil, args.invalidArg(3, "size")
	}

	bs, err := bytesAt(b, offset, count)
	if err != nil {
		return
	}

	return args.Rets(Str(string(bs))), nil
}

func buffer_writestring(args Args) (r []Val, err error) {
	b, offset, value := *args.GetBuffer(), args.getInt(), args.GetString()
	count := args.getInt(float64(len(value)))

	if count < 0 {
		return nil, args.invalidArg(4, "count")
	}

	if count > len(value) {
		return nil, errors.New("string length overflow")
	}

	bs, err := bytesAt(b, offset, count)
	if err != nil {
		return
	}

	copy(bs, value)

	return
}

func loadBits(bs []byte) (data uint64) {
	for i, v := range bs {
		data |= uint64(v) << (i * 8)
	}

	return
}

func buffer_readbits(args Args) (r []Val, err error) {
	b, bitoffset, bitcount := *args.GetBuffer(), toInt64(args.GetNumber()), args.getInt()

	bs, sub, err := bitsAt(b, bitoffset, bitcount)
	if err != nil {
		return
	}

	return args.Rets(Num(float64(loadBits(bs) >> sub & (1<<bitcount - 1)))), nil
}

func buffer_writebits(args Args) (r []Val, err error) {
	b, bitoffset, bitcount := *args.GetBuffer(), toInt64(args.GetNumber()), args.getInt()
	value := uint64(args.getUint32())

	bs, sub, err := bitsAt(b, bitoffset, bitcount)
	if err != nil {
		return
	}

	mask := uint64(1<<bitcount-1) << sub
	data := loadBits(bs)&^mask | value<<sub&mask

	for i := range bs {
		bs[i] = byte(data >> (i * 8))
	}

	return
}

// readArgs reads the arguments of a fixed-size read, returning the bytes to be read.
func readArgs(args *Args, size int) ([]byte, error) {
	b, offset := *args.GetBuffer(), args.getInt()

	return bytesAt(b, offset, size)
}

func buffer_readf32(args Args) (r []Val, err error) {
	b, err := readArgs(&args, 4)
	if err != nil {
		return
	}

	return args.Rets(Num(float64(math.Float32frombits(binary.LittleEndian.Uint32(b))))), nil
}

func buffer_readf64(args Args) (r []Val, err error) {
	b, err := readArgs(&args, 8)
	if err != nil {
		return
	}

	return args.Rets(Num(math.Float64frombits(binary.LittleEndian.Uint64(b)))), nil
}

func buffer_readi16(args Args) (r []Val, err error) {
	b, err := readArgs(&args, 2)
	if err != nil {
		return
	}

	return args.Rets(Num(float64(int16(binary.LittleEndian.Uint16(b))))), nil
}

func buffer_readi32(args Args) (r []Val, err error) {
	b, err := readArgs(&args, 4)
	if err != nil {
		return
	}

	return args.Rets(Num(float64(int32(binary.LittleEndian.Uint32(b))))), nil
}

func buffer_readi8(args Args) (r []Val, err error) {
	b, err := readArgs(&args, 1)
	if err != nil {
		return
	}

	return args.Rets(Num(float64(int8(b[0])))), nil
}

func buffer_readu16(args Args) (r []Val, err error) {
	b, err := readArgs(&args, 2)
	if err != nil {
		return
	}

	return args.Rets(Num(float64(binary.LittleEndian.Uint16(b)))), nil
}

func buffer_readu32(args Args) (r []Val, err error) {
	b, err := readArgs(&args, 4)
	if err != nil {
		return
	}

	return args.Rets(Num(float64(binary.LittleEndian.Uint32(b)))), nil
}

func buffer_readu8(args Args) (r []Val, err error) {
	b, err := readArgs(&args, 1)
	if err != nil {
		return
	}

	return args.Rets(Num(float64(b[0]))), nil
}

// writeArgs reads the arguments of a fixed-size write, returning the bytes to be written to and the value to write.
func writeArgs(args *Args, size int) (bs []byte, v float64, err error) {
	b, offset := *args.GetBuffer(), args.getInt()
	v = args.GetNumber()
	bs, err = bytesAt(b, offset, size)

	return
}

// buffer_write16 is both writei16 and writeu16, as they store the same bytes.
func buffer_write16(args Args) (r []Val, err error) {
	b, v, err := writeArgs(&args, 2)
	if err != nil {
		return
	}

	binary.LittleEndian.PutUint16(b, uint16(toUint32(v)))

	return
}

// buffer_write32 is both writei32 and writeu32, as they store the same bytes.
func buffer_write32(args Args) (r []Val, err error) {
	b, v, err := writeArgs(&args, 4)
	if err != nil {
		return
	}

	binary.LittleEndian.PutUint32(b, toUint32(v))

	return
}

// buffer_write8 is both writei8 and writeu8, as they store the same bytes.
func buffer_write8(args Args) (r []Val, err error) {
	b, v, err := writeArgs(&args, 1)
	if err != nil {
		return
	}

	b[0] = byte(toUint32(v))

	return
}

func buffer_writef32(args Args) (r []Val, err error) {
	b, v, err := writeArgs(&args, 4)
	if err != nil {
		return
	}

	binary.LittleEndian.PutUint32(b, math.Float32bits(float32(v)))

	return
}

func buffer_writef64(args Args) (r []Val, err error) {
	b, v, err := writeArgs(&args, 8)
	if err != nil {
		return
	}

	binary.LittleEndian.PutUint64(b, math.Float64bits(v))

	return
}
