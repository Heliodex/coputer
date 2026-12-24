package std

import (
	"errors"
	"unicode/utf8"

	. "github.com/Heliodex/coputer/litecode/types"
	"golang.org/x/text/unicode/norm"
)

var (
	errInvalidUTF8 = errors.New("invalid UTF-8 code")
	codesIter = MakeFn("codes", iter_aux)
	Libutf8 = NewLib([]Function{
		MakeFn("char", utf8_char),
		MakeFn("codes", utf8_codes),
		MakeFn("codepoint", utf8_codepoint),
		MakeFn("len", utf8_len),
		MakeFn("offset", utf8_offset),
		// MakeFn("graphemes", utf8_graphemes), // we can't actually test this, mainly due to the fact it... doesn't exist in the reference implementation..?
		MakeFn("nfcnormalize", utf8_nfcnormalize), // these are also untestable but they're so trivial here
		MakeFn("nfdnormalize", utf8_nfdnormalize),
	}, map[string]Val{"charpattern": Str("[\x00-\x7F\xC2-\xF4][\x80-\xBF]*")})
)

// decode reads the character at i, returning the index after it.
func decode(s string, i int) (code rune, end int, ok bool) {
	code, size := utf8.DecodeRuneInString(s[i:])

	return code, i + size, code != utf8.RuneError || size > 1
}

// iscont reports whether there is a continuation byte at i.
func iscont(s string, i int) bool {
	return i < len(s) && !utf8.RuneStart(s[i])
}

func iter_aux(args Args) (cps []Val, err error) {
	s := args.GetString()
	n := args.getInt() - 1

	if n < 0 { // first iteration?
		n = 0 // start from here
	} else if n < len(s) {
		n++ // skip current byte

		for iscont(s, n) {
			n++ // and its continuations
		}
	}

	if n >= len(s) {
		return // no more codepoints
	}

	code, end, ok := decode(s, n)
	if !ok || iscont(s, end) {
		return nil, errInvalidUTF8
	}

	return args.Rets(Num(float64(n+1)), Num(float64(code))), nil
}

func utf8_char(args Args) (r []Val, err error) {
	var bs []byte

	for i := range args.List {
		c := args.getInt()

		switch {
		case c < 0 || c > utf8.MaxRune:
			return nil, args.invalidArg(i+1, "value out of range")
		case 0xD800 <= c && c <= 0xDFFF:
			// surrogates can be encoded, even though they are not valid and Go replaces them
			bs = append(bs, 0xE0|byte(c>>12), 0x80|byte(c>>6&0x3F), 0x80|byte(c&0x3F))
		default:
			bs = utf8.AppendRune(bs, rune(c))
		}
	}

	return args.Rets(Str(string(bs))), nil
}

func utf8_codes(args Args) (r []Val, err error) {
	str := args.GetString()

	return args.Rets(FnVal(codesIter), Str(str), Num(float64(0))), nil
}

// func utf8_graphemes(args Args) (r Rets, err error) {
// 	panic("not implemented")
// }

func utf8_nfcnormalize(args Args) (r []Val, err error) {
	s := args.GetString()

	return args.Rets(Str(norm.NFC.String(s))), nil
}

func utf8_nfdnormalize(args Args) (r []Val, err error) {
	s := args.GetString()

	return args.Rets(Str(norm.NFD.String(s))), nil
}

// relative string position: negative means back from end
func utf8_posrelat(pos, len int) int {
	if pos >= 0 {
		return pos
	}

	if 0-pos > len {
		return 0
	}

	return len + pos + 1
}

func utf8_codepoint(args Args) (cps []Val, err error) {
	s := args.GetString()
	i := args.getInt(1)
	j := args.getInt(float64(i))
	posi, pose := utf8_posrelat(i, len(s)), utf8_posrelat(j, len(s))

	if posi < 1 {
		return nil, args.invalidArg(2, "out of range")
	}

	if pose > len(s) {
		return nil, args.invalidArg(3, "out of range")
	}

	if pose-posi >= maxResults {
		return nil, errSliceTooLong
	}

	for pos := posi - 1; pos < pose; {
		code, end, ok := decode(s, pos)
		if !ok {
			return nil, errInvalidUTF8
		}

		cps = append(cps, Num(float64(code)))
		pos = end
	}

	return
}

// returns the number of characters, or nil and the position of the first invalid byte
func utf8_len(args Args) (r []Val, err error) {
	s := args.GetString()
	posi, pose := utf8_posrelat(args.getInt(1), len(s)), utf8_posrelat(args.getInt(-1), len(s))

	if posi < 1 || posi > len(s)+1 {
		return nil, args.invalidArg(2, "initial position out of string")
	}

	if pose > len(s) {
		return nil, args.invalidArg(3, "final position out of string")
	}

	var n int

	for pos := posi - 1; pos < pose; n++ {
		_, end, ok := decode(s, pos)
		if !ok {
			return args.Rets(NilVal, Num(float64(pos+1))), nil
		}

		pos = end
	}

	return args.Rets(Num(float64(n))), nil
}

func utf8_offset(args Args) (r []Val, err error) {
	s := args.GetString()
	n := args.getInt()
	start := 1

	if n < 0 {
		start = len(s) + 1
	}

	pos := utf8_posrelat(args.getInt(float64(start)), len(s)) - 1
	if pos < 0 || pos > len(s) {
		return nil, args.invalidArg(3, "position out of range")
	}

	if n == 0 {
		// find beginning of current byte sequence
		for pos > 0 && iscont(s, pos) {
			pos--
		}

		return args.Rets(Num(float64(pos + 1))), nil
	}

	if iscont(s, pos) {
		return nil, errors.New("initial position is a continuation byte")
	}

	for ; n < 0 && pos > 0; n++ { // move back
		// find beginning of previous character
		for pos--; pos > 0 && iscont(s, pos); {
			pos--
		}
	}

	if n > 0 {
		// do not move for 1st character
		for n--; n > 0 && pos < len(s); n-- {
			// find beginning of next character
			for pos++; iscont(s, pos); {
				pos++
			}
		}
	}

	if n != 0 { // did it find a given character?
		return args.Rets(NilVal), nil // no such character
	}

	return args.Rets(Num(float64(pos + 1))), nil
}
