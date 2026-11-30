package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Heliodex/coputer/ast/lex"
)

type (
	ArgsValidator func(lex.Location, []AstExpr) []ParseError

	AttributeEntry struct {
		Type string
		ArgsValidator ArgsValidator
	}

	BinaryOp uint8
	CstQuotes uint8
	NumberParseResult uint8
	QuoteStyle uint8
	UnaryOp uint8

	parseTableIndexerResult struct {
		node AstTableIndexer
		indexerOpenPosition, indexerClosePosition, colonPosition lex.Position
	}
)

const (
	// These globals aren't that great to have around for now, though they'll stick here until compliance with the reference implementation is ensured.

	// Parser Settings

	LuauExplicitTypeInstantiationSyntax = true
	DesugaredArrayTypeReferenceIsEmpty = true
	// LuauCstStatDoWithStatsStart         = true

	TypeLengthLimit = 1000
	RecursionLimit = 1000
	ErrorLimit = 100
)

const (
	QuoteStyle_QuotedSimple QuoteStyle = iota
	QuoteStyle_QuotedSingle
	QuoteStyle_QuotedRaw
	QuoteStyle_Unquoted
)

const (
	CstQuotes_Single CstQuotes = iota
	CstQuotes_Double
	CstQuotes_Raw
	CstQuotes_Interp
)

const (
	UnaryOp_Not UnaryOp = iota
	UnaryOp_Minus
	UnaryOp_Len
)

const (
	BinaryOp_Add BinaryOp = iota
	BinaryOp_Sub
	BinaryOp_Mul
	BinaryOp_Div
	BinaryOp_FloorDiv
	BinaryOp_Mod
	BinaryOp_Pow
	BinaryOp_Concat
	BinaryOp_CompareNe
	BinaryOp_CompareEq
	BinaryOp_CompareLt
	BinaryOp_CompareLe
	BinaryOp_CompareGt
	BinaryOp_CompareGe
	BinaryOp_And
	BinaryOp_Or
)

const (
	// Parser Constants

	nameError = "%error-id%"
	nameNil = "nil"
	nameNumber = "number"
	nameSelf = "self"
)

const (
	NumberParseResult_Ok NumberParseResult = iota
	NumberParseResult_Malformed
	NumberParseResult_Imprecise
	NumberParseResult_BinOverflow
	NumberParseResult_HexOverflow
	NumberParseResult_IntOverflow
)

var (
	Alpha = map[int]bool{}
	BinaryOpLookup = map[lex.LexemeType]BinaryOp{
		43: BinaryOp_Add,
		45: BinaryOp_Sub,
		42: BinaryOp_Mul,
		47: BinaryOp_Div,
		lex.FloorDiv: BinaryOp_FloorDiv,
		37: BinaryOp_Mod,
		94: BinaryOp_Pow,
		lex.Dot2: BinaryOp_Concat,
		lex.NotEqual: BinaryOp_CompareNe,
		lex.Equal: BinaryOp_CompareEq,
		60: BinaryOp_CompareLt,
		lex.LessEqual: BinaryOp_CompareLe,
		62: BinaryOp_CompareGt,
		lex.GreaterEqual: BinaryOp_CompareGe,
		lex.ReservedAnd: BinaryOp_And,
		lex.ReservedOr: BinaryOp_Or,
	}
	BinaryPriority = map[BinaryOp][2]int{
		BinaryOp_Add: {6, 6},
		BinaryOp_Sub: {6, 6},
		BinaryOp_Mul: {7, 7},
		BinaryOp_Div: {7, 7},
		BinaryOp_FloorDiv: {7, 7},
		BinaryOp_Mod: {7, 7},
		BinaryOp_Pow: {10, 9},
		BinaryOp_Concat: {5, 4},
		BinaryOp_CompareNe: {3, 3},
		BinaryOp_CompareEq: {3, 3},
		BinaryOp_CompareLt: {3, 3},
		BinaryOp_CompareLe: {3, 3},
		BinaryOp_CompareGt: {3, 3},
		BinaryOp_CompareGe: {3, 3},
		BinaryOp_And: {2, 2},
		BinaryOp_Or: {1, 1},
	}
	BlockFollow = map[lex.LexemeType]bool{
		lex.ReservedElseif: true,
		lex.ReservedUntil: true,
		lex.ReservedElse: true,
		lex.ReservedEnd: true,
		lex.Eof: true,
	}
	CompoundLookup = map[lex.LexemeType]BinaryOp{
		lex.FloorDivAssign: BinaryOp_FloorDiv,
		lex.ConcatAssign: BinaryOp_Concat,
		lex.ModAssign: BinaryOp_Mod,
		lex.PowAssign: BinaryOp_Pow,
		lex.AddAssign: BinaryOp_Add,
		lex.SubAssign: BinaryOp_Sub,
		lex.MulAssign: BinaryOp_Mul,
		lex.DivAssign: BinaryOp_Div,
	}
	Digits = map[int]bool{}

	// Lookups for Lexer

	HexDigits = map[int]bool{}
	HexVal = map[int]int{}
	UnaryOpLookup = map[lex.LexemeType]UnaryOp{lex.ReservedNot: UnaryOp_Not, 45: UnaryOp_Minus, 35: UnaryOp_Len}
	kAttributeEntries = map[string]AttributeEntry{
		"checked": {
			Type: "Checked",
		},
		"deprecated": {
			Type: "Deprecated",
			ArgsValidator: deprecatedArgsValidator,
		},
		"native": {
			Type: "Native",
		},
	}
	pone = 1

	// pzero and pone are immutable sentinel values returned by tableSeparator.
	pzero int

	// unaryOpNot is an immutable sentinel value returned by checkUnaryConfusables.
	unaryOpNot = UnaryOp_Not
)

