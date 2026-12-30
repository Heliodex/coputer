package std

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	. "github.com/Heliodex/coputer/litecode/types"
	"github.com/Heliodex/coputer/litecode/vm/compile"
)

type bufPos struct {
	buf [48]byte
	pos int
}

const (
	kPow10TableMin = -292
	spaces = " \t\n\v\f\r"
)

var (
	ipairs = MakeFn("ipairs", ipairs_iter)
	pairsNext = MakeFn("next", global_next)
	kPow10Table = [39][3]uint64{
		{0xff77_b1fc_bebc_dc4f, 0x25e8_e89c_13bb_0f7b, 0x3334_4344_3333_443b},
		{0x8dd0_1fad_907f_fc3b, 0xae3d_a7d9_7f67_92e4, 0xbbb3_ab3c_b3ba_3cbc},
		{0x9d71_ac8f_ada6_c9b5, 0x6f77_3fc3_603d_b4aa, 0x4ba4_bc4b_b4bb_4bcc},
		{0xaecc_4991_4078_536d, 0x58fa_e9f7_7388_6e19, 0x3ba3_bc33_b43b_43bb},
		{0xc210_9436_4dfb_5636, 0x9859_15fc_12f5_42e5, 0x33b4_3b43_a33b_33cb},
		{0xd774_85cb_2582_3ac7, 0x7d63_3293_366b_828c, 0x34b4_4c44_4343_443c},
		{0xef34_0a98_172a_ace4, 0x86fb_8971_16c8_7c35, 0x3333_4333_3343_334b},
		{0x84c8_d4df_d2c6_3f3b, 0x29ec_d9f4_0041_e074, 0xccac_cbbc_bcbb_4bbc},
		{0x936b_9fce_bb25_c995, 0xcab1_0dd9_00be_ec35, 0x3ab3_ab3a_b3bb_3bbb},
		{0xa3ab_6658_0d5f_daf5, 0xc13e_60d0_d2e0_ebbb, 0x4cc3_dc4d_b4db_4dbb},
		{0xb5b5_ada8_aaff_80b8, 0x0d81_9992_1324_56bb, 0x33b3_3a34_c33b_34ab},
		{0xc9bc_ff60_34c1_3052, 0xfc89_b393_dd02_f0b6, 0x33c3_3b44_b43c_34bc},
		{0xdff9_7724_7029_7ebd, 0x5978_7e2b_93bc_56f8, 0x43b4_4444_4443_434c},
		{0xf8a9_5fcf_8874_7d94, 0x75a4_4c63_97ce_912b, 0x4433_3434_3443_343b},
		{0x8a08_f0f8_bf0f_156b, 0x1b8e_9ecb_641b_5900, 0xbbab_ab3a_a3ab_4ccc},
		{0x993f_e2c6_d07b_7fab, 0xe546_a803_8efe_402a, 0x4cb4_bc4d_b4db_4bcc},
		{0xaa24_2499_6973_92d2, 0xdde5_0bd1_d5d0_b9ea, 0x3ba3_ba3b_b33b_33bc},
		{0xbce5_0864_9211_1aea, 0x88f4_bb1c_a6bc_f585, 0x44b4_4c44_c44c_43cb},
		{0xd1b7_1758_e219_652b, 0xd3c3_6113_404e_a4a9, 0x44c4_4c44_c444_443b},
		{0xe8d4_a510_0000_0000, 0x0000_0000_0000_0000, 0x4444_4444_4444_444c},
		{0x813f_3978_f894_0984, 0x4000_0000_0000_0000, 0xcccc_cccc_cccc_cccc},
		{0x8f7e_32ce_7bea_5c6f, 0xe482_0023_a200_0000, 0xbba3_bc4c_c4cc_4ccc},
		{0x9f4f_2726_179a_2245, 0x01d7_6242_2c94_6591, 0x4aa3_bb3a_a3ba_3bab},
		{0xb0de_6538_8cc8_ada8, 0x3b25_a55f_4329_4bcc, 0x3ca3_3b33_b44b_43bc},
		{0xc45d_1df9_4271_1d9a, 0x3ba5_d0bd_324f_8395, 0x44c4_4c34_c44b_44cb},
		{0xda01_ee64_1a70_8de9, 0xe80e_6f48_20cc_9496, 0x33b3_3b34_3333_333c},
		{0xf209_787b_b47d_6b84, 0xc067_8c5d_bd23_a49b, 0x4434_4444_4443_443b},
		{0x865b_8692_5b9b_c5c2, 0x0b8a_2392_ba45_a9b3, 0xdbcc_bccc_b4cb_3bbb},
		{0x952a_b45c_fa97_a0b2, 0xdd94_5a74_7bf2_6184, 0x3bc4_bb4a_b3ca_3cbc},
		{0xa59b_c234_db39_8c25, 0x43fa_b983_7e69_9096, 0x3bb3_ac3a_b3bb_33ac},
		{0xb7dc_bf53_54e9_bece, 0x0c11_ed6d_538a_eb30, 0x33b4_3b43_b34c_34dc},
		{0xcc20_ce9b_d35c_78a5, 0x31ec_038d_f7b4_41f5, 0x34c4_4c43_c44b_44cb},
		{0xe2a0_b5dc_971f_303a, 0x2e44_ae64_840f_d61e, 0x3333_3333_3333_333c},
		{0xfb9b_7cd9_a4a7_443c, 0x1698_40ef_017d_a3b2, 0x4333_4444_3333_344c},
		{0x8bab_8eef_b640_9c1a, 0x1ad0_89b6_c2f7_548f, 0xdcbd_cc3c_c4cc_4bcb},
		{0x9b10_a4e5_e991_3128, 0xca7c_f2b4_191c_8327, 0x3ab3_cb3b_c3bb_4bbb},
		{0xac28_20d9_623b_f429, 0x5463_45fa_9fbd_cd45, 0x3bb3_cc43_c43c_43cb},
		{0xbf21_e440_03ac_dd2c, 0xe047_0a63_e6bd_56c4, 0x44b3_4a43_b44c_44bc},
		{0xd433_179d_9c8c_b841, 0x5fa6_0692_a461_51ec, 0x43a3_3a33_a333_333c},
	}
	// const kPow10TableMax = 324
	kPow5Table = [16]uint64{
		0x8000_0000_0000_0000,
		0xa000_0000_0000_0000,
		0xc800_0000_0000_0000,
		0xfa00_0000_0000_0000,
		0x9c40_0000_0000_0000,
		0xc350_0000_0000_0000,
		0xf424_0000_0000_0000,
		0x9896_8000_0000_0000,
		0xbebc_2000_0000_0000,
		0xee6b_2800_0000_0000,
		0x9502_f900_0000_0000,
		0xba43_b740_0000_0000,
		0xe8d4_a510_0000_0000,
		0x9184_e72a_0000_0000,
		0xb5e6_20f4_8000_0000,
		0xe35f_a931_a000_0000,
	}
	kDigitTable = [200]byte([]byte("00010203040506070809101112131415161718192021222324252627282930313233343536373839404142434445464748495051525354555657585960616263646566676869707172737475767778798081828384858687888990919293949596979899"))
	Globals = []Function{
		MakeFn("type", global_type),
		// MakeFn("typeof", global_type), // same because no metatables
		MakeFn("ipairs", global_ipairs),
		MakeFn("pairs", global_pairs),
		MakeFn("next", global_next),
		MakeFn("tonumber", global_tonumber),
		MakeFn("tostring", global_tostring),
		MakeFn("require", global_require),
	}
)

