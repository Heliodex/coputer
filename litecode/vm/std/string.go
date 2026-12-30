package std

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	. "github.com/Heliodex/coputer/litecode/types"
)

// matching yeyyy

type formatSpec struct {
	minus, plus, space, alt, zero bool
	width, prec int // prec is -1 if there is none
}

const (
	cap_unfinished = -1
	cap_position = -2
	l_esc = '%'
	specials = "^$*+?.([%-"
	// maxcalls       = 200
)

var Libstring = NewLib([]Function{
	MakeFn("byte", string_byte),
	MakeFn("char", string_char),
	MakeFn("find", string_find),
	MakeFn("format", string_format),
	MakeFn("gmatch", string_gmatch),
	MakeFn("gsub", string_gsub),
	MakeFn("len", string_len),
	MakeFn("lower", string_lower),
	MakeFn("match", string_match),
	// buffer should be used instead of pack/packsize
	MakeFn("rep", string_rep),
	MakeFn("reverse", string_reverse),
	MakeFn("split", string_split),
	MakeFn("sub", string_sub),
	// buffer should be used instead of unpack
	MakeFn("upper", string_upper),
})

// pad fills an item to the width of the format, putting zeros between the sign or base prefix and the rest.
func (f formatSpec) pad(prefix, body string, zero bool) string {
	n := f.width - len(prefix) - len(body)

	switch {
	case n <= 0:
		return prefix + body
	case f.minus:
		return prefix + body + strings.Repeat(" ", n)
	case zero:
		return prefix + strings.Repeat("0", n) + body
	}

	return strings.Repeat(" ", n) + prefix + body
}

func (f formatSpec) integer(prefix string, v uint64, base int) string {
	digits := strconv.FormatUint(v, base)

	if f.prec == 0 && v == 0 {
		digits = ""
	}

	if n := f.prec - len(digits); n > 0 {
		digits = strings.Repeat("0", n) + digits
	}

	if f.alt && base == 8 && !strings.HasPrefix(digits, "0") {
		digits = "0" + digits
	} else if f.alt && base == 16 && v != 0 {
		prefix = "0x"
	}

	return f.pad(prefix, digits, f.zero && f.prec < 0)
}

func (f formatSpec) sign(negative bool) string {
	switch {
	case negative:
		return "-"
	case f.plus:
		return "+"
	case f.space:
		return " "
	}

	return ""
}

func (f formatSpec) float(n float64, verb byte) string {
	if math.IsNaN(n) {
		// the sign of a nan depends on the architecture
		return f.pad(f.sign(false), "nan", false)
	}

	sign := f.sign(math.Signbit(n))
	n = math.Abs(n)

	if math.IsInf(n, 0) {
		return f.pad(sign, "inf", false)
	}

	prec := f.prec
	if prec < 0 {
		prec = 6
	}

	if f.alt {
		return f.pad(sign, fmt.Sprintf("%#.*"+string(verb), prec, n), f.zero)
	}

	return f.pad(sign, strconv.FormatFloat(n, verb, prec, 64), f.zero)
}

// stole from ctype
func isalpha(c byte) bool {
	return c|32-'a' < 26
}

func iscntrl(c byte) bool {
	return c < ' ' || c == 127
}

func isdigit(c byte) bool {
	return c-'0' < 10
}

func isalnum(c byte) bool {
	return isalpha(c) || isdigit(c)
}

func isgraph(c byte) bool {
	return c-'!' < 94
}

func islower(c byte) bool {
	return c-'a' < 26
}

func ispunct(c byte) bool {
	return isgraph(c) && !isalnum(c)
}

func isspace(c byte) bool {
	return c == ' ' || c-'\t' < 5
}

func isupper(c byte) bool {
	return c-'A' < 26
}

func isxdigit(c byte) bool {
	return isdigit(c) || c|32-'a' < 6
}

// mapBytes applies a function to every byte of a string, as strings are not necessarily UTF-8.
func mapBytes(s string, f func(byte) byte) string {
	bs := []byte(s)

	for i, c := range bs {
		bs[i] = f(c)
	}

	return string(bs)
}