func (b BinaryOp) String() string {
	switch b {
	case BinaryOp_Add:
		return "Add"
	case BinaryOp_Sub:
		return "Sub"
	case BinaryOp_Mul:
		return "Mul"
	case BinaryOp_Div:
		return "Div"
	case BinaryOp_FloorDiv:
		return "FloorDiv"
	case BinaryOp_Mod:
		return "Mod"
	case BinaryOp_Pow:
		return "Pow"
	case BinaryOp_Concat:
		return "Concat"
	case BinaryOp_CompareNe:
		return "CompareNe"
	case BinaryOp_CompareEq:
		return "CompareEq"
	case BinaryOp_CompareLt:
		return "CompareLt"
	case BinaryOp_CompareLe:
		return "CompareLe"
	case BinaryOp_CompareGt:
		return "CompareGt"
	case BinaryOp_CompareGe:
		return "CompareGe"
	case BinaryOp_And:
		return "And"
	case BinaryOp_Or:
		return "Or"
	}

	return "<unknown>"
}

// var ConstantLiteral = map[string]bool{
// 	"ExprConstantNil":    true,
// 	"ExprConstantBool":   true,
// 	"ExprConstantNumber": true,
// 	"ExprConstantString": true,
// }

func ConstantLiteral(expr AstExpr) bool {
	switch expr.(type) {
	case AstExprConstantBool, AstExprConstantInteger, AstExprConstantNil, AstExprConstantNumber, AstExprConstantString:
		return true
	}

	return false
}

func (c CstQuotes) String() string {
	switch c {
	case CstQuotes_Single:
		return "Single"
	case CstQuotes_Double:
		return "Double"
	case CstQuotes_Raw:
		return "Raw"
	case CstQuotes_Interp:
		return "Interp"
	}

	return "<unknown>"
}

func ExprLValues(expr AstExpr) bool {
	switch e := expr.(type) {
	case AstExprLocal:
		// Constant locals may not be reassigned
		return !e.Local.IsConst
	case AstExprGlobal, AstExprIndexExpr, AstExprIndexName:
		return true
	}

	return false
}

// attachBlockComments moves the comments contained in block out of the pending list and onto the block. Nested blocks are finalized before their parents, so every comment ends up attached to the deepest block that contains it.
func (p *Parser) attachBlockComments(block *AstStatBlock) {
	if len(p.pendingComments) == 0 {
		return
	}

	loc := block.GetLocation()
	remaining := p.pendingComments[:0]

	for _, comment := range p.pendingComments {
		if loc.Contains(comment.Location) {
			block.Comments = append(block.Comments, comment)
		} else {
			remaining = append(remaining, comment)
		}
	}

	p.pendingComments = remaining
}

// attachTableComments moves the comments contained in table out of the pending list and onto the table. Nested tables are finalized before their parents, so every comment ends up attached to the deepest table that contains it.
func (p *Parser) attachTableComments(table *AstExprTable) {
	if len(p.pendingComments) == 0 {
		return
	}

	loc := table.GetLocation()
	remaining := p.pendingComments[:0]

	for _, comment := range p.pendingComments {
		if loc.Contains(comment.Location) {
			table.Comments = append(table.Comments, comment)
		} else {
			remaining = append(remaining, comment)
		}
	}

	p.pendingComments = remaining
}

// attachTypeTableComments moves the comments contained in table out of the pending list and onto the table. Nested tables are finalized before their parents, so every comment ends up attached to the deepest table that contains it.
func (p *Parser) attachTypeTableComments(table *AstTypeTable) {
	if len(p.pendingComments) == 0 {
		return
	}

	loc := table.GetLocation()
	remaining := p.pendingComments[:0]

	for _, comment := range p.pendingComments {
		if loc.Contains(comment.Location) {
			table.Comments = append(table.Comments, comment)
		} else {
			remaining = append(remaining, comment)
		}
	}

	p.pendingComments = remaining
}

func (p *Parser) extractStringDetails() (style CstQuotes, depth int) {
	switch p.token_type {
	case lex.InterpStringSimple:
		style = CstQuotes_Interp
	case lex.RawString:
		style = CstQuotes_Raw

		if p.token_aux != nil {
			depth = *p.token_aux
		}
	case lex.QuotedString:
		if p.token_aux != nil && *p.token_aux == 1 {
			style = CstQuotes_Single
			break
		}

		style = CstQuotes_Double
	}

	return
}

// var Spaces = map[int]bool{
// 	9:  true, // \t
// 	10: true, // \n
// 	11: true, // \v
// 	12: true, // \f
// 	13: true, // \r
// 	32: true, // space
// }

// var Escapes = map[int]int{
// 	97:  7,
// 	98:  8,
// 	102: 12,
// 	110: 10,
// 	114: 13,
// 	116: 9,
// 	118: 11,
// }

func init() {
	for i := 48; i <= 57; i++ {
		HexDigits[i] = true
		Digits[i] = true
	}

	for i := 65; i <= 90; i++ {
		if i <= 70 {
			HexDigits[i] = true
		}

		Alpha[i] = true
	}

	for i := 97; i <= 122; i++ {
		if i <= 102 {
			HexDigits[i] = true
		}

		Alpha[i] = true
	}

	for i := 48; i <= 57; i++ {
		HexVal[i] = i - 48
	}

	for i := 65; i <= 70; i++ {
		HexVal[i] = i - 55
	}

	for i := 97; i <= 102; i++ {
		HexVal[i] = i - 87
	}
}

