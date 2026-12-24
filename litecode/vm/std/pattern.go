// Pattern matching seems to be some sort of "great filter" for Lua/Luau VM implementations in other languages.
// Where I now stand, many have fallen before me.

package std

import (
	"errors"
	"fmt"
	"strings"

	. "github.com/Heliodex/coputer/litecode/types"
)

type (
	capture struct {
		init, len int
	}

	captures struct {
		level int
		// depth is the number of nested matchPos calls
		depth int
		captures []capture
	}
)

// loggin shit for login' shit
// var depth = 0

// func dlog(a ...any) {
// 	fmt.Print(strings.Repeat("  ", depth))
// 	fmt.Println(a...)
// }

const (
	max_captures = 32
	max_depth = 200
)

var (
	errMalformedEsc = fmt.Errorf("malformed pattern (ends with '%c')", l_esc)
	errMalformedBracket = errors.New("malformed pattern (missing ']')")
	errTooComplex = errors.New("pattern too complex")
)

// enter counts a nested match, which bounds the recursion. Every successful call is paired with a leave.
func (caps *captures) enter() error {
	if caps.depth == max_depth {
		return errTooComplex
	}

	caps.depth++

	return nil
}

func (caps *captures) leave() {
	caps.depth--
}

func captureToClose(caps *captures) (int, error) {
	for level := caps.level - 1; level >= 0; level-- {
		// fmt.Println(" cap level", level, caps.captures, caps.captures[level])
		if caps.captures[level].len == cap_unfinished {
			return level, nil
		}
	}

	return 0, errors.New("invalid pattern capture")
}

func checkCapture(l int, caps *captures) (int, error) {
	l -= '1'

	if l < 0 || l >= caps.level || caps.captures[l].len == cap_unfinished {
		return 0, fmt.Errorf("invalid capture index %%%d", l+1)
	}

	return l, nil
}

func classend(p string, pi int) (int, error) {
	// dlog("CLASSEND", p, pi, string(p[pi]))

	// depth++
	// defer func() { depth-- }()
	switch p[pi] {
	case l_esc:
		pi++

		if pi == len(p) {
			return 0, errMalformedEsc
		}
	case '[':
		pi++

		if pi < len(p) && p[pi] == '^' {
			pi++
		}

		for {
			// look for a ']'
			if pi+1 >= len(p) {
				return 0, errMalformedBracket
			}

			if p[pi] == l_esc {
				pi++ // skip escapes (eg. '%]')
			}

			pi++

			if pi < len(p) && p[pi] == ']' {
				break
			}
		}
	}

	return pi + 1, nil
}

// literalItem returns the byte a pattern item matches verbatim, and whether the item is a plain literal rather than '.', an escape, or a bracket class.
func literalItem(p string, pi int) (byte, bool) {
	c := p[pi]

	return c, c != '.' && c != l_esc && c != '['
}

func matchCapture(s string, si, l int, caps *captures) (i int, err error) {
	if l, err = checkCapture(l, caps); err != nil {
		return
	}

	// fmt.Println("matching catching", s, si, l)
	c := caps.captures[l]

	if c.len == cap_position || !strings.HasPrefix(s[si:], s[c.init:][:c.len]) {
		return -1, nil
	}

	return si + c.len, nil
}

func matchbalance(s, p string, si, pi int) (int, error) {
	if pi >= len(p)-1 {
		return 0, errors.New("malformed pattern (missing arguments to '%b')")
	}

	b := p[pi]
	if si >= len(s) || s[si] != b {
		return -1, nil
	}

	for e, cont := p[pi+1], 1; ; {
		si++

		if si >= len(s) {
			break
		}

		switch s[si] {
		case e:
			if cont == 1 {
				return si + 1, nil
			}

			cont--
		case b:
			cont++
		}
	}

	return -1, nil // string ends out of balance
}

func matchclass(c, cl byte) (res bool) {
	switch tolower(cl) {
	case 'a':
		res = isalpha(c)
	case 'c':
		res = iscntrl(c)
	case 'd':
		res = isdigit(c)
	case 'g':
		res = isgraph(c)
	case 'l':
		res = islower(c)
	case 'p':
		res = ispunct(c)
	case 's':
		res = isspace(c)
	case 'u':
		res = isupper(c)
	case 'w':
		res = isalnum(c)
	case 'x':
		res = isxdigit(c)
	case 'z': // deprecated option
		res = c == 0
	default:
		return cl == c
	}

	return res == islower(cl)
}