func quote(s string) string {
	var b strings.Builder

	b.WriteByte('"')

	for i := range len(s) {
		switch w := s[i]; w {
		case '\n', '"', '\\':
			b.WriteByte('\\')
			b.WriteByte(w)
		case '\r':
			b.WriteString("\\r")
		case 0:
			b.WriteString("\\000")
		default:
			b.WriteByte(w)
		}
	}

	b.WriteByte('"')

	return b.String()
}

// scanDigits reads a number of up to 2 digits from i, returning the index after it.
func scanDigits(s string, i int) (n, end int) {
	for end = i; end < min(i+2, len(s)) && isdigit(s[end]); end++ {
		n = n*10 + int(s[end]-'0')
	}

	return
}

// scanformat parses the part of a format item before the conversion, returning the index of the conversion. This is the length of the format if the conversion is missing.
func scanformat(strfrmt string) (f formatSpec, p int, err error) {
	const flags = "-+ #0"

	for ; p < len(strfrmt) && strings.IndexByte(flags, strfrmt[p]) != -1; p++ {
		switch strfrmt[p] {
		case '-':
			f.minus = true
		case '+':
			f.plus = true
		case ' ':
			f.space = true
		case '#':
			f.alt = true
		case '0':
			f.zero = true
		}
	}

	if p > len(flags) {
		return f, 0, errors.New("invalid format (repeated flags)")
	}

	f.width, p = scanDigits(strfrmt, p)
	f.prec = -1

	if p < len(strfrmt) && strfrmt[p] == '.' {
		f.prec, p = scanDigits(strfrmt, p+1)
	}

	if p < len(strfrmt) && isdigit(strfrmt[p]) {
		return f, 0, errors.New("invalid format (width or precision too long)")
	}

	return
}

func string_char(args Args) (r []Val, err error) {
	l := len(args.List)
	bytes := make([]byte, l)

	for i := range l {
		c := args.getInt()
		if c != int(byte(c)) {
			return nil, args.invalidArg(i+1, "invalid value")
		}

		bytes[i] = byte(c)
	}

	return args.Rets(Str(string(bytes))), nil
}

func string_find(args Args) (r []Val, err error) {
	s, p := args.GetString(), args.GetString()
	i := args.getInt(1)
	plain := !falsy(args.GetAny(NilVal))

	return stringFindAux(s, p, i, plain, true)
}

func string_gmatch(args Args) (r []Val, err error) {
	s, p := args.GetString(), args.GetString()
	ls := len(s)

	var start int

	gmatch := func(args Args) (r []Val, err error) {
		for caps := (&captures{}); start <= ls; start++ {
			caps.level = 0

			end, err := matchPos(s, p, start, 0, caps)
			if err != nil {
				return nil, err
			}

			if end == -1 {
				continue
			}

			// we got a match
			r, err = pushCaptures(caps, s, start, end, false)
			start = max(start+1, end)

			return r, err
		}

		return
	}

	return args.Rets(FnVal(MakeFn("gmatch", gmatch))), nil
}

func string_len(args Args) (r []Val, err error) {
	s := args.GetString()

	return args.Rets(Num(float64(len(s)))), nil
}

func string_match(args Args) (r []Val, err error) {
	s, p := args.GetString(), args.GetString()
	i := args.getInt(1)

	return stringFindAux(s, p, i, false, false)
}

func string_posrelat(pos, l int) int {
	// relative string position: negative means back from end
	if pos < 0 {
		pos += l + 1
	}

	return max(0, pos)
}

func string_byte(args Args) (bytes []Val, err error) {
	s := args.GetString()
	posi := string_posrelat(args.getInt(1), len(s))
	pose := string_posrelat(args.getInt(float64(posi)), len(s))
	posi, pose = max(posi, 1), min(pose, len(s))

	if posi > pose {
		return // empty interval; return no values
	}

	if pose-posi >= maxResults {
		return nil, errSliceTooLong
	}

	bytes = make([]Val, pose-posi+1)

	for i := range bytes {
		bytes[i] = Num(float64(s[posi-1+i]))
	}

	return
}

func string_rep(args Args) (r []Val, err error) {
	s := args.GetString()
	n := max(args.getInt(), 0)

	if len(s)*n > maxStringSize {
		return nil, errors.New("resulting string too large")
	}

	return args.Rets(Str(strings.Repeat(s, n))), nil
}