// All mutable parser state lives on *Parser (see parser.go); the remaining
// package-level vars below are immutable lookup tables and limits.

// All unlocalized Parser functions

// there would be 52 declarations here if Go supported forward declarations
// honestly they're still better than function hoisting

// Parser Interface

func (p *Parser) fillNext() {
	for {
		next := p.lexer.Next0()

		// fmt.Println("lexed next type", lex.Lexeme{Type: next.Type}.String())
		p.next_type = next.Type
		p.next_location = next.Location
		p.next_codepoint = next.Codepoint
		nstr := string(next.Data)
		p.next_string = &nstr
		p.next_aux = next.Aux

		if next.Type == lex.Comment || next.Type == lex.BlockComment || next.Type == lex.BrokenComment {
			// comments are always collected: they're attached to the blocks
			// they appear in so that Source() can reproduce them
			comment := Comment{
				Type: next.Type,
				Content: nstr,
				NodeLoc: &NodeLoc{next.Location},
			}
			p.commentLocations = append(p.commentLocations, comment)
			p.pendingComments = append(p.pendingComments, comment)

			if next.Type == lex.Comment && p.next_string != nil && len(*p.next_string) > 0 && (*p.next_string)[0] == '!' {
				p.hotcomments = append(p.hotcomments, HotComment{
					Header: p.hotcommentHeader,
					Content: *p.next_string,
					Location: next.Location,
				})
			}

			if next.Type == lex.BrokenComment {
				return
			}

			continue
		}

		break
	}
	// fmt.Println("filled next with type", lex.Lexeme{Type: next_type}.String())
}

func (p *Parser) get_lexeme() lex.Lexeme {
	return lex.Lexeme{
		Type: p.token_type,
		Location: p.token_location,
	}
}

func (p *Parser) getprev() lex.Location {
	return p.prev_location
}

func (p *Parser) nextLexeme() {
	// Save previous current to prev
	p.prev_location = p.token_location

	// Move NEXT to CURRENT
	p.token_type = p.next_type
	// fmt.Println("set token_type to", lex.Lexeme{Type: token_type}.String())
	p.token_location = p.next_location
	// if next_string != nil {
	p.token_string = p.next_string
	// }
	// fmt.Println("set token_string to", *token_string)
	p.token_aux = p.next_aux
	p.token_codepoint = p.next_codepoint

	// Refill NEXT
	p.fillNext()
}

// parseCharArray parses string token and returns unescaped bytes, or nil on error
func (p *Parser) parseCharArray() *string {
	// fmt.Println("Parsing char array token type", lex.Lexeme{Type: t}.String())
	var data string

	t := p.token_type

	if p.token_string != nil {
		data = *p.token_string
	}

	// fmt.Println("Parsing char array data", data)
	var result string

	if t == lex.QuotedString || t == lex.InterpStringSimple {
		ok, fixed := p.lexer.FixupQuotedString([]byte(data))
		if !ok {
			// fmt.Println("Failed to fixup quoted string")
			p.nextLexeme()
			return nil
		}

		result = string(fixed)
	} else {
		result = string(p.lexer.FixupMultilineString([]byte(data)))
	}

	p.nextLexeme()

	return &result
}

func (p *Parser) pushLocal(binding Binding) *AstLocal {
	name := binding.Name.Value
	shadow := p.localMap[name]
	local := &AstLocal{
		Name: name,
		NodeLoc: binding.NodeLoc,
		Shadow: shadow,
		FunctionDepth: len(p.functionStack) - 1,
		LoopDepth: p.functionStack[len(p.functionStack)-1].LoopDepth,
		Annotation: binding.Annotation,
		IsConst: binding.IsConst,
	}
	p.localMap[name] = local
	p.localStack = append(p.localStack, local)

	return local
}

// prepareFunctionArguments sets up self and regular args as locals
func (p *Parser) prepareFunctionArguments(start lex.Location, hasself bool, args []Binding) (selfLocal *AstLocal, vars []*AstLocal) {
	if hasself {
		selfLocal = p.pushLocal(Binding{
			NodeLoc: &NodeLoc{start},
			Name: lex.AstName{
				Value: nameSelf,
			},
		})
	}

	for _, arg := range args {
		vars = append(vars, p.pushLocal(arg))
	}

	return
}

// Error reports

func (p *Parser) report(loc lex.Location, msg string) {
	if len(p.parseErrors) > 0 && p.parseErrors[len(p.parseErrors)-1].Location == loc {
		return
	}

	p.parseErrors = append(p.parseErrors, ParseError{
		Location: loc,
		Message: msg,
	})

	if ErrorLimit == 1 {
		panic(msg)
	}

	if len(p.parseErrors) >= ErrorLimit {
		panic(fmt.Sprintf("Reached error limit (%d)", ErrorLimit))
	}
}