func matchbracketclass(c byte, p string, pi, eci int) (sig bool) {
	// fmt.Println("MBC", p[pi:eci], pi, eci)
	sig = true // nock mont 3
	pi++ // skip the '['

	if p[pi] == '^' {
		sig = false
		pi++
	}

	for ; pi < eci; pi++ {
		// fmt.Printf("  %d %c, %d\n", c, p[pi], pi)
		if p[pi] == l_esc {
			// fmt.Println("it's a %")
			pi++

			if matchclass(c, p[pi]) {
				// fmt.Println("MATCHEDClass")
				return
			}
		} else if p[pi+1] == '-' && pi+2 < eci {
			if p[pi] <= c && c <= p[pi+2] {
				return
			}

			pi += 2
		} else if p[pi] == c {
			return
		}
	}

	return !sig
}

func pushCapture(caps *captures, s string, start, end, i int) (Val, error) {
	// fmt.Println("    push", start, end, i, caps)
	if i >= caps.level {
		if i != 0 {
			return NilVal, errors.New("invalid capture index")
		}

		if start == -1 {
			// caps.level == 0, too
			// fmt.Println("    adding whole match")
			return Str(s), nil // add whole string
		}

		return Str(s[start:end]), nil // add whole match
	}

	c := caps.captures[i]
	l, i := c.len, c.init

	if l == cap_unfinished {
		return NilVal, errors.New("unfinished capture")
	}

	if l == cap_position {
		// fmt.Println("    adding cap position")
		return Num(float64(i + 1)), nil
	}

	// fmt.Println("    adding normal")
	return Str(s[i:][:l]), nil
}

func pushCaptures(caps *captures, s string, start, end int, find bool) (r []Val, err error) {
	// fmt.Println("  PUSHING CAPS", start, end, caps)
	nlevels := caps.level
	if nlevels == 0 { // hmm
		if find {
			// fmt.Println("  no nlevels")
			return
		}

		nlevels = 1
	}

	// fmt.Println("  nlevels", nlevels)
	r = make([]Val, nlevels)

	for i := range nlevels {
		if r[i], err = pushCapture(caps, s, start, end, i); err != nil {
			return
		}
		// fmt.Println("  captured", r[i])
	}

	// fmt.Println("  PUSHED", r)
	return
}

func singlematch(s, p string, si, pi, epi int) bool {
	// dlog("SINGLEMATCH", s, p, si, pi, epi)
	if si >= len(s) {
		return false
	}

	c := s[si]

	switch p[pi] {
	case '.': // matches any char
		return true
	case l_esc:
		// dlog("  match class", string(c), p[pi+1], m)
		return matchclass(c, p[pi+1])
	case '[':
		return matchbracketclass(c, p, pi, epi-1)
	}

	return p[pi] == c
}

func maxExpand(s, p string, si, pi, epi int, caps *captures) (res int, err error) {
	if err = caps.enter(); err != nil {
		return
	}

	defer caps.leave()

	var i int // counts maximum expand for item

	if c, lit := literalItem(p, pi); lit {
		// plain literal item: count the run of matching bytes directly, which avoids a singlematch call per byte
		for si+i < len(s) && s[si+i] == c {
			i++
		}
	} else {
		for singlematch(s, p, si+i, pi, epi) {
			i++
		}
	}

	// keeps trying to match with the maximum repetitions
	// dlog("xpanding", si, i)
	for i >= 0 {
		// dlog("reduced", si, i)
		if res, err = matchItems(s, p, si+i, epi+1, caps); err != nil || res != -1 {
			return
		}

		i-- // else didn't match; reduce 1 repetition to try again
	}

	// dlog("xpandfailed")
	return -1, nil
}

func minExpand(s, p string, si, pi, epi int, caps *captures) (res int, err error) {
	if err = caps.enter(); err != nil {
		return
	}

	defer caps.leave()

	c, lit := literalItem(p, pi)

	for ; ; si++ {
		if res, err = matchItems(s, p, si, epi+1, caps); err != nil || res != -1 {
			return
		}

		if lit {
			if si >= len(s) || s[si] != c {
				return -1, nil
			}
		} else if !singlematch(s, p, si, pi, epi) {
			return -1, nil
		}
		// try with one more repetition
	}
}

func startCapture(s, p string, si, pi, what int, caps *captures) (si2 int, err error) {
	level := caps.level
	if level >= max_captures {
		return 0, errors.New("too many captures")
	}

	for len(caps.captures) <= level {
		caps.captures = append(caps.captures, capture{})
	}

	caps.captures[level].init = si
	caps.captures[level].len = what
	caps.level++

	if si, err = matchPos(s, p, si, pi, caps); err != nil {
		return 0, err
	}

	if si == -1 { // match failed?
		caps.level-- // undo capture
	}

	return si, nil
}