func string_reverse(args Args) (r []Val, err error) {
	s := args.GetString()
	rs := []byte(s) // []rune(s)

	for i, j := 0, len(rs)-1; i < j; i, j = i+1, j-1 {
		rs[i], rs[j] = rs[j], rs[i]
	}

	return args.Rets(Str(string(rs))), nil
}

func string_split(args Args) (r []Val, err error) {
	s := args.GetString()
	separator := args.GetString(",")
	n := len(s) // an empty separator splits every byte

	if separator != "" {
		n = strings.Count(s, separator) + 1
	}

	if n > maxTableSize {
		return nil, errTableOverflow
	}

	a := make([]Val, n)

	for i := range a {
		if separator == "" {
			a[i] = Str(s[i:][:1])
			continue
		}

		var part string

		part, s, _ = strings.Cut(s, separator)
		a[i] = Str(part)
	}

	return args.Rets(TableVal(&Table{
		List: a,
	})), nil
}

func string_sub(args Args) (r []Val, err error) {
	s := args.GetString()
	l := len(s)
	start, end := string_posrelat(args.getInt(), l), string_posrelat(args.getInt(-1), l)
	start, end = max(start, 1), min(end, l)

	if end < start {
		return args.Rets(Str("")), nil
	}

	return args.Rets(Str(s[start-1 : end])), nil
}

// toUint64 converts a number to a 64-bit integer, wrapping negative numbers.
func toUint64(n float64) uint64 {
	switch {
	case n >= 1<<64:
		return 0
	case n >= 1<<63:
		return 1<<63 | uint64(n-1<<63)
	}

	return uint64(toInt64(n))
}

// formatItem formats the next argument. The conversion is empty if the format ends before it.
func formatItem(args *Args, f formatSpec, conversion string) (string, error) {
	var verb byte

	if conversion != "" {
		verb = conversion[0]
	}

	switch verb {
	case 'c':
		return f.pad("", string([]byte{byte(args.getInt())}), false), nil
	case 'd', 'i':
		n := toInt64(args.GetNumber())
		if n < 0 {
			return f.integer("-", -uint64(n), 10), nil
		}

		return f.integer(f.sign(false), uint64(n), 10), nil
	case 'u':
		return f.integer("", toUint64(args.GetNumber()), 10), nil
	case 'o':
		return f.integer("", toUint64(args.GetNumber()), 8), nil
	case 'x':
		return f.integer("", toUint64(args.GetNumber()), 16), nil
	case 'X':
		return strings.ToUpper(f.integer("", toUint64(args.GetNumber()), 16)), nil
	case 'e', 'f', 'g':
		return f.float(args.GetNumber(), verb), nil
	case 'E', 'G':
		return strings.ToUpper(f.float(args.GetNumber(), verb|32)), nil
	case 'q':
		return quote(args.GetString()), nil
	case 's':
		s := args.GetString()
		// no format necessary to begin with, or no precision and string is too long to be formatted
		if f == (formatSpec{
			prec: -1,
		}) || f.prec < 0 && len(s) >= 100 {
			return s, nil
		}

		// formatting stops at a null byte
		s, _, _ = strings.Cut(s, "\x00")

		if f.prec >= 0 {
			s = s[:min(f.prec, len(s))]
		}

		return f.pad("", s, false), nil
	case '*':
		//  %* is parsed above, so if we got here we must have a %...*
		return "", errors.New("%* does not take a form")
	}

	// also treat cases `pnLlh'
	return "", errors.New("invalid option '%" + conversion + "' to 'format'")
}

func tolower(c byte) byte {
	if isupper(c) {
		return c + 'a' - 'A'
	}

	return c
}

func string_lower(args Args) (r []Val, err error) {
	s := args.GetString()

	return args.Rets(Str(mapBytes(s, tolower))), nil
}

func toupper(c byte) byte {
	if islower(c) {
		return c + 'A' - 'a'
	}

	return c
}

func string_upper(args Args) (r []Val, err error) {
	s := args.GetString()

	return args.Rets(Str(mapBytes(s, toupper))), nil
}

// writeString adds to a string being built, unless it would get longer than strings can be.
func writeString(b *strings.Builder, s string) error {
	if len(s) > maxStringSize-b.Len() {
		return errTooBig
	}

	b.WriteString(s)

	return nil
}