// checkBinaryConfusables checks for `&&', `||', `!=' confusables
func (p *Parser) checkBinaryConfusables(limit int) *BinaryOp {
	curr := p.get_lexeme()
	if curr.Type != '&' && curr.Type != '|' && curr.Type != '!' {
		return nil
	}

	if start := curr.Location; curr.Type == '&' && p.next_type == '&' && curr.Location.End.Column == p.next_location.End.Column && BinaryPriority[BinaryOp_And][0] > limit {
		p.nextLexeme()
		p.report(lex.Location{
			Begin: start.Begin,
			End: p.next_location.End,
		}, "Unexpected '&&'; did you mean 'and'?")

		op := BinaryOp_And

		return &op
	} else if curr.Type == '|' && p.next_type == '|' && curr.Location.End.Column == p.next_location.End.Column && BinaryPriority[BinaryOp_Or][0] > limit {
		p.nextLexeme()
		p.report(lex.Location{
			Begin: start.Begin,
			End: p.next_location.End,
		}, "Unexpected '||'; did you mean 'or'?")

		op := BinaryOp_Or

		return &op
	} else if curr.Type == '!' && p.next_type == '=' && curr.Location.End.Column == p.next_location.End.Column && BinaryPriority[BinaryOp_CompareNe][0] > limit {
		p.nextLexeme()
		p.report(lex.Location{
			Begin: start.Begin,
			End: p.next_location.End,
		}, "Unexpected '!='; did you mean '~='?")

		op := BinaryOp_CompareNe

		return &op
	}

	return nil
}

func (p *Parser) reportExprError(location lex.Location, exprs []AstExpr, msg string) *AstExprError {
	p.report(location, msg)

	return &AstExprError{
		NodeLoc: &NodeLoc{location},
		Expressions: exprs,
		MessageIndex: len(p.parseErrors) - 1,
	}
}

// reportLValueError reports an error for an expression that cannot be assigned to, distinguishing constant locals from other non-lvalue expressions.
func (p *Parser) reportLValueError(expr AstExpr) *AstExprError {
	if e, ok := expr.(AstExprLocal); ok && e.Local.IsConst {
		return p.reportExprError(expr.GetLocation(), []AstExpr{expr}, fmt.Sprintf("Variable '%s' is constant and may not be reassigned", e.Local.Name))
	}

	return p.reportExprError(expr.GetLocation(), []AstExpr{expr}, "Assigned expression must be a variable or a field")
}

// Ast reports

func (p *Parser) reportStatError(location lex.Location, exprs []AstExpr, stats []AstStat, msg string) *AstStatError {
	p.report(location, msg)

	return &AstStatError{
		NodeLoc: &NodeLoc{location},
		Expressions: exprs,
		Statements: stats,
		MessageIndex: len(p.parseErrors) - 1,
	}
}

// continue
func (p *Parser) parseContinue(start lex.Location) AstStatContinueOrError {
	if p.functionStack[len(p.functionStack)-1].LoopDepth == 0 {
		return p.reportStatError(start, nil, []AstStat{
			&AstStatBreak{
				NodeLoc: &NodeLoc{start},
			},
		}, "continue statement must be inside a loop")
	}

	// note: the token is already parsed for us!
	return &AstStatContinue{
		NodeLoc: &NodeLoc{start},
	}
}

func (p *Parser) reportTypeError(location lex.Location, types []AstType, msg string) *AstTypeError {
	p.report(location, msg)

	return &AstTypeError{
		NodeLoc: &NodeLoc{location},
		Types: types,
		MessageIndex: len(p.parseErrors) - 1,
	}
}

// Locals helpers

func (p *Parser) restoreLocals(offset int) {
	for i := len(p.localStack) - 1; i >= offset; i-- {
		l := p.localStack[i]
		// l better not be nil bruh
		p.localMap[l.Name] = l.Shadow
	}

	// setting to nil wouldn't change the array length, which I assume we're relying on somewhere...
	p.localStack = p.localStack[:offset]
}

func (p *Parser) shouldParseTypePack() bool {
	t := p.token_type
	if t == lex.Dot3 {
		return true
	}

	if t == lex.Name && p.next_type == lex.Dot3 {
		return true
	}

	return false
}

// Parser Commons

func (p *Parser) snapshot() lex.Location {
	return p.token_location
}

func (p *Parser) checkUnaryConfusables() *UnaryOp {
	// early-out: need to check if this is a possible confusable quickly
	if p.token_type != '!' {
		return nil
	}

	p.report(p.snapshot(), "Unexpected '!'; did you mean 'not'?")

	return &unaryOpNot
}

func (p *Parser) incrementRecursionCounter(context string) {
	p.recursionCounter++

	if p.recursionCounter > RecursionLimit {
		msg := fmt.Sprintf("Exceeded allowed recursion depth; simplify your %s to make the code compile", context)

		p.report(p.snapshot(), msg) // lol y
		panic(msg)
	}
}

// break
func (p *Parser) parseBreak() AstStatBreakOrError {
	start := p.snapshot()

	p.nextLexeme()

	if p.functionStack[len(p.functionStack)-1].LoopDepth == 0 {
		return p.reportStatError(start, nil, []AstStat{
			&AstStatContinue{
				NodeLoc: &NodeLoc{start},
			},
		}, "break statement must be inside a loop")
	}

	return &AstStatBreak{
		NodeLoc: &NodeLoc{start},
	}
}

