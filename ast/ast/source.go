package ast

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"
)

type (
	Number float64
	String string
)

var (
	escapes = map[byte]string{
		'\a': `\a`,
		'\b': `\b`,
		'\f': `\f`,
		'\n': `\n`,
		'\r': `\r`,
		'\t': `\t`,
		'\v': `\v`,
		// idk about \z
	}

	// jsonEscapes gives the characters of the JSON escapes that aren't the character after the backslash.
	jsonEscapes = map[byte]byte{'b': '\b', 'f': '\f', 'n': '\n', 'r': '\r', 't': '\t'}
)

func BinopToSource(name string) string {
	switch name {
	case "Add":
		return "+"
	case "Sub":
		return "-"
	case "Mul":
		return "*"
	case "Div":
		return "/"
	case "Mod":
		return "%"
	case "Pow":
		return "^"
	case "FloorDiv":
		return "//"
	case "CompareLt":
		return "<"
	case "CompareGt":
		return ">"
	case "CompareLe":
		return "<="
	case "CompareGe":
		return ">="
	case "CompareEq":
		return "=="
	case "CompareNe":
		return "~="
	case "And":
		return "and"
	case "Or":
		return "or"
	case "Concat":
		return ".."
	}

	panic("bad binop: " + name)
}

func (n Number) MarshalJSON() ([]byte, error) {
	if float64(n) == math.Inf(1) {
		return json.Marshal("Infinity")
	}

	return json.Marshal(float64(n))
}

func (n *Number) UnmarshalJSON(data []byte) (err error) {
	// check if it's "Infinity"
	if string(data) == `"Infinity"` {
		*n = Number(math.Inf(1))

		return
	}

	var f float64

	if err = json.Unmarshal(data, &f); err != nil {
		return
	}

	*n = Number(f)

	return
}

// oh god
func NumberToSource(n Number) string {
	if math.IsInf(float64(n), 1) {
		return "math.huge" // luau's max number is 1e308, so 1e309 is inf
	}

	if math.IsInf(float64(n), -1) {
		return "-math.huge" // shouldn't ever happen because negative numbers aren't possible in the AST, but whatever
	}

	rep := fmt.Sprintf("%g", n)
	rep = strings.Replace(rep, "e+", "e", 1)

	for strings.Contains(rep, "e0") {
		rep = strings.Replace(rep, "e0", "e", 1)
	}

	for strings.Contains(rep, "e-0") {
		rep = strings.Replace(rep, "e-0", "e-", 1)
	}

	if strings.Contains(rep, "e-") || !strings.Contains(rep, "e") {
		return rep
	}

	// check if the exponent matches the number of decimal places, in which case we can just remove it
	eSplit := strings.Split(rep, "e")
	if len(eSplit) == 1 {
		return rep
	}

	dotSplit := strings.Split(eSplit[0], ".")
	if len(dotSplit) == 1 {
		return rep
	}

	if start, decimal, exponent := dotSplit[0], dotSplit[1], eSplit[1]; exponent == fmt.Sprintf("%d", len(decimal)) {
		return start + decimal
	}

	return rep
}

func (s String) MarshalJSON() ([]byte, error) {
	return json.Marshal(string(s))
}

// oh god
// trying to get the JSON strings from luau-ast's insane format
func (s *String) UnmarshalJSON(data []byte) error {
	in := data[1 : len(data)-1]
	out := make([]byte, 0, len(in))

	for i := 0; i < len(in); i++ {
		if in[i] != '\\' {
			out = append(out, in[i])
			continue
		}

		i++

		if c := in[i]; c != 'u' {
			if esc, ok := jsonEscapes[c]; ok {
				c = esc
			}

			out = append(out, c)

			continue
		}

		// a byte is written as the hex digits of a signed number, so there are 4 of them, or 8 when it is over 127
		digits := 4

		if bytes.HasPrefix(in[i+1:], []byte("ffffff")) {
			digits = 8
		}

		if i+digits >= len(in) {
			return errors.New("truncated unicode escape")
		}

		decoded, err := hex.DecodeString(string(in[i+1 : i+1+digits]))
		if err != nil {
			return err
		}

		out = append(out, decoded[len(decoded)-1])
		i += digits
	}

	*s = String(out)

	return nil
}

func UnopToSource(name string) string {
	switch name {
	case "Not":
		return "not "
	case "Minus":
		return "-"
	case "Len":
		return "#"
	}

	panic("bad unop: " + name)
}

// escapeString escapes a string so it can be written between delimiters, escaping each byte in special with a backslash.
func escapeString(str, special string) string {
	var b strings.Builder

	for i := 0; i < len(str); {
		r, size := utf8.DecodeRuneInString(str[i:])
		c := str[i]

		switch {
		case r == utf8.RuneError && size == 1, c < ' ', c == 0x7f:
			if esc, ok := escapes[c]; ok {
				b.WriteString(esc)
			} else if i+1 < len(str) && '0' <= str[i+1] && str[i+1] <= '9' {
				// all three digits are needed, so that the digit after them isn't taken as part of the escape
				fmt.Fprintf(&b, "\\%03d", c)
			} else {
				fmt.Fprintf(&b, "\\%d", c)
			}
		case c == '\\' || strings.IndexByte(special, c) >= 0:
			b.WriteByte('\\')
			b.WriteByte(c)
		default:
			b.WriteString(str[i : i+size])
		}

		i += size
	}

	return b.String()
}

// we're not gonna use `string`s here, to reserve those for only interpolated strings
func StringToSource(str string) string {
	if strings.Contains(str, "\n") && !strings.ContainsAny(str, "\a\b\f\r\t\v") && utf8.ValidString(str) {
		// [[string]] or [=...[string]=...]
		// these types of strings can't hold escapes
		content := str

		// the first newline in one of these strings isn't part of its value
		if str[0] == '\n' {
			content = "\n" + str
		}

		for eqCount := 0; ; eqCount++ {
			eqs := strings.Repeat("=", eqCount)

			// a string ending in ] can also end early
			if endDelimiter := "]" + eqs + "]"; strings.Index(content+endDelimiter, endDelimiter) == len(content) {
				return "[" + eqs + "[" + content + endDelimiter
			}
		}
	}

	// prefer double quotes, unless they would need more escapes
	quote := "\""

	if strings.Count(str, "\"") > strings.Count(str, "'") {
		quote = "'"
	}

	return quote + escapeString(str, quote) + quote
}