func endCapture(s, p string, si, pi int, caps *captures) (si2 int, err error) {
	l, err := captureToClose(caps)
	if err != nil {
		return 0, err
	}

	// fmt.Println("endcapture", l, caps.captures, caps.captures[l])
	caps.captures[l].len = si - caps.captures[l].init // close capture

	if si, err = matchPos(s, p, si, pi, caps); err != nil {
		return 0, err
	}

	if si == -1 { // match failed?
		// fmt.Println("undo capture")
		caps.captures[l].len = cap_unfinished // undo capture
	}

	// fmt.Println("endcapture done", si, caps.captures)
	return si, nil
}

func optSuffix(s, p string, si, pi, epi int, caps *captures) (cont bool, si2, pi2 int, err error) {
	switch p[epi] {
	case '?': // optional
		// dlog("optional", s[si+1:], p[epi+1:])
		if si2, err = matchPos(s, p, si+1, epi+1, caps); err != nil {
			return
		}

		if si2 == -1 {
			// dlog("pi is", pi, epi+1)
			return true, si, epi, nil
		}

		// dlog("optional done", si, si2)
		si = si2
	case '+': // 1 or more repetitions
		si++ // 1 match already done
		fallthrough // go through
	case '*': // 0 or more repetitions
		if si, err = maxExpand(s, p, si, pi, epi, caps); err != nil {
			return
		}
	case '-': // 0 or more repetitions (minimum)
		if si, err = minExpand(s, p, si, pi, epi, caps); err != nil {
			return
		}
	default: // no suffix
		// dlog("no suffix")
		return true, si + 1, epi - 1, nil
	}

	return false, si, pi, nil
}

func defaultCase(s, p string, si, pi int, caps *captures) (cont bool, si2, pi2 int, err error) {
	// dlog("default", s, "[", si, pi, "]")

	// Only pattern classes reach here; matchPos handles literal and '.' items, and '$' as a literal, inline.
	epi, err := classend(p, pi) // points to optional suffix
	if err != nil {
		return
	}

	if !singlematch(s, p, si, pi, epi) {
		// does not match at least once?
		// dlog("  nomatch", epi)
		if epi < len(p) && (p[epi] == '*' || p[epi] == '?' || p[epi] == '-') {
			// accept empty?
			// dlog("  accept empty")
			// dlog("  pi is", pi, epi, string(p[epi]))
			return true, si, epi, nil // get out of default free card
		}

		// '+' or no suffix
		// dlog("  '+' or no suffix")
		return false, -1, pi, nil // fail
	}

	if epi >= len(p) {
		// matched once
		// dlog("matched once")
		// dlog("after end")
		return true, si + 1, epi - 1, nil
	}

	// handle optional suffix
	return optSuffix(s, p, si, pi, epi, caps)
}