// parseNumber parses a number literal expression
func (p *Parser) parseNumber() AstExprConstantNumberOrError {
	start := p.snapshot()

	var data string

	if p.token_string != nil {
		data = *p.token_string
	}

	var sourceData string

	if p.storeCstData {
		sourceData = data
	}

	cleanData := strings.ReplaceAll(data, "_", "")

	// Integer literal with an `i` suffix, e.g. `1i` or `0xFFi`
	if strings.HasSuffix(cleanData, "i") {
		integerData := cleanData[:len(cleanData)-1]

		var (
			intValue int64
			intResult NumberParseResult
		)

		switch {
		case strings.HasPrefix(integerData, "0x") || strings.HasPrefix(integerData, "0X"):
			switch u, err := strconv.ParseUint(integerData[2:], 16, 64); {
			case err == nil:
				intValue = int64(u)
			case errors.Is(err, strconv.ErrRange):
				intResult = NumberParseResult_HexOverflow
			default:
				intResult = NumberParseResult_Malformed
			}
		case strings.HasPrefix(integerData, "0b") || strings.HasPrefix(integerData, "0B"):
			switch u, err := strconv.ParseUint(integerData[2:], 2, 64); {
			case err == nil:
				intValue = int64(u)
			case errors.Is(err, strconv.ErrRange):
				intResult = NumberParseResult_BinOverflow
			default:
				intResult = NumberParseResult_Malformed
			}
		default:
			switch v, err := strconv.ParseInt(integerData, 10, 64); {
			case err == nil:
				intValue = v
			case errors.Is(err, strconv.ErrRange):
				intResult = NumberParseResult_IntOverflow
			default:
				intResult = NumberParseResult_Malformed
			}
		}

		p.nextLexeme()

		if intResult == NumberParseResult_Malformed {
			return p.reportExprError(start, nil, "Malformed integer")
		}

		if intResult != NumberParseResult_Ok {
			return p.reportExprError(start, nil, "Integer overflow")
		}

		node := AstExprConstantInteger{
			NodeLoc: &NodeLoc{start},
			Value: intValue,
			ParseResult: intResult,
		}

		if p.storeCstData {
			p.cstNodes[cstKeyOf(node)] = CstExprConstantInteger{
				Value: sourceData,
			}
		}

		return node
	}

	var (
		value float64
		parseResult NumberParseResult
	)

	// Hexadecimal check (0x...)
	if strings.HasPrefix(cleanData, "0x") || strings.HasPrefix(cleanData, "0X") {
		// v, err := strconv.ParseUint(cleanData[2:], 16, 64)
		// if err != nil {
		// 	malformed = true
		// } else {
		// 	value = float64(v)
		// }
		content := cleanData[2:]
		significant := "0"

		// get all characters after the leading zeros
		for i, c := range content {
			if c != '0' {
				significant = content[i:]
				break
			}
		}

		if len(significant) > 16 {
			// the reference lexer saturates an overlong literal to the largest representable value rather than zeroing it
			parseResult = NumberParseResult_HexOverflow
			value = float64(^uint64(0))
		} else {
			v, err := strconv.ParseUint(content, 16, 64)
			if err != nil {
				parseResult = NumberParseResult_Malformed
				value = 0
			} else {
				value = float64(v)

				if v >= 9007199254740992 { // 2^53
					parseResult = NumberParseResult_Imprecise
				}
			}
		}
	} else if strings.HasPrefix(cleanData, "0b") || strings.HasPrefix(cleanData, "0B") {
		// v, err := strconv.ParseUint(cleanData[2:], 2, 64)
		// if err != nil {
		// 	malformed = true
		// } else {
		// 	value = float64(v)
		// }
		content := cleanData[2:]
		significant := "0"

		// get all characters after the leading zeros
		for i, c := range content {
			if c != '0' {
				significant = content[i:]
				break
			}
		}

		if len(significant) > 64 {
			// the reference lexer saturates an overlong literal to the largest representable value rather than zeroing it
			parseResult = NumberParseResult_BinOverflow
			value = float64(^uint64(0))
		} else {
			v, err := strconv.ParseUint(content, 2, 64)
			if err != nil {
				parseResult = NumberParseResult_Malformed
				value = 0
			} else {
				value = float64(v)

				if v >= 9007199254740992 { // 2^53
					parseResult = NumberParseResult_Imprecise
				}
			}
		}
	} else {
		v, err := strconv.ParseFloat(cleanData, 64)
		if err != nil && !errors.Is(err, strconv.ErrRange) { // wdc about value out of range
			parseResult = NumberParseResult_Malformed
			// fmt.Println("Marked number as malformed:", v, cleanData, err)
			value = 0
		} else {
			value = v

			if value >= 9007199254740992 {
				isAllDigits := true

				for _, c := range cleanData {
					if c < '0' || c > '9' {
						isAllDigits = false
						break
					}
				}

				if isAllDigits {
					if repr := fmt.Sprintf("%.0f", value); repr != cleanData {
						parseResult = NumberParseResult_Imprecise
					}
				}
			}
		}
	}

	p.nextLexeme()

	if parseResult == NumberParseResult_Malformed {
		return p.reportExprError(start, nil, "Malformed number")
	}

	node := AstExprConstantNumber{
		NodeLoc: &NodeLoc{start},
		Value: value,
	}

	if p.storeCstData {
		p.cstNodes[cstKeyOf(node)] = CstExprConstantNumber{
			Value: sourceData,
		}
	}

	return node
}