func b2i(b bool) uint64 {
	if b { // damn integer booleans
		return 1
	}

	return 0 // nock moment #1
}

func (p *bufPos) Get(i int) byte {
	return p.buf[p.pos+i]
}

func (p *bufPos) Get0() byte {
	return p.buf[p.pos]
}

func (p *bufPos) Set(i int, v byte) {
	p.buf[p.pos+i] = v
}

func (p *bufPos) Set0(v byte) {
	p.buf[p.pos] = v
}

func (p *bufPos) String() string {
	return string(p.buf[:p.pos])
}

func global_ipairs(args Args) (r []Val, err error) {
	a := args.GetTable()

	return args.Rets(FnVal(ipairs), TableVal(a), Num(float64(0))), nil
}

// The call next(t, k), where k is a key of the table t, returns a next key in the table, in an arbitrary order. (It returns also the value associated with that key, as a second return value.) The call next(t, nil) returns a first pair. When there are no more pairs, next returns nil.
func global_next(args Args) (r []Val, err error) {
	t := args.GetTable()
	fk := args.GetAny(NilVal)
	k, v, found, ok := t.Next(fk)

	if !found {
		return nil, errors.New("invalid key to 'next'") // erroring probably not great here but whatever, given it's rarely used
	}

	if !ok {
		return args.Rets(NilVal), nil // reached the end
	}

	return args.Rets(k, v), nil
}