func matchItems(s, p string, si, pi int, caps *captures) (si2 int, err error) {
	// dlog("MATCHPOS", s, p, si, pis)

	// depth++
	// defer func() { depth-- }()
	for ; pi < len(p); pi++ {
		// dlog("ITER", pi, string(p[pi]), s[si:])
		switch p[pi] {
		case '(': // start capture
			what := cap_unfinished

			if pi+1 < len(p) && p[pi+1] == ')' { // position capture?
				// dlog("POSITION CAPTURE")
				what = cap_position
			}

			// dlog("start", what, pi, pi-what)
			return startCapture(s, p, si, pi-what, what, caps)
		case ')': // end capture
			// dlog("end", s, p, si, pi, caps.captures)
			return endCapture(s, p, si, pi+1, caps)
		case l_esc: // escaped sequences not in the format class[*+?-]?
			if pi+1 == len(p) {
				return 0, errMalformedEsc
			}

			switch p[pi+1] {
			case 'b': // balanced string?
				if si, err = matchbalance(s, p, si, pi+2); err != nil {
					return 0, err
				}

				if si != -1 {
					pi += 3 // 1 less beacuse increment
					// dlog("matched balanced", pi < len(p))
					continue
				} // else fail (s == -1)

				return si, nil
			case 'f': // frontier?
				// dlog("the final frontier", si)
				pi += 2

				if pi == len(p) || p[pi] != '[' {
					return 0, errors.New("missing '[' after '%f' in pattern")
				}

				ep, err := classend(p, pi) // points to what is next
				if err != nil {
					return 0, err
				}

				// dlog(" P", pi)
				// dlog("EP", ep)

				// dlog("do it equal", si)
				var previous byte // \0

				if si != 0 {
					previous = s[si-1]
				}

				// dlog("previous", previous, fmt.Sprint(previous))

				// the frontier thing
				// dlog("m1", m1)
				if !matchbracketclass(previous, p, pi, ep-1) {
					var sc byte

					if si != len(s) {
						sc = s[si]
					}

					// dlog("m2", m2)
					if matchbracketclass(sc, p, pi, ep-1) {
						// dlog("  FRONTiER MATCHED")
						pi = ep - 1
						continue
					}
				}

				// dlog("  frontIer failed")
				return -1, nil // match failed
			case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9': // capture results (%0-%9)?
				if si, err = matchCapture(s, si, int(p[pi+1]), caps); err != nil {
					return
				}

				if si != -1 {
					// dlog("matched catched")
					pi++
					continue
				}

				return si, nil
			}

			// go to default (escaped character)
			fallthrough
		default:
			// Inline defaultCase's literal/'.' fast path so the common item does not pay a call for it; class items still hand off to defaultCase.
			c := p[pi]
			if c == '$' && pi+1 == len(p) { // end-of-string anchor
				if si != len(s) {
					// dlog("not end of string", len(s)-si)
					return -1, nil
				}

				continue
			}

			if c != l_esc && c != '[' {
				epi := pi + 1

				if si < len(s) && (c == '.' || s[si] == c) {
					if epi >= len(p) {
						si++
						pi = epi - 1

						continue
					}

					// Also inline optSuffix's '?' case, which is what a per-position optional costs.
					if p[epi] == '?' {
						ns, e := matchPos(s, p, si+1, epi+1, caps)
						if e != nil {
							return 0, e
						}

						if ns != -1 {
							return ns, nil
						}

						pi = epi

						continue
					}

					var cont bool
					if cont, si, pi, err = optSuffix(s, p, si, pi, epi, caps); !cont {
						return si, err
					}

					continue
				}

				if epi < len(p) && (p[epi] == '*' || p[epi] == '?' || p[epi] == '-') {
					pi = epi
					continue
				}

				return -1, nil
			}

			// go to default; do not pass go, do not collect £200
			var cont bool
			if cont, si, pi, err = defaultCase(s, p, si, pi, caps); !cont {
				return si, err
			}
		}
	}

	// dlog("MATCHPOS DONE", si, pis)
	return si, nil
}

// matchPos matches the pattern from pi against the string from si, returning the end of the match or -1 if there is none.
func matchPos(s, p string, si, pi int, caps *captures) (si2 int, err error) {
	if err = caps.enter(); err != nil {
		return
	}

	si2, err = matchItems(s, p, si, pi, caps)
	caps.leave()

	return
}

// match finds the first match of the pattern starting at init or after.
func match(s, p string, init int, caps *captures) (start, end int, err error) {
	// dlog("MATCH", s, p, len(s), len(p))
	m, pis := init, 1

	if len(p) > 0 && p[0] != '^' {
		m, pis = len(s), 0
	}

	for start = init; start <= m; start++ {
		// reprep state
		caps.level = 0

		// depth++
		if end, err = matchPos(s, p, start, pis, caps); err != nil || end != -1 {
			return
		}
		// depth--
		// dlog("MATCH DONE", start, end)
	}

	return -1, -1, nil
}

func stringFindAux(s, p string, i int, plain, find bool) (r []Val, err error) {
	init := max(1, string_posrelat(i, len(s))) - 1

	if init > len(s) { // start after string's end?
		return []Val{NilVal}, nil // cannot find anything
	}

	// explicit request or no special characters?
	if find && (plain || !strings.ContainsAny(p, specials)) {
		// do a plain search, good-style
		pos := strings.Index(s[init:], p)
		if pos == -1 {
			return []Val{NilVal}, nil // one nil
		}

		return []Val{Num(float64(init + pos + 1)), Num(float64(init + pos + len(p)))}, nil
	}

	// pattern matching
	caps := &captures{}

	start, end, err := match(s, p, init, caps)
	if err != nil {
		return
	}

	if start == -1 {
		return []Val{NilVal}, nil // not found
	}

	// fmt.Println("DONE!", caps)
	if r, err = pushCaptures(caps, s, start, end, find); err != nil || !find {
		return
	}

	// fmt.Println("pushed", rs)
	return append([]Val{Num(float64(start + 1)), Num(float64(end))}, r...), nil
}