// parseString parses a string literal expression
func (p *Parser) parseString() AstExprConstantStringOrError {
	location := p.snapshot()
	quoteStyle := QuoteStyle_QuotedSimple

	switch p.token_type {
	case lex.InterpStringSimple:
		quoteStyle = QuoteStyle_QuotedSimple
	case lex.RawString:
		quoteStyle = QuoteStyle_QuotedRaw
	case lex.QuotedString:
		if p.token_aux != nil && *p.token_aux == 0 {
			quoteStyle = QuoteStyle_QuotedSingle
			break
		}

		quoteStyle = QuoteStyle_QuotedSimple
	}

	var (
		fullStyle CstQuotes
		blockDepth int
	)

	if p.storeCstData {
		fullStyle, blockDepth = p.extractStringDetails()
	}

	var originalString *string

	if p.storeCstData {
		originalString = p.token_string
	}

	if value := p.parseCharArray(); value != nil {
		node := AstExprConstantString{
			NodeLoc: &NodeLoc{location},
			Value: *value,
			QuoteStyle: quoteStyle,
		}

		if p.storeCstData {
			p.cstNodes[cstKeyOf(node)] = CstExprConstantString{
				SourceString: originalString,
				QuoteStyle: int(fullStyle),
				BlockDepth: blockDepth,
			}
		}

		return node
	}

	return p.reportExprError(location, nil, "String literal contains malformed escape sequence")
}

func (p *Parser) reportAmbiguousCallError() {
	p.report(p.snapshot(), "Ambiguous syntax: this looks like an argument list for a function call, but could also be a start of new statement; use ';' to separate statements")
}

func (p *Parser) tableSeparator() *int {
	switch p.token_type {
	case ',':
		return &pzero
	case ';':
		return &pone
	}

	return nil
}

func (p *Parser) validateAttribute(loc lex.Location, attributeName string, attributes Attrs, args []AstExpr) *string {
	// fmt.Println("Validating attribute", attributeName, "with args", args)
	// checks if the attribute name is valid
	entry, ok := kAttributeEntries[attributeName]

	var (
		type_ *string
		argsValidator ArgsValidator
	)

	if ok {
		type_ = &entry.Type
		argsValidator = entry.ArgsValidator
	} else {
		if len(attributeName) == 0 {
			p.report(loc, "Attribute name is missing")
		} else {
			p.report(loc, fmt.Sprintf("Invalid attribute '@%s'", attributeName))
		}
	}

	if type_ != nil {
		// check that attribute is not duplicated
		for _, attr := range attributes {
			if attr.Type == *type_ {
				p.report(loc, fmt.Sprintf("Duplicate attribute '@%s'", attributeName))
			}
		}

		if argsValidator != nil {
			errors := argsValidator(loc, args)

			for _, err := range errors {
				p.report(err.Location, err.Message) // dk about the formatting, guess i'll add a TODO
			}
		}
	}

	return type_
}

func (q QuoteStyle) String() string {
	switch q {
	case QuoteStyle_QuotedSimple:
		return "QuotedSimple"
	case QuoteStyle_QuotedSingle:
		return "QuotedSingle"
	case QuoteStyle_QuotedRaw:
		return "QuotedRaw"
	case QuoteStyle_Unquoted:
		return "Unquoted"
	}

	return "<unknown>"
}

func (u UnaryOp) String() string {
	switch u {
	case UnaryOp_Not:
		return "Not"
	case UnaryOp_Minus:
		return "Minus"
	case UnaryOp_Len:
		return "Len"
	}

	return "<unknown>"
}

func (p *Parser) expectAndConsumeFail(type_ lex.LexemeType, context *string) {
	typeString := lex.Lexeme{
		Type: type_,
	}.String()
	lexLex := lex.Lexeme{
		Codepoint: p.token_codepoint,
	}

	if p.token_string != nil {
		lexLex.Data = []byte(*p.token_string)
	}

	if lexString := lexLex.String(); context != nil {
		p.report(p.snapshot(), fmt.Sprintf("Expected %s when parsing %s, got %s", typeString, *context, lexString))
	} else {
		p.report(p.snapshot(), fmt.Sprintf("Expected %s, got %s", typeString, lexString))
	}
}

func (p *Parser) expectAndConsume(type_ lex.LexemeType, context *string) bool {
	if p.token_type != type_ {
		p.expectAndConsumeFail(type_, context)

		if p.next_type == type_ {
			p.nextLexeme()
			p.nextLexeme()
		}

		return false
	}

	p.nextLexeme()

	return true
}

func (p *Parser) expectMatchAndConsumeFail(type_, begin_type lex.LexemeType, position lex.Position, extra ...string) {
	typeString := lex.Lexeme{
		Type: type_,
	}.String()
	matchString := lex.Lexeme{
		Type: begin_type,
	}.String()
	currLex := lex.Lexeme{
		Type: p.token_type,
		Codepoint: p.token_codepoint,
	}

	if p.token_string != nil {
		currLex.Data = []byte(*p.token_string)
	}

	currString := currLex.String()

	var xtra string

	if len(extra) > 0 {
		xtra = extra[0]
	}

	if p.token_location.Begin.Line == position.Line {
		p.report(p.snapshot(), fmt.Sprintf("Expected %s (to close %s at column) %d, got %s%s", typeString, matchString, position.Column+1, currString, xtra))
	} else {
		p.report(p.snapshot(), fmt.Sprintf("Expected %s (to close %s at line) %d, got %s%s", typeString, matchString, position.Line, currString, xtra))
	}
}

func (p *Parser) expectMatchAndConsume(value, begin_type lex.LexemeType, position lex.Position, seachForMissing *bool) bool {
	if p.token_type != value {
		p.expectMatchAndConsumeFail(value, begin_type, position)

		if seachForMissing != nil && *seachForMissing {
			currentLine := p.prev_location.End.Line
			type_ := p.token_type

			for currentLine == p.token_location.Begin.Line && type_ != value && p.matchRecovery[type_] == 0 {
				p.nextLexeme()

				type_ = p.token_type
			}

			if type_ == value {
				p.nextLexeme()
				return true
			}
		} else {
			if p.next_type == value {
				p.nextLexeme()
				p.nextLexeme()

				return true
			}
		}

		return false
	}

	p.nextLexeme()

	return true
}