func global_pairs(args Args) (r []Val, err error) {
	t := args.GetTable()

	return args.Rets(FnVal(pairsNext), TableVal(t)), nil
}

func global_tostring(args Args) (r []Val, err error) {
	value := args.GetAny()

	return args.Rets(Str(ToString(value))), nil
}

func global_type(args Args) (r []Val, err error) {
	obj := args.GetAny()

	return args.Rets(Str(TypeOf(obj))), nil
}

func hasValidPrefix(path string) bool {
	return strings.HasPrefix(path, "./") || strings.HasPrefix(path, "../")
}

func global_require(args Args) (r []Val, err error) {
	name := args.GetString()
	name = strings.ReplaceAll(name, `\`, "/")

	if !hasValidPrefix(name) {
		return nil, errors.New("require path must start with a valid prefix: ./ or ../")
	}

	if strings.HasSuffix(name, ".luau") { // not the exact same check order but whatever
		return nil, errors.New("error requiring module: consider removing the file extension")
	}

	// combine filepath and name to get the new path
	fp := args.Co.Filepath
	path := filepath.Join(filepath.Dir(args.Co.Dbgpath), name)
	path = strings.ReplaceAll(path, `\`, "/")

	// fmt.Println("REQUIRING", path)
	if path == fp {
		return nil, errors.New("cyclic module dependency: file requires itself")
	}

	// compile bytecodeee
	p, err := compile.Compile(args.Co.Compiler, path)
	if err != nil {
		return nil, fmt.Errorf("error requiring module: %w", err)
	}

	// this is where we take it to the top babbyyyyy (with the same as parent global env)
	return args.Rets(ObjVal(p)), nil
}

// p sure that 'globals' is a misnomer here but whatever

/* -- fantastic globals and whether to implement them --

loadstring: security and better api should be used
newproxy: not much use without metatables
rawequal: not much use without metatables
rawget: not much use without metatables
rawlen: not much use without metatables
rawset: not much use without metatables
select: this function's kinda stupid
typeof: not much use without metatables
*/

func ipairs_iter(args Args) (r []Val, err error) {
	a := args.GetTable()
	i := args.getInt() + 1

	if v := a.GetInt(i); !IsNil(v) {
		return args.Rets(Num(float64(i)), v), nil
	}

	return // would prefer nil, nil but whateverrrrr
}

// x*y => 128-bit product (lo+hi)
func mul128(x, y uint64) (uint64, uint64) {
	x0, x1 := uint64(uint32(x)), uint64(uint32(x>>32))
	y0, y1 := uint64(uint32(y)), uint64(uint32(y>>32))
	p11, p01, p10, p00 := x1*y1, x0*y1, x1*y0, x0*y0
	mid := p10 + p00>>32 + uint64(uint32(p01))

	return p11 + mid>>32 + p01>>32, mid<<32 | uint64(uint32(p00))
}

func mul128hi(x, y uint64) uint64 {
	x0, x1 := uint64(uint32(x)), uint64(uint32(x>>32))
	y0, y1 := uint64(uint32(y)), uint64(uint32(y>>32))
	p11, p01, p10, p00 := x1*y1, x0*y1, x1*y0, x0*y0
	mid := p10 + p00>>32 + uint64(uint32(p01))

	return p11 + mid>>32 + p01>>32
}

// (x*y)>>64 => 128-bit product (lo+hi)
func mul192hi(xhi, xlo, y uint64) (uint64, uint64) {
	z2, z1 := mul128(xhi, y)
	z1c := mul128hi(xlo, y)
	z1 += z1c

	return z2 + b2i(z1 < z1c), z1
}

// parseInteger parses an integer in any base. Negative numbers wrap to 64 bits, and numbers out of range give the largest one.
func parseInteger(s string, base int) (float64, bool) {
	s = strings.Trim(s, spaces)
	digits, negative := strings.CutPrefix(s, "-")

	if !negative {
		digits = strings.TrimPrefix(digits, "+")
	}

	if base == 16 && len(digits) > 2 && strings.EqualFold(digits[:2], "0x") {
		digits = digits[2:]
	}

	n, err := strconv.ParseUint(digits, base, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0, false
	}

	if negative && err == nil { // the limit has no sign
		n = -n
	}

	return float64(n), true
}

// parseNumber parses a decimal or hexadecimal number like the reference implementation, which leaves it to C.
func parseNumber(s string) (float64, bool) {
	s = strings.Trim(s, spaces)

	if strings.Contains(s, "_") { // which Go allows
		return 0, false
	}

	// Go needs an exponent for hexadecimal numbers
	if digits := strings.ToLower(strings.TrimLeft(s, "+-")); strings.HasPrefix(digits, "0x") && !strings.Contains(digits, "p") {
		s += "p0"
	}

	f, err := strconv.ParseFloat(s, 64)

	// numbers out of range are infinite
	return f, err == nil || errors.Is(err, strconv.ErrRange)
}

func global_tonumber(args Args) (r []Val, err error) {
	value := args.GetAny()
	base := args.getInt(10)

	if base < 2 || base > 36 {
		return nil, args.invalidArg(2, "base out of range")
	}

	if base == 10 && IsNum(value) {
		return args.Rets(value), nil
	}

	str, ok := AsString(value)
	if !ok {
		if base == 10 {
			return args.Rets(NilVal), nil
		}

		return nil, invalidArgType(1, args.Name, "string", TypeOf(value))
	}

	var n float64

	if base == 10 {
		n, ok = parseNumber(str)
	} else {
		n, ok = parseInteger(str, base)
	}

	if !ok {
		return args.Rets(NilVal), nil
	}

	return args.Rets(Num(n)), nil
}

func printexp(buf *bufPos, v int) string {
	p, b := buf.pos, buf.buf
	b[p] = 'e'

	if v < 0 {
		b[p+1] = '-'
		v = -v
	} else {
		b[p+1] = '+'
	}

	if v >= 100 {
		b[p+2] = '0' + byte(v/100)
		p++
		v %= 100
	}

	dt := v * 2
	b[p+2], b[p+3] = kDigitTable[dt], kDigitTable[dt+1]

	return string(b[:p+4])
}

func printunsignedrev(end *bufPos, num uint64) {
	for num >= 10_000 {
		tail := num % 10_000
		dt1, dt2 := tail/100*2, tail%100*2

		end.Set(-4, kDigitTable[dt1])
		end.Set(-3, kDigitTable[dt1+1])
		end.Set(-2, kDigitTable[dt2])
		end.Set(-1, kDigitTable[dt2+1])

		num /= 10_000
		end.pos -= 4
	}

	for num >= 10 {
		dt := num % 100 * 2

		end.Set(-2, kDigitTable[dt])
		end.Set(-1, kDigitTable[dt+1])

		num /= 100
		end.pos -= 2
	}

	if num != 0 {
		end.pos--

		end.Set0('0' + byte(num))
	}
}

// 9.3. Rounding to odd (+ figure 8 + result 23)
func roundodd(ghi, glo, cp uint64) uint64 {
	yhi, ylo := mul128(ghi, cp)
	xhi := mul128hi(glo, cp)
	z := ylo + xhi

	return yhi + b2i(z < xhi) | b2i(z > 1)
}

func schubfach(exponent int, c uint64) (uint64, int) {
	// 9.1. Computing k and h
	const (
		Q = 20
		C = 315_652 // floor(2^Q * log10(2))
		A = -131_008 // floor(2^Q * log10(3/4))
		C2 = 3_483_294 // floor(2^Q * log2(10))
	)

	// Extract c & q such that c*2^q == |v|
	q := exponent - 1_023 - 51

	if exponent != 0 { // normal numbers have implicit leading 1
		c |= 1 << 52
		q--
	}

	// 8.3. Fast path for integers
	if uint(-q) < 53 && c&(1<<-q-1) == 0 {
		return c >> -q, 0
	}

	// 5. Rounding interval
	irr := c == 1<<52 && q != -1_074 // Qmin
	out := uint64(int(c & 1))
	// 9.8.1. Boundaries for c
	cbl := 4*c - 2 + b2i(irr)
	cb := 4 * c
	cbr := 4*c + 2

	var k int

	if irr {
		k = (q*C + A) >> Q
	} else {
		k = q * C >> Q
	}

	// 9.8.2. Overestimates of powers of 10
	// Recover 10^-k fraction using compact tables generated by tools/numutils.py
	// The 128-bit fraction is encoded as 128-bit baseline * power-of-5 * scale + offset
	gtoff := -k - kPow10TableMin
	g15 := gtoff & 15
	gt := kPow10Table[gtoff>>4]
	h := q + -k*C2>>Q + 1 // see (9) in 9.9
	ghi, glo := mul192hi(gt[0], gt[1], kPow5Table[g15])
	// Apply 1-bit scale + 3-bit offset; note, offset is intentionally applied without carry, numutils.py validates that this is sufficient
	gterr := gt[2] >> (g15 * 4) & 15
	gtscale := gterr >> 3
	ghi <<= gtscale
	ghi += glo >> 63 & gtscale
	glo <<= gtscale
	glo -= gterr&7 - 4
	// 9.9. Boundaries for v
	vbl := roundodd(ghi, glo, cbl<<h)
	vb := roundodd(ghi, glo, cb<<h)
	vbr := roundodd(ghi, glo, cbr<<h)
	// Main algorithm; see figure 7 + figure 9
	s := vb / 4
	if s >= 10 {
		sp := s / 10

		if upin, wpin := vbl+out <= 40*sp, vbr >= 40*sp+40+out; upin != wpin {
			return sp + b2i(wpin), k + 1
		}
	}

	// Figure 7 contains the algorithm to select between u (s) and w (s+1)
	// rup computes the last 4 conditions in that algorithm
	// rup is only used when uin == win, but since these branches predict poorly we use branchless selects
	if uin, win := vbl+out <= 4*s, 4*s+4+out <= vbr; uin != win {
		return s + b2i(win), k
	}

	rup := vb >= 4*s+2+1-s&1

	return s + b2i(rup), k
}

func trimzero(end *bufPos) {
	for end.Get(-1) == '0' {
		end.pos--
	}
}

func num2str2(exponent int, fraction uint64, buf *bufPos) string {
	// print the decimal to a temporary buffer; we'll need to insert the decimal point and figure out the format
	const decend = 20 // significand needs at most 17 digits; the rest of the buffer may be copied using fixed length memcpy
	// convert binary to decimal using Schubfach
	// fmt.Print("Schubfach: ", exponent, fraction, "\n")

	s, k := schubfach(exponent, fraction)
	dec := &bufPos{
		buf: {},
		pos: decend,
	}

	printunsignedrev(dec, s)

	declen := decend - dec.pos
	dot := declen + k
	// the limits are somewhat not arbitrary
	if dot < -5 || dot > 21 {
		// scientific format
		buf.Set0(dec.Get0())
		buf.Set(1, '.')
		copy(buf.buf[buf.pos+2:], dec.buf[dec.pos+1:])

		buf.pos += declen + 1

		trimzero(buf)

		if buf.Get(-1) == '.' {
			buf.pos--
		}

		return printexp(buf, dot-1)
	}

	// fixed point format
	if dot <= 0 {
		buf.Set0('0')
		buf.Set(1, '.')

		for i := range -dot {
			buf.Set(i+2, '0')
		}

		copy(buf.buf[buf.pos+2-dot:], dec.buf[dec.pos:])

		buf.pos += 2 + -dot + declen

		trimzero(buf)

		return buf.String()
	}

	if dot == declen {
		// no dot
		copy(buf.buf[buf.pos:], dec.buf[dec.pos:])

		// fmt.Println("no dot", dec, buf, dot, declen)
		buf.pos += dot

		return buf.String()
	}

	if dot > declen {
		// fmt.Println("no dot, zero padding", declen, dot)
		copy(buf.buf[buf.pos:], dec.buf[dec.pos:])

		for i := range dot - declen {
			buf.Set(i+declen, '0')
		}

		return string(buf.buf[:buf.pos+dot])
	}
	// dot in the middle
	copy(buf.buf[buf.pos:][:dot], dec.buf[dec.pos:][:dot])
	buf.Set(dot, '.')
	copy(buf.buf[buf.pos+dot+1:], dec.buf[dec.pos+dot:])

	buf.pos += declen + 1

	trimzero(buf)

	return buf.String()
}

func num2str(n float64) string {
	// IEEE-754
	bits := math.Float64bits(n)
	exponent := int(bits >> 52 & 0x7ff)
	fraction := bits & (1<<52 - 1)
	sign := uint8(bits>>63) == 0 // nock moment #2

	if exponent == 0x7ff {
		// specials
		if fraction != 0 {
			return "nan"
		}

		if sign {
			return "inf"
		}

		return "-inf"
	}

	if exponent == 0 && fraction == 0 {
		// zero
		if sign {
			return "0"
		}

		return "-0"
	}

	s := num2str2(exponent, fraction, {})

	// sign bit
	if sign {
		return s
	}

	return "-" + s
}