func Fmtstring(strfrmt string, args Args) (string, error) {
	var b strings.Builder

	for {
		text, rest, found := strings.Cut(strfrmt, "%")

		if err := writeString(&b, text); err != nil {
			return "", err
		}

		if !found {
			return b.String(), nil
		}

		if strings.HasPrefix(rest, "%") {
			b.WriteByte(l_esc) // %%

			strfrmt = rest[1:]

			continue
		}

		var sub string

		if strings.HasPrefix(rest, "*") {
			sub = ToString(args.GetAny())
			strfrmt = rest[1:]
		} else {
			// format item
			args.CheckNextArg()

			f, p, err := scanformat(rest)
			if err != nil {
				return "", err
			}

			end := min(p+1, len(rest))

			if sub, err = formatItem(&args, f, rest[p:end]); err != nil {
				return "", err
			}

			strfrmt = rest[end:]
		}

		if err := writeString(&b, sub); err != nil {
			return "", err
		}
	}
}

func add_s(caps *captures, b *strings.Builder, s string, si, ei int, news string) error {
	for {
		text, rest, found := strings.Cut(news, "%")
		if err := writeString(b, text); err != nil || !found {
			return err
		}

		if rest == "" || rest[0] != l_esc && !isdigit(rest[0]) {
			return fmt.Errorf("invalid use of '%c' in replacement string", l_esc)
		}

		sub := "%" // always %?

		if c := rest[0]; c == '0' {
			sub = s[si:ei]
		} else if c != l_esc {
			r, err := pushCapture(caps, s, si, ei, int(c-'1'))
			if err != nil {
				return err
			}

			sub = ToString(r)
		}

		// add capture to accumulated result
		if err := writeString(b, sub); err != nil {
			return err
		}

		news = rest[1:]
	}
}

func add_value(caps *captures, b *strings.Builder, co *Coroutine, s string, si, ei int, next Val) (err error) {
	var val Val

	if n, ok := AsString(next); ok {
		return add_s(caps, b, s, si, ei, n)
	} else if n, ok := AsFunction(next); ok {
		cs, err := pushCaptures(caps, s, si, ei, false)
		if err != nil {
			return err
		}

		rets, err := (*n.Run)(co, cs...)
		if err != nil {
			return err
		}

		if len(rets) != 0 {
			val = rets[0]
		}
	} else if n, ok := AsTable(next); ok {
		r, err := pushCapture(caps, s, si, ei, 0)
		if err != nil {
			return err
		}

		val = n.Get(r) // a position capture is a number
	}

	if falsy(val) { // nil or false?
		return writeString(b, s[si:ei]) // keep original text
	}

	news, ok := AsString(val)
	if !ok {
		return fmt.Errorf("invalid replacement value (a %s)", TypeOf(val))
	}

	return writeString(b, news) // add result to accumulator
}

func string_format(args Args) (r []Val, err error) {
	strfrmt := args.GetString()

	res, err := Fmtstring(strfrmt, args)
	if err != nil {
		return
	}

	return args.Rets(Str(res)), nil
}

func string_gsub(args Args) (r []Val, err error) {
	src := args.GetString()
	p := args.GetString()
	next := args.GetAny()

	if !IsString(next) && !IsFunction(next) && !IsTable(next) {
		return nil, fmt.Errorf("invalid argument #3 to 'gsub' (string/function/table expected, got %s)", TypeOf(next))
	}

	srcl := len(src)
	m, pis, sis := args.getInt(float64(srcl+1)), 0, 0

	var anchor bool

	if len(p) > 0 && p[0] == '^' {
		anchor = true
		pis = 1
	}

	var (
		n int // number of replacements
		b strings.Builder
	)

	caps := &captures{}

	for n < m {
		caps.level = 0

		e, err := matchPos(src, p, sis, pis, caps)
		if err != nil {
			return nil, err
		}

		if e != -1 {
			n++

			if err = add_value(caps, &b, args.Co, src, sis, e, next); err != nil {
				return nil, err
			}
		}

		if e != -1 && e > sis { // non-empty match?
			sis = e // skip it
		} else if sis < srcl {
			b.WriteByte(src[sis])

			sis++
		} else {
			break
		}

		if anchor {
			break
		}
	}

	if err = writeString(&b, src[sis:]); err != nil {
		return
	}

	return args.Rets(Str(b.String()), Num(float64(n))), nil
}