func (p *Parser) expectMatchEndAndConsume(type_, begin_type lex.LexemeType, position lex.Position) bool {
	if p.token_type != type_ {
		if p.suspect_type != lex.Eof && p.suspect_line > position.Line {
			suggestionLex := lex.Lexeme{
				Type: p.suspect_type,
				Codepoint: p.next_codepoint,
			}

			if p.token_string != nil {
				suggestionLex.Data = []byte(*p.token_string)
			}

			suggestionString := suggestionLex.String()
			suggestion := fmt.Sprintf("; did you forget to close %s at line %d?", suggestionString, position.Line+1)

			p.expectMatchAndConsumeFail(type_, begin_type, position, suggestion)
		} else {
			p.expectMatchAndConsumeFail(type_, begin_type, position)
		}

		if p.next_type == type_ {
			p.nextLexeme()
			p.nextLexeme()

			return true
		}

		return false
	}

	if p.token_location.Begin.Line != position.Line && p.token_location.Begin.Column != position.Column && p.suspect_line < position.Line {
		p.suspect_line = position.Line
		p.suspect_type = begin_type
	}

	p.nextLexeme()

	return true
}

// reportFunctionArgsError reports error for bad function call syntax
func (p *Parser) reportFunctionArgsError(funcExpr AstExpr, selfCall bool) AstExpr {
	if selfCall && p.token_location.Begin.Line != funcExpr.GetLocation().End.Line {
		return p.reportExprError(funcExpr.GetLocation(), []AstExpr{funcExpr}, "Expected function call arguments after '('")
	}

	currLex := lex.Lexeme{
		Type: p.token_type,
		Codepoint: p.token_codepoint,
	}

	if p.token_string != nil {
		currLex.Data = []byte(*p.token_string)
	}

	return p.reportExprError(lex.Location{
		Begin: funcExpr.GetLocation().Begin,
		End: p.token_location.Begin,
	}, []AstExpr{funcExpr}, fmt.Sprintf("Expected '(', '{' or <string> when parsing function call, got %s", currLex.String()))
}

func (p *Parser) reportNameError(context *string) {
	currLex := lex.Lexeme{
		Type: p.token_type,
		Codepoint: p.token_codepoint,
	}

	if p.token_string != nil {
		currLex.Data = []byte(*p.token_string)
	}

	if currString := currLex.String(); context != nil {
		p.report(p.snapshot(), fmt.Sprintf("Expected identifier when parsing %s, got %s", *context, currString))
	} else {
		p.report(p.snapshot(), fmt.Sprintf("Expected identifier, got %s", currString))
	}
}

// parseNameOpt tries to parse a NAME token; returns nil if not a name
func (p *Parser) parseNameOpt(context *string) *Binding {
	if p.token_type != lex.Name {
		p.reportNameError(context)
		return nil
	}

	var value string

	if p.token_string != nil {
		value = *p.token_string
	}

	result := &Binding{
		Name: lex.AstName{
			Value: value,
		},
		NodeLoc: &NodeLoc{p.snapshot()},
	}

	p.nextLexeme()

	return result
}

// parseIndexName parses a field name, accepting keywords if on same line
func (p *Parser) parseIndexName(context *string, prev lex.Position) Binding {
	if nameOpt := p.parseNameOpt(context); nameOpt != nil {
		return *nameOpt
	}

	if p.token_type >= lex.Reserved_BEGIN && p.token_type < lex.Reserved_END && p.token_location.Begin.Line == prev.Line {
		var nameStr string

		if p.token_string != nil {
			nameStr = *p.token_string
		}

		result := Binding{
			Name: lex.AstName{
				Value: nameStr,
			},
			NodeLoc: &NodeLoc{p.snapshot()},
		}

		p.nextLexeme()

		return result
	}

	return Binding{
		Name: lex.AstName{
			Value: nameError,
		},
		NodeLoc: &NodeLoc{p.snapshot()},
	}
}

// parseName always produces a Binding (using error token if no name available)
func (p *Parser) parseName(context *string) Binding {
	if name := p.parseNameOpt(context); name != nil {
		return *name
	}

	return Binding{
		Name: lex.AstName{
			Value: nameError,
		},
		NodeLoc: &NodeLoc{p.snapshot()},
	}
}

// parseNameExpr parses a NAME reference, resolving to local, global, or error
func (p *Parser) parseNameExpr(context string) AstExprLocalOrGlobalOrError {
	nameOpt := p.parseNameOpt(&context)
	if nameOpt == nil {
		return AstExprError{
			NodeLoc: &NodeLoc{p.snapshot()},
			Expressions: nil,
			MessageIndex: len(p.parseErrors),
		}
	}

	name := nameOpt

	if local_ := p.localMap[name.Name.Value]; local_ != nil {
		if local_.FunctionDepth < p.typeFunctionDepth {
			return p.reportExprError(p.snapshot(), nil, fmt.Sprintf("Type function cannot reference outer local '%s'", local_.Name))
		}

		return AstExprLocal{
			NodeLoc: &NodeLoc{name.Location},
			Local: *local_,
			Upvalue: local_.FunctionDepth != len(p.functionStack)-1,
		}
	}

	return AstExprGlobal{
		NodeLoc: &NodeLoc{name.Location},
		Name: name.Name.Value,
	}
}

// funcname ::= Name {`.' Name} [`:' Name]
func (p *Parser) parseFunctionName(hasRef []bool, debugNameRef *[]*string) AstExpr {
	if p.token_type == lex.Name {
		(*debugNameRef)[0] = p.token_string // TODO: slice bounds
	}

	// parse funcname into a chain of indexing operators
	expr := AstExpr(p.parseNameExpr("function name"))
	oldRecursionCount := p.recursionCounter

	for p.token_type == '.' {
		opPosition := p.token_location.Begin

		p.nextLexeme()

		name := p.parseName(new("field name"))

		// while we could concatenate the name chain, for now let's just write the short name
		(*debugNameRef)[0] = &name.Name.Value
		expr = &AstExprIndexName{
			NodeLoc: &NodeLoc{
				lex.Location{
					Begin: expr.GetLocation().Begin,
					End: name.Location.End,
				},
			},
			Expr: expr,
			Index: name.Name.Value,
			IndexLocation: name.Location,
			OpPosition: opPosition,
			Op: '.',
		}

		// note: while the parser isn't recursive here, we're generating recursive structures of unbounded depth
		p.incrementRecursionCounter("function name")
	}

	p.recursionCounter = oldRecursionCount

	// finish with :
	if p.token_type == ':' {
		opPosition := p.token_location.Begin

		p.nextLexeme()

		name := p.parseName(new("method name"))

		// while we could concatenate the name chain, for now let's just write the short name
		(*debugNameRef)[0] = &name.Name.Value
		expr = &AstExprIndexName{
			NodeLoc: &NodeLoc{
				lex.Location{
					Begin: expr.GetLocation().Begin,
					End: name.Location.End,
				},
			},
			Expr: expr,
			Index: name.Name.Value,
			IndexLocation: name.Location,
			OpPosition: opPosition,
			Op: ':',
		}
		hasRef[0] = true // again, todo bounds check
	}

	return expr
}

// Attributes

func deprecatedArgsValidator(attrLoc lex.Location, args []AstExpr) (errors []ParseError) {
	if len(args) == 0 {
		return errors
	}

	if len(args) > 1 {
		errors = append(errors, ParseError{
			Location: attrLoc,
			Message: "@deprecated can be parametrized only by 1 argument",
		})

		return errors
	}

	aarg := args[0]
	arg, ok := aarg.(AstExprTable)

	if !ok {
		errors = append(errors, ParseError{
			Location: attrLoc,
			Message: "Unknown argument type for @deprecated",
		})

		return errors
	}

	for _, item := range arg.Items {
		if item.Key != nil && item.Kind == Record {
			if itemKey, ok := (*item.Key).(AstExprConstantString); ok {
				keyString := itemKey.Value

				if _, ok := item.Value.(AstExprConstantString); ok {
					if keyString != "use" && keyString != "reason" {
						errors = append(errors, ParseError{
							Location: item.Value.GetLocation(),
							Message: fmt.Sprintf("Unknown key '%s' for @deprecated. Only string constants for 'use' and 'reason' are allowed", keyString),
						})
					}
				} else {
					errors = append(errors, ParseError{
						Location: item.Value.GetLocation(),
						Message: fmt.Sprintf("Only constant string allowed as value for '%s'", keyString),
					})
				}

				continue
			}
		}

		errors = append(errors, ParseError{
			Location: item.Value.GetLocation(),
			Message: "Only constants keys 'use' and 'reason' are allowed for @deprecated attribute",
		})
	}

	return
}

func extractAnnotationColonPositions(bindings []Binding) []*lex.Position {
	positions := make([]*lex.Position, len(bindings))

	for i, binding := range bindings {
		positions[i] = binding.ColonPosition
	}

	return positions
}

// isEnoughValues reports whether an expression list definitely provides enough
// values for the expected number of bindings. A trailing call or `...` may
// expand to any number of values.
func isEnoughValues(values []AstExpr, expected int) bool {
	if len(values) > 0 {
		switch values[len(values)-1].(type) {
		case AstExprCall, AstExprVarargs:
			return true
		}
	}

	return len(values) == expected
}

// Lexer helpers

// nothing here

// Parser helpers

func isLiteralTable(aexpr AstExpr) bool {
	// todo: check & change this to a pointer if it fux up
	expr, ok := aexpr.(AstExprTable)
	if !ok {
		return false
	}

	for _, item := range expr.Items {
		if item.Kind == General {
			return false
		}

		if item.Kind == Record || item.Kind == List {
			if !ConstantLiteral(item.Value) && !isLiteralTable(item.Value) {
				return false
			}
		}
	}

	return true
}

// parseTableConstructor parses `{' [fieldlist] `}'
// semicolonTableItems writes the comma after each item of a table value as a semicolon.
func semicolonTableItems(items []AstExprTableItem) {
	for i := range items {
		if items[i].Separator == CommaSeparator {
			items[i].Separator = SemicolonSeparator
		}
	}
}

// semicolonTypeEntries writes the comma after each entry of a type table as a semicolon, the last entry included, so the table stays on one line.
func semicolonTypeEntries(indexer *AstTableIndexer, props []AstTableProp) {
	if indexer != nil && indexer.Separator == CommaSeparator {
		indexer.Separator = SemicolonSeparator
	}

	for i := range props {
		if props[i].Separator == CommaSeparator {
			props[i].Separator = SemicolonSeparator
		}
	}
}
