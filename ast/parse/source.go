package main

import (
	"fmt"
	"math"
	"math/bits"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Heliodex/coputer/ast/lex"
)

type (
	// sourceStatUnit is a statement together with the comments that belong to it: leading comments render above the statement and trailing comments stay on its last line.
	sourceStatUnit struct {
		stat AstStat
		leading, trailing []Comment
	}

	// sourceTypeTableEntry is a member of a type table (the indexer or a prop) together with the comments attributed to it.
	sourceTypeTableEntry struct {
		start, end lex.Position
		src string
		indexer bool
		sep TableSeparator
		leading, trailing []Comment
	}
)

// Directive categories, in the order the formatter groups them.
const (
	directiveTypeCheck = iota
	directiveLint
	directiveNative
	directiveOptimize
	directiveUnknown
)

const (
	precAssert = 11
	precFunction = 11

	// Expression precedence levels, mirroring the parser's binding powers. A group can be dropped when its contents bind at least as tightly as the context.
	precIfElse = 0
	precPrimary = 12
	precUnary = 9
	precUnaryOperand = 8

	// rawNewline stands in for a newline inside a multi-line raw string while a block is indented, so the indentation leaves the string's lines alone. restoreRawNewlines turns it back into a newline at the root. It is not valid UTF-8, so it cannot appear in a valid source or in a valid value.
	rawNewline = "\xff"
)

// splitMultilineLogical, set by -split-logical, also splits an and or or chain of two or more operators that is already on several lines in the source. Such a chain is split whatever its first operand is.
var splitMultilineLogical bool

func (n AstArgumentName) Source() string {
	return n.Name
}

func (n AstExprConstantBool) Source() string {
	if n.Value {
		return "true"
	}

	return "false"
}

func (n AstExprConstantNil) Source() string {
	return "nil"
}

func (n AstExprGlobal) Source() string {
	return n.Name
}

func (n AstExprLocal) Source() string {
	return n.Local.Name
}

func (n AstExprVarargs) Source() string {
	return "..."
}

func (n AstStatBreak) Source() string {
	return "break"
}

func (n AstStatContinue) Source() string {
	return "continue"
}

func (n AstTypeOptional) Source() string {
	return "?"
}

func (n AstTypePackGeneric) Source() string {
	return n.GenericName + "..."
}

func (n AstTypeSingletonBool) Source() string {
	if n.Value {
		return "true"
	}

	return "false"
}

// appendEnd appends an `end` on its own line to a block body, so nested blocks each close on their own line.
func appendEnd(body string) string {
	return body + "\nend"
}

func asBlock(stat AstStat) (*AstStatBlock, bool) {
	if s, ok := stat.(*AstStatBlock); ok {
		return s, true
	}

	return nil, false
}

func asIfElseExpr(expr AstExpr) (AstExprIfElse, bool) {
	switch e := expr.(type) {
	case *AstExprIfElse:
		return *e, true
	case AstExprIfElse:
		return e, true
	}

	return AstExprIfElse{}, false
}

func asIfStat(stat AstStat) (*AstStatIf, bool) {
	if s, ok := stat.(*AstStatIf); ok {
		return s, true
	}

	return nil, false
}

// asStatLocal returns stat as an AstStatLocal.
func asStatLocal(stat AstStat) *AstStatLocal {
	s, _ := stat.(*AstStatLocal)

	return s
}

// cleanHex returns the hexadecimal spelling of u when it has a tidy shape: a power of 16 (0x1000), one less than a power of 16 (0xfffffff), or a single hex digit times a power of 16 (0x4000, 0xe00000).
func cleanHex(u uint64) (string, bool) {
	// a run of ones ending on a nibble boundary, i.e. one less than a power of 16
	if u&(u+1) == 0 && bits.TrailingZeros64(u+1)%4 == 0 {
		return fmt.Sprintf("0x%x", u), true
	}

	// one hex digit followed only by whole zero nibbles
	if nibbles := bits.TrailingZeros64(u) / 4; u>>(4*nibbles) < 16 {
		return fmt.Sprintf("0x%x", u), true
	}

	return "", false
}

func (n AstExprConstantInteger) Source() string {
	if n.Value >= 0x1000 {
		if hex, ok := cleanHex(uint64(n.Value)); ok {
			return hex + "i"
		}
	}

	return fmt.Sprintf("%di", n.Value)
}

// cleanNumberHex returns the hexadecimal spelling of value when it has a tidy shape and is large enough that hexadecimal reads better than decimal.
func cleanNumberHex(value float64) (string, bool) {
	// small values and tiny powers of 16 are clearer in decimal, and the bound keeps the conversion to uint64 exact
	if value < 0x1000 || value >= 1<<63 || value != math.Trunc(value) {
		return "", false
	}

	return cleanHex(uint64(value))
}

func commonLeadingWhitespace(a, b string) string {
	n := min(len(a), len(b))

	var i int

	for i < n && a[i] == b[i] {
		i++
	}

	return a[:i]
}

// directiveCategory returns the sort category of a comment directive (a line comment whose body starts with `!` immediately followed by the directive name), and reports whether comment is one. Unknown directives sort after the known categories.
func directiveCategory(comment Comment) (int, bool) {
	if comment.Type != lex.Comment || !strings.HasPrefix(comment.Content, "!") {
		return 0, false
	}

	// a space after `!` means Luau's parseMode won't honour it, so it isn't a directive here either
	name := comment.Content[1:]
	if name == "" || name[0] == ' ' || name[0] == '\t' {
		return 0, false
	}

	if i := strings.IndexAny(name, " \t"); i >= 0 {
		name = name[:i]
	}

	switch name {
	case "nocheck", "nonstrict", "strict":
		return directiveTypeCheck, true
	case "nolint":
		return directiveLint, true
	case "native":
		return directiveNative, true
	case "optimize":
		return directiveOptimize, true
	}

	return directiveUnknown, true
}

// hasDirective reports whether any of the comments is a comment directive.
func hasDirective(comments []Comment) bool {
	for _, c := range comments {
		if _, ok := directiveCategory(c); ok {
			return true
		}
	}

	return false
}

// isFunctionDecl reports whether stat declares a function outright: `function Name()`, `local function name()` or `const function name()`. Function values assigned to a variable (`local f = function()`) are left alone.
func isFunctionDecl(stat AstStat) bool {
	switch stat.(type) {
	case *AstStatFunction, *AstStatLocalFunction:
		return true
	}

	return false
}

func isIfStat(stat AstStat) bool {
	_, ok := asIfStat(stat)

	return ok
}

func leadingWhitespace(s string) string {
	var i int

	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}

	return s[:i]
}

// normalizeCommentContent removes the comment's own indentation from the continuation lines of a block comment, so re-indenting the comment when rendering can't keep adding whitespace. The stripped amount is capped at indent, the comment's original column, so indentation inside the comment is preserved.
func normalizeCommentContent(content string, indent uint32) string {
	if !strings.Contains(content, "\n") {
		return content
	}

	lines := strings.Split(content, "\n")

	var common string

	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "" {
			continue
		}

		lineIndent := leadingWhitespace(lines[i])

		if common == "" {
			common = lineIndent
			continue
		}

		common = commonLeadingWhitespace(common, lineIndent)
	}

	if uint32(len(common)) > indent {
		common = common[:indent]
	}

	if common == "" {
		return content
	}

	for i := 1; i < len(lines); i++ {
		lines[i] = strings.TrimPrefix(lines[i], common)
	}

	return strings.Join(lines, "\n")
}

// restoreRawNewlines turns each rawNewline in s back into a newline. The root chunk does this last, after all its indentation.
func restoreRawNewlines(s string) string {
	return strings.ReplaceAll(s, rawNewline, "\n")
}

// sameIdentifier reports whether a and b are the same variable reference: the same local or the same-named global. Because both occurrences sit in the same expression, a matching name and kind always resolve to the same binding.
func sameIdentifier(a, b AstExpr) bool {
	switch x := a.(type) {
	case *AstExprGlobal:
		y, ok := b.(*AstExprGlobal)

		return ok && x.Name == y.Name
	case *AstExprLocal:
		y, ok := b.(*AstExprLocal)

		return ok && x.Local.Name == y.Local.Name
	case AstExprGlobal:
		y, ok := b.(AstExprGlobal)

		return ok && x.Name == y.Name
	case AstExprLocal:
		y, ok := b.(AstExprLocal)

		return ok && x.Local.Name == y.Local.Name
	}

	return false
}

// sortDirectives collects the directive comments among comments and orders them by category, followed by the non-directive comments in their original order. Only the first type-check directive is kept: Luau's parseMode honours the first header strict/nonstrict/nocheck and ignores the rest.
func sortDirectives(comments []Comment) []Comment {
	type rankedDirective struct {
		comment Comment
		rank int
	}

	directives := make([]rankedDirective, 0, len(comments))
	others := make([]Comment, 0, len(comments))

	var seenTypeCheck bool

	for _, c := range comments {
		rank, ok := directiveCategory(c)
		if !ok {
			others = append(others, c)
			continue
		}

		if rank == directiveTypeCheck {
			if seenTypeCheck {
				continue
			}

			seenTypeCheck = true
		}

		directives = append(directives, rankedDirective{
			comment: c,
			rank: rank,
		})
	}

	sort.SliceStable(directives, func(i, j int) bool {
		return directives[i].rank < directives[j].rank
	})

	result := make([]Comment, 0, len(comments))

	for _, d := range directives {
		result = append(result, d.comment)
	}

	return append(result, others...)
}

// sortHeaderDirectives pulls the comment directives at the top of the file together and sorts them by category, leaving the remaining leading comments after them.
func sortHeaderDirectives(units []sourceStatUnit) {
	if len(units) == 0 {
		return
	}

	units[0].leading = sortDirectives(units[0].leading)
}

// -------------------------------------------------------------------------------- -- EXPRESSIONS --------------------------------------------------------------------------------

// sourceBinaryMins gives the least precedence the left and the right operand of op need.
func sourceBinaryMins(op BinaryOp) (leftMin, rightMin int) {
	priorities := BinaryPriority[op]
	leftMin = priorities[0]
	rightMin = priorities[1]

	if priorities[1] < priorities[0] {
		// right-associative: only the left operand can repeat the operator
		leftMin++
	} else {
		// left-associative: only the right operand can repeat the operator
		rightMin++
	}

	return leftMin, rightMin
}

// sourceBinaryOp renders a binary operator.
func sourceBinaryOp(op BinaryOp) string {
	switch op {
	case BinaryOp_Add:
		return "+"
	case BinaryOp_Sub:
		return "-"
	case BinaryOp_Mul:
		return "*"
	case BinaryOp_Div:
		return "/"
	case BinaryOp_FloorDiv:
		return "//"
	case BinaryOp_Mod:
		return "%"
	case BinaryOp_Pow:
		return "^"
	case BinaryOp_Concat:
		return ".."
	case BinaryOp_CompareNe:
		return "~="
	case BinaryOp_CompareEq:
		return "=="
	case BinaryOp_CompareLt:
		return "<"
	case BinaryOp_CompareLe:
		return "<="
	case BinaryOp_CompareGt:
		return ">"
	case BinaryOp_CompareGe:
		return ">="
	case BinaryOp_And:
		return "and"
	case BinaryOp_Or:
		return "or"
	}

	return "?"
}

// sourceCanSpanLines reports whether a value can be a multi-line raw string: it has a newline, and no carriage return, rawNewline or invalid UTF-8.
func sourceCanSpanLines(value string) bool {
	return strings.Contains(value, "\n") && !strings.ContainsAny(value, "\r") && !strings.Contains(value, rawNewline) && utf8.ValidString(value)
}

// sourceChainOperands gives the operands of a chain of op, from the left. The parser nests a chain to the left, so `a and b and c` is `(a and b) and c`.
func sourceChainOperands(expr AstExpr, op int) []AstExpr {
	var bin AstExprBinary

	switch e := expr.(type) {
	case *AstExprBinary:
		bin = *e
	case AstExprBinary:
		bin = e
	default:
		return []AstExpr{expr}
	}

	if bin.Op != op {
		return []AstExpr{expr}
	}

	return append(sourceChainOperands(bin.Left, op), bin.Right)
}

// sourceCompoundOp returns the compound assignment operator for a binary operator, if it has one.
func sourceCompoundOp(op BinaryOp) (BinaryOp, bool) {
	switch op {
	case BinaryOp_Add, BinaryOp_Concat, BinaryOp_Div, BinaryOp_FloorDiv, BinaryOp_Mod, BinaryOp_Mul, BinaryOp_Pow, BinaryOp_Sub:
		return op, true
	}

	return 0, false
}

// sourceExprExpands reports whether a bare expression can expand to multiple values, i.e. a call or `...`.
func sourceExprExpands(expr AstExpr) bool {
	switch expr.(type) {
	case *AstExprCall, *AstExprVarargs, AstExprCall, AstExprVarargs:
		return true
	}

	return false
}

// sourceExprHugsParens reports whether an expression keeps its parentheses on its first and last lines, e.g. `(function() ... end)`.
func sourceExprHugsParens(expr AstExpr) bool {
	switch expr.(type) {
	case *AstExprFunction, AstExprFunction:
		return true
	}

	return false
}

// sourceExprPrecedence returns the binding power of an expression, used to decide whether a parenthesised group can be dropped.
func sourceExprPrecedence(expr AstExpr) int {
	switch e := expr.(type) {
	case *AstExprFunction, AstExprFunction:
		return precFunction
	case AstExprBinary:
		return BinaryPriority[BinaryOp(e.Op)][0]
	case AstExprIfElse:
		return precIfElse
	case AstExprTypeAssertion:
		return precAssert
	case AstExprUnary:
		return precUnary
	}

	return precPrimary
}

func sourceHasSemicolon(stat AstStat) bool {
	switch s := stat.(type) {
	case *AstStatAssign: // more uncollapsible type switches yayyy
		return s.HasSemicolon != nil && *s.HasSemicolon
	case *AstStatBlock:
		return s.HasSemicolon != nil && *s.HasSemicolon
	case *AstStatBreak:
		return s.HasSemicolon != nil && *s.HasSemicolon
	case *AstStatCompoundAssign:
		return s.HasSemicolon != nil && *s.HasSemicolon
	case *AstStatContinue:
		return s.HasSemicolon != nil && *s.HasSemicolon
	case *AstStatDeclareFunction:
		return s.HasSemicolon != nil && *s.HasSemicolon
	case *AstStatDeclareGlobal:
		return s.HasSemicolon != nil && *s.HasSemicolon
	case *AstStatDeclareExternType:
		return s.HasSemicolon != nil && *s.HasSemicolon
	case *AstStatError: // i
		return s.HasSemicolon != nil && *s.HasSemicolon
	case *AstStatExpr: // could
		return s.HasSemicolon != nil && *s.HasSemicolon
	case *AstStatFor: // use
		return s.HasSemicolon != nil && *s.HasSemicolon
	case *AstStatForIn: // an
		return s.HasSemicolon != nil && *s.HasSemicolon
	case *AstStatFunction: // interface
		return s.HasSemicolon != nil && *s.HasSemicolon
	case *AstStatIf: // for
		return s.HasSemicolon != nil && *s.HasSemicolon
	case *AstStatLocal: // this
		return s.HasSemicolon != nil && *s.HasSemicolon
	case *AstStatLocalFunction: // but
		return s.HasSemicolon != nil && *s.HasSemicolon
	case *AstStatRepeat: // can't
		return s.HasSemicolon != nil && *s.HasSemicolon
	case *AstStatReturn: // be
		return s.HasSemicolon != nil && *s.HasSemicolon
	case *AstStatTypeAlias: // arsed
		return s.HasSemicolon != nil && *s.HasSemicolon
	case *AstStatTypeFunction:
		return s.HasSemicolon != nil && *s.HasSemicolon
	case *AstStatWhile:
		return s.HasSemicolon != nil && *s.HasSemicolon
	}

	return false
}

// This file implements Source() for every AST node. Each Source() renders the node as formatted Luau code starting at column zero, delegating to the Source() methods of its children and re-indenting their output where needed.
//
// Statements/expressions that span multiple lines indent their own contents with tabs relative to their first line, so a parent can embed them by indenting every line once more with sourceIndent.

// sourceIndent prefixes every non-empty line of s with one tab per level.
func sourceIndent(s string, levels int) string {
	if s == "" || levels <= 0 {
		return s
	}

	pad := strings.Repeat("\t", levels)
	lines := strings.Split(s, "\n")

	for i, line := range lines {
		if line == "" {
			continue
		}

		lines[i] = pad + line
	}

	return strings.Join(lines, "\n")
}

// sourceIsBlock reports whether stat is a block statement (`if`, `for`, `while`, `repeat` or `do`), which gets its own paragraph in a scope. Comment-only units (no statement) never do.
func sourceIsBlock(stat AstStat) bool {
	switch stat.(type) {
	case
		*AstStatIf,
		*AstStatFor,
		*AstStatForIn,
		*AstStatWhile,
		*AstStatRepeat,
		*AstStatReturn, // also return because it's final
		*AstStatBlock:
		return true
	}

	return false
}

// sourceIsBoolConstant reports whether expr is the constant true, or the constant false, as value says.
func sourceIsBoolConstant(expr AstExpr, value bool) bool {
	switch e := expr.(type) {
	case *AstExprConstantBool:
		return e.Value == value
	case AstExprConstantBool:
		return e.Value == value
	}

	return false
}

// sourceIsIdentifier reports whether s is a valid Luau identifier.
func sourceIsIdentifier(s string) bool {
	if s == "" {
		return false
	}

	for i := range s {
		switch ch := s[i]; {
		case ch == '_' || ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z', i > 0 && ch >= '0' && ch <= '9':
		default:
			return false
		}
	}

	return true
}

// sourceIsTypeAssertion reports whether expr is a cast, written with `::`.
func sourceIsTypeAssertion(expr AstExpr) bool {
	switch expr.(type) {
	case *AstExprTypeAssertion, AstExprTypeAssertion:
		return true
	}

	return false
}

// sourceLongString renders a long (`[[...]]`) string with enough equals signs to avoid an accidental terminator.
func sourceLongString(value string) string {
	for eq := 0; ; eq++ {
		eqs := strings.Repeat("=", eq)

		// the terminator is searched for in the whole literal, since a value ending in ] can form one early with the brackets after it
		if strend := "]" + eqs + "]"; strings.Index(value+strend, strend) == len(value) {
			return "[" + eqs + "[" + value + strend
		}
	}
}

// sourceComment renders a comment.
func sourceComment(comment Comment) string {
	if comment.Type == lex.BlockComment || comment.Type == lex.BrokenComment {
		var column uint32

		if comment.NodeLoc != nil {
			column = comment.Location.Begin.Column
		}

		// output lines always end with \n, so a comment doesn't keep the \r of a file with Windows line endings
		content := strings.ReplaceAll(comment.Content, "\r\n", "\n")

		return "--" + sourceLongString(normalizeCommentContent(content, column))
	}

	return "--" + comment.Content
}

// sourceLongStringMarked renders a raw string whose value has newlines, with each newline written as rawNewline.
func sourceLongStringMarked(value string) string {
	// Luau drops the newline straight after the opening bracket, so one is written there: the string keeps its line after the bracket, and a value that starts with a newline keeps it too
	return strings.ReplaceAll(sourceLongString("\n"+value), "\n", rawNewline)
}

// sourceNumber renders a numeric literal.
func sourceNumber(value float64) string {
	if math.IsInf(value, 1) {
		return "math.huge"
	}

	if math.IsInf(value, -1) {
		return "-math.huge"
	}

	// a cleanly-shaped value reads better in hexadecimal than in decimal
	if hex, ok := cleanNumberHex(value); ok {
		return hex
	}

	exp := fmt.Sprintf("%g", value)
	exp = strings.Replace(exp, "e+", "e", 1)

	for strings.Contains(exp, "e0") {
		exp = strings.Replace(exp, "e0", "e", 1)
	}

	for strings.Contains(exp, "e-0") {
		exp = strings.Replace(exp, "e-0", "e-", 1)
	}

	// prefer the plain decimal form when it isn't longer than the exponent form
	if plain := strconv.FormatFloat(value, 'f', -1, 64); len(plain) <= len(exp) {
		return plain
	}

	return exp
}

func (n AstExprConstantNumber) Source() string {
	return sourceNumber(n.Value)
}

// sourceParens wraps an expression in parentheses, indenting multi-line contents onto their own lines. Function expressions hug the parentheses instead so IIFEs read as `(function() ... end)()`.
func sourceParens(expr AstExpr, s string) string {
	if sourceExprHugsParens(expr) {
		return "(" + s + ")"
	}

	if strings.Contains(s, "\n") {
		return "(\n" + sourceIndent(s, 1) + "\n)"
	}

	return "(" + s + ")"
}

// sourcePostfixBase reports whether an expression can be indexed or called without parentheses. (on lhs not rhs)
func sourcePostfixBase(expr AstExpr) bool {
	switch expr.(type) {
	case *AstExprCall, *AstExprGlobal, *AstExprIndexExpr, *AstExprIndexName, *AstExprInstantiate, *AstExprLocal, AstExprCall, AstExprGlobal, AstExprIndexExpr, AstExprIndexName, AstExprInstantiate, AstExprLocal:
		return true
	}

	return false
}

// sourceSameLocal reports whether two local bindings are the same. Bindings share the NodeLoc of their declaration, so comparing it identifies them without touching the uncomparable Annotation field.
func sourceSameLocal(a, b AstLocal) bool {
	if a.NodeLoc == nil || b.NodeLoc == nil {
		return false
	}

	return a.NodeLoc == b.NodeLoc
}

// sourceSeparatorText gives the text of a separator written after an entry of a table: a semicolon, or otherwise a comma.
func sourceSeparatorText(sep TableSeparator) string {
	if sep == SemicolonSeparator {
		return ";"
	}

	return ","
}

// sourceInlineSeparator gives the text of a separator inside a table written on one line, where -compat uses only semicolons.
func sourceInlineSeparator(sep TableSeparator) string {
	if semicolonsOnOneLine {
		return ";"
	}

	return sourceSeparatorText(sep)
}

// sourceStatUnits splits statements and comments into per-statement units, preserving the existing comment attachment rules: comments before a statement lead it, comments on the statement's end line trail it, and comments after the last statement become a trailing commentless unit.
func sourceStatUnits(stats []AstStat, comments []Comment) []sourceStatUnit {
	units := make([]sourceStatUnit, 0, len(stats))

	var ci int

	for i, stat := range stats {
		statLoc := stat.GetLocation()
		unit := sourceStatUnit{
			stat: stat,
		}

		// comments that start at or before this statement go on their own line
		for ci < len(comments) && !comments[ci].Location.Begin.After(statLoc.Begin) {
			unit.leading = append(unit.leading, comments[ci])
			ci++
		}

		// comments on the same line as the end of the statement stay there
		for ci < len(comments) && comments[ci].Location.Begin.Line == statLoc.End.Line && (i+1 >= len(stats) || comments[ci].Location.Begin.Before(stats[i+1].GetLocation().Begin)) {
			unit.trailing = append(unit.trailing, comments[ci])
			ci++
		}

		units = append(units, unit)
	}

	// comments after the last statement
	if ci < len(comments) {
		units = append(units, sourceStatUnit{
			leading: comments[ci:],
		})
	}

	return units
}

// sourceTableItemEnd returns the position where a table item ends, used to place trailing comments.
func sourceTableItemEnd(item AstExprTableItem) lex.Position {
	if item.Value != nil {
		return item.Value.GetLocation().End
	}

	return lex.Position{}
}

// sourceTableItemStart returns the position where a table item starts, used to place comments. Item locations are empty, so keyed items use their key and list items their value.
func sourceTableItemStart(item AstExprTableItem) lex.Position {
	if item.Key != nil {
		return (*item.Key).GetLocation().Begin
	}

	if item.Value != nil {
		return item.Value.GetLocation().Begin
	}

	return lex.Position{}
}

// sourceTypeStartsInline reports whether a multi-line type should stay on the current line, e.g. a table type's opening brace.
func sourceTypeStartsInline(s string) bool {
	return strings.HasPrefix(s, "{")
}

// sourceTypeTableLastSeparator gives the separator of the last entry of a type table in source order, or nil for a table with no entries.
func sourceTypeTableLastSeparator(indexer *AstTableIndexer, props []AstTableProp) *TableSeparator {
	var (
		last *TableSeparator
		lastBegin lex.Position
	)

	consider := func(begin lex.Position, sep *TableSeparator) {
		if last == nil || lastBegin.Before(begin) {
			last = sep
			lastBegin = begin
		}
	}

	if indexer != nil {
		consider(indexer.Location.Begin, &indexer.Separator)
	}

	for i := range props {
		consider(props[i].Location.Begin, &props[i].Separator)
	}

	return last
}

// sourceOneLineTypeTable reports whether a type table is written on one line. It is, unless it has comments or its last entry is followed by a comma, which keeps it split.
func sourceOneLineTypeTable(indexer *AstTableIndexer, props []AstTableProp, comments []Comment) bool {
	last := sourceTypeTableLastSeparator(indexer, props)

	return last != nil && len(comments) == 0 && *last != CommaSeparator
}

// sourceTypeTableStart returns the position where a prop starts, used to place comments.
func sourceTypeTableStart(prop AstTableProp) lex.Position {
	if prop.NodeLoc != nil {
		return prop.GetLocation().Begin
	}

	return lex.Position{}
}

// sourceTypeTableEnd returns the position where a prop ends, used to place trailing comments.
func sourceTypeTableEnd(prop AstTableProp) lex.Position {
	if prop.Type != nil {
		return prop.Type.GetLocation().End
	}

	return sourceTypeTableStart(prop)
}

// sourceUnaryOp renders a unary operator.
func sourceUnaryOp(op UnaryOp) string {
	switch op {
	case UnaryOp_Not:
		return "not "
	case UnaryOp_Minus:
		return "-"
	case UnaryOp_Len:
		return "#"
	}

	return "?"
}

// sourceUnwrapExpr removes any parentheses groups and type assertions around an expression, so `(x :: T)` and `x :: T` both yield x.
func sourceUnwrapExpr(expr AstExpr) AstExpr {
	for {
		switch e := expr.(type) {
		case *AstExprGroup:
			expr = e.Expr
		case *AstExprTypeAssertion:
			expr = e.Expr
		case AstExprGroup:
			expr = e.Expr
		case AstExprTypeAssertion:
			expr = e.Expr
		default:
			return expr
		}
	}
}

// asExprCall returns expr as an *AstExprCall, unwrapping groups and type assertions and accepting both the value and pointer forms.
func asExprCall(expr AstExpr) *AstExprCall {
	switch e := sourceUnwrapExpr(expr).(type) {
	case *AstExprCall:
		return e
	case AstExprCall:
		return &e
	}

	return nil
}

// asExprConstantString returns expr as an *AstExprConstantString, unwrapping groups and type assertions and accepting both the value and pointer forms.
func asExprConstantString(expr AstExpr) *AstExprConstantString {
	switch e := sourceUnwrapExpr(expr).(type) {
	case *AstExprConstantString:
		return e
	case AstExprConstantString:
		return &e
	}

	return nil
}

// asExprGlobal returns expr as an *AstExprGlobal, unwrapping groups and type assertions and accepting both the value and pointer forms.
func asExprGlobal(expr AstExpr) *AstExprGlobal {
	switch e := sourceUnwrapExpr(expr).(type) {
	case *AstExprGlobal:
		return e
	case AstExprGlobal:
		return &e
	}

	return nil
}

// asExprIndexName returns expr as an *AstExprIndexName, unwrapping groups and type assertions and accepting both the value and pointer forms.
func asExprIndexName(expr AstExpr) *AstExprIndexName {
	switch e := sourceUnwrapExpr(expr).(type) {
	case *AstExprIndexName:
		return e
	case AstExprIndexName:
		return &e
	}

	return nil
}

// getServiceCallName returns the argument of a `game:GetService "Name"` call, and reports whether expr is one. Groups are unwrapped so a redundant `(game:GetService "Name")` is recognised.
func getServiceCallName(expr AstExpr) (string, bool) {
	call := asExprCall(expr)
	if call == nil || len(call.Args) != 1 {
		return "", false
	}

	index := asExprIndexName(call.Func)
	if index == nil || index.Op != ':' || index.Index != "GetService" {
		return "", false
	}

	if base := asExprGlobal(index.Expr); base == nil || base.Name != "game" {
		return "", false
	}

	str := asExprConstantString(call.Args[0])
	if str == nil {
		return "", false
	}

	return str.Value, true
}

// serviceDeclarationName returns the service name of a top-level `local X = game:GetService "Name"` (or `const X = ...`) declaration, and reports whether it is one. Only a single-variable declaration whose sole value is a strict `game:GetService(...)` call with a single string argument qualifies.
func serviceDeclarationName(stat AstStat) (string, bool) {
	decl := asStatLocal(stat)
	if decl == nil || len(decl.Vars) != 1 || len(decl.Values) != 1 {
		return "", false
	}

	name, ok := getServiceCallName(decl.Values[0])
	if !ok {
		return "", false
	}

	return name, true
}

// serviceSectionEnd returns the length of the leading run of `game:GetService` declarations, truncated at the first kind change. The run must be all const or all local, so a mixed run stops here.
func serviceSectionEnd(units []sourceStatUnit) (end int) {
	for end < len(units) {
		if _, ok := serviceDeclarationName(units[end].stat); !ok {
			break
		}

		if end > 0 && asStatLocal(units[end].stat).IsConst != asStatLocal(units[0].stat).IsConst {
			break
		}

		end++
	}

	return
}

// sourceUnwrapGroup removes any parentheses groups around an expression.
func sourceUnwrapGroup(expr AstExpr) AstExpr {
	for {
		switch e := expr.(type) {
		case *AstExprGroup:
			expr = e.Expr
		case AstExprGroup:
			expr = e.Expr
		default:
			return expr
		}
	}
}

// asExprIndexNameGroup returns expr as an *AstExprIndexName, unwrapping parentheses groups but not type assertions, so an assertion around the indexed function is kept.
func asExprIndexNameGroup(expr AstExpr) *AstExprIndexName {
	switch e := sourceUnwrapGroup(expr).(type) {
	case *AstExprIndexName:
		return e
	case AstExprIndexName:
		return &e
	}

	return nil
}

// asMethodCall rewrites a dot-notation call whose first argument repeats the receiver identifier, such as `x.func(x, y)`, into the equivalent method call `x:func(y)`, and reports whether the rewrite applies. Only a plain local or global identifier receiver is rewritten: a receiver that is itself an index or a call would be evaluated twice in the dot form but once as a method, so rewriting it could invoke metamethods a different number of times. An explicit type instantiation, such as `x.func<<T>>(x, y)`, moves onto the method name as `x:func<<T>>(y)`.
func asMethodCall(n AstExprCall) (AstExprCall, bool) {
	if n.Self || len(n.Args) == 0 {
		return AstExprCall{}, false
	}

	var instantiate *AstExprInstantiate

	switch e := sourceUnwrapGroup(n.Func).(type) {
	case *AstExprInstantiate:
		instantiate = e
	case AstExprInstantiate:
		inst := e
		instantiate = &inst
	}

	funcExpr := n.Func

	if instantiate != nil {
		funcExpr = instantiate.Expr
	}

	index := asExprIndexNameGroup(funcExpr)
	if index == nil || index.Op != '.' {
		return AstExprCall{}, false
	}

	if !sameIdentifier(sourceUnwrapGroup(index.Expr), sourceUnwrapGroup(n.Args[0])) {
		return AstExprCall{}, false
	}

	index.Op = ':'

	if instantiate != nil {
		instantiate.Expr = *index
		n.Func = *instantiate
	} else {
		n.Func = *index
	}

	n.Args = n.Args[1:]
	n.Self = true

	return n, true
}

// sourceCallSugar reports whether a call argument can be passed without parentheses, i.e. `f "string"` or `f { table }`.
func sourceCallSugar(expr AstExpr) bool {
	switch sourceUnwrapGroup(expr).(type) {
	case *AstExprConstantString, *AstExprTable, AstExprConstantString, AstExprTable:
		return true
	}

	return false
}

// sourceHasIfExpr reports whether any of the expressions is an if-then-else expression.
func sourceHasIfExpr(exprs []AstExpr) bool {
	for _, expr := range exprs {
		if _, ok := asIfElseExpr(sourceUnwrapGroup(expr)); ok {
			return true
		}
	}

	return false
}

// sourceHugsCallArg reports whether a call's parentheses hug its sole argument instead of breaking around it: a lone function literal stays glued like an IIFE callee.
func sourceHugsCallArg(args []AstExpr) bool {
	if len(args) != 1 {
		return false
	}

	switch sourceUnwrapGroup(args[0]).(type) {
	case *AstExprFunction, AstExprFunction:
		return true
	}

	return false
}

// sourcePureExpr reports whether evaluating an expression has no observable effects. Only locals and constants qualify: global reads can invoke environment metamethods and indexing can invoke table metamethods.
func sourcePureExpr(expr AstExpr) bool {
	switch sourceUnwrapGroup(expr).(type) {
	case *AstExprConstantBool, *AstExprConstantInteger, *AstExprConstantNil, *AstExprConstantNumber, *AstExprConstantString, *AstExprLocal, AstExprConstantBool, AstExprConstantInteger, AstExprConstantNil, AstExprConstantNumber, AstExprConstantString, AstExprLocal:
		return true
	}

	return false
}

// sourceRecordKey returns the bare record-key form of a string table key, if the string is a valid identifier that isn't a reserved word.
func sourceRecordKey(expr AstExpr) (string, bool) {
	var value string

	switch key := sourceUnwrapGroup(expr).(type) {
	case AstExprConstantString: // can't collapse these cuz typing
		value = key.Value
	case *AstExprConstantString:
		value = key.Value
	default:
		return "", false
	}

	if !sourceIsIdentifier(value) || lex.IsReserved(value) {
		return "", false
	}

	return value, true
}

// sourceSafeCompoundTarget reports whether a target can be used in a compound assignment without changing behaviour. `target = target op value` evaluates the target twice, while `target op= value` evaluates it once, so targets whose evaluation has observable effects must keep the plain form.
func sourceSafeCompoundTarget(target AstExpr) bool {
	switch t := sourceUnwrapGroup(target).(type) {
	case *AstExprGlobal, *AstExprLocal, AstExprGlobal, AstExprLocal:
		return true
	case *AstExprIndexExpr:
		return sourcePureExpr(t.Expr) && sourcePureExpr(t.Index)
	case *AstExprIndexName:
		return sourcePureExpr(t.Expr)
	case AstExprIndexExpr:
		return sourcePureExpr(t.Expr) && sourcePureExpr(t.Index)
	case AstExprIndexName:
		return sourcePureExpr(t.Expr)
	}

	return false
}

// sourceSameExpr reports whether two expressions refer to the same value or location. Groups are ignored, so `(x)` and `x` compare equal.
func sourceSameExpr(a, b AstExpr) bool {
	a, b = sourceUnwrapGroup(a), sourceUnwrapGroup(b)

	switch av := a.(type) {
	case *AstExprConstantBool:
		bv, ok := b.(*AstExprConstantBool)

		return ok && av.Value == bv.Value
	case *AstExprConstantInteger:
		bv, ok := b.(*AstExprConstantInteger)

		return ok && av.Value == bv.Value
	case *AstExprConstantNil:
		_, ok := b.(*AstExprConstantNil)

		return ok
	case *AstExprConstantNumber:
		bv, ok := b.(*AstExprConstantNumber)

		return ok && av.Value == bv.Value
	case *AstExprConstantString:
		bv, ok := b.(*AstExprConstantString)

		return ok && av.Value == bv.Value
	case *AstExprGlobal:
		bv, ok := b.(*AstExprGlobal)

		return ok && av.Name == bv.Name
	case *AstExprIndexExpr:
		bv, ok := b.(*AstExprIndexExpr)

		return ok && sourceSameExpr(av.Expr, bv.Expr) && sourceSameExpr(av.Index, bv.Index)
	case *AstExprIndexName:
		bv, ok := b.(*AstExprIndexName)

		return ok && av.Index == bv.Index && av.Op == bv.Op && sourceSameExpr(av.Expr, bv.Expr)
	case *AstExprLocal:
		bv, ok := b.(*AstExprLocal)

		return ok && sourceSameLocal(av.Local, bv.Local)
	case AstExprConstantBool:
		bv, ok := b.(AstExprConstantBool)

		return ok && av.Value == bv.Value
	case AstExprConstantInteger:
		bv, ok := b.(AstExprConstantInteger)

		return ok && av.Value == bv.Value
	case AstExprConstantNil:
		_, ok := b.(AstExprConstantNil)

		return ok
	case AstExprConstantNumber:
		bv, ok := b.(AstExprConstantNumber)

		return ok && av.Value == bv.Value
	case AstExprConstantString:
		bv, ok := b.(AstExprConstantString)

		return ok && av.Value == bv.Value
	case AstExprGlobal:
		bv, ok := b.(AstExprGlobal)

		return ok && av.Name == bv.Name
	case AstExprIndexExpr:
		bv, ok := b.(AstExprIndexExpr)

		return ok && sourceSameExpr(av.Expr, bv.Expr) && sourceSameExpr(av.Index, bv.Index)
	case AstExprIndexName:
		bv, ok := b.(AstExprIndexName)

		return ok && av.Index == bv.Index && av.Op == bv.Op && sourceSameExpr(av.Expr, bv.Expr)
	case AstExprLocal:
		bv, ok := b.(AstExprLocal)

		return ok && sourceSameLocal(av.Local, bv.Local)
	}

	return false
}

// sourceCompoundAssign converts `target = target op value` into a compound assignment when doing so cannot change behaviour.
func sourceCompoundAssign(target, value AstExpr) (AstStatCompoundAssign, bool) {
	var bin AstExprBinary

	switch v := sourceUnwrapGroup(value).(type) {
	case *AstExprBinary:
		bin = *v
	case AstExprBinary:
		bin = v
	default:
		return AstStatCompoundAssign{}, false
	}

	op, ok := sourceCompoundOp(BinaryOp(bin.Op))
	if !ok || !sourceSameExpr(target, bin.Left) || !sourceSafeCompoundTarget(target) {
		return AstStatCompoundAssign{}, false
	}

	return AstStatCompoundAssign{
		Op: op,
		Var: target,
		Value: bin.Right,
	}, true
}

// unwrapOptionalGroup unwraps parentheses around typ, reporting the members and operator when they reveal a union or intersection.
func unwrapOptionalGroup(typ AstType) ([]AstType, string, bool) {
	for {
		switch t := typ.(type) {
		case *AstTypeGroup:
			typ = t.Type
			continue
		case AstTypeGroup:
			typ = t.Type
			continue
		}

		break
	}

	switch t := typ.(type) {
	case *AstTypeIntersection:
		return t.Types, "&", true
	case *AstTypeUnion:
		return t.Types, "|", true
	case AstTypeIntersection:
		return t.Types, "&", true
	case AstTypeUnion:
		return t.Types, "|", true
	}

	return nil, "", false
}

// writeAnnotation writes `: annotation`, putting a multi-line annotation on its own indented lines, unless it opens a block such as a table type.
func writeAnnotation(b *strings.Builder, annotation string) {
	if strings.Contains(annotation, "\n") && !sourceTypeStartsInline(annotation) {
		b.WriteString(":\n")
		b.WriteString(sourceIndent(annotation, 1))

		return
	}

	b.WriteString(": ")
	b.WriteString(annotation)
}

// writeByteEscape writes a decimal escape for value[i], padding it to three digits when the next byte is a digit so that it isn't absorbed into the escape.
func writeByteEscape(b *strings.Builder, value string, i int) {
	if i+1 < len(value) && value[i+1] >= '0' && value[i+1] <= '9' {
		fmt.Fprintf(b, "\\%03d", value[i])
		return
	}

	fmt.Fprintf(b, "\\%d", value[i])
}

// sourceInterpStringPart escapes a raw segment of an interpolated string.
func sourceInterpStringPart(s string) string {
	var b strings.Builder

	for i := 0; i < len(s); {
		ch := s[i]

		// valid UTF-8 sequences are kept as-is, invalid bytes are escaped
		if ch >= 0x80 {
			r, size := utf8.DecodeRuneInString(s[i:])
			if r == utf8.RuneError && size <= 1 {
				writeByteEscape(&b, s, i)

				i++

				continue
			}

			b.WriteString(s[i : i+size])

			i += size

			continue
		}

		switch ch {
		case '\\':
			b.WriteString(`\\`)
		case '`':
			b.WriteString("\\`")
		case '{':
			b.WriteString("\\{")
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if ch < 0x20 || ch == 0x7f {
				writeByteEscape(&b, s, i)
			} else {
				b.WriteByte(ch)
			}
		}

		i++
	}

	return b.String()
}

// sourceString renders a string literal in the requested quote style, falling back to a safer representation when needed.
func sourceString(value string, style QuoteStyle) string {
	// long strings are avoided when they contain newlines: a multi-line literal can't be re-indented without changing its value. They can't escape bytes either, so invalid UTF-8 falls back to a quoted string.
	if style == QuoteStyle_QuotedRaw && !strings.ContainsAny(value, "\r\n") && utf8.ValidString(value) {
		return sourceLongString(value)
	}

	quote := byte('"')

	if style == QuoteStyle_QuotedSingle {
		quote = '\''
	}

	// if the value contains the preferred quote but not the other one, switch
	other := byte('"')

	if quote == '"' {
		other = '\''
	}

	if strings.IndexByte(value, quote) >= 0 && strings.IndexByte(value, other) < 0 {
		quote = other
	}

	var b strings.Builder

	b.WriteByte(quote)

	for i := 0; i < len(value); {
		ch := value[i]

		// valid UTF-8 sequences are kept as-is, invalid bytes are escaped
		if ch >= 0x80 {
			r, size := utf8.DecodeRuneInString(value[i:])
			if r == utf8.RuneError && size <= 1 {
				writeByteEscape(&b, value, i)

				i++

				continue
			}

			b.WriteString(value[i : i+size])

			i += size

			continue
		}

		switch ch {
		case '\\':
			b.WriteString(`\\`)
		case quote:
			b.WriteByte('\\')
			b.WriteByte(quote)
		case '\a':
			b.WriteString(`\a`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\v':
			b.WriteString(`\v`)
		default:
			if ch < 0x20 || ch == 0x7f {
				writeByteEscape(&b, value, i)
			} else {
				b.WriteByte(ch)
			}
		}

		i++
	}

	b.WriteByte(quote)

	return b.String()
}

func (n AstExprConstantString) Source() string {
	// a raw string stays raw only when its value spans lines, since a quoted string can hold any value. Every other string is quoted.
	if n.QuoteStyle == QuoteStyle_QuotedRaw && sourceCanSpanLines(n.Value) {
		return sourceLongStringMarked(n.Value)
	}

	return sourceString(n.Value, QuoteStyle_QuotedSimple)
}

func (n AstTypeSingletonString) Source() string {
	return sourceString(n.Value, QuoteStyle_QuotedSimple)
}

// sourceStat renders a statement, preserving a trailing semicolon when the source had one (semicolons can be semantically significant).
func sourceStat(stat AstStat) string {
	s := stat.Source()

	if sourceHasSemicolon(stat) {
		s += ";"
	}

	return s
}

// sourceStatList renders statements separated by newlines, interleaving the block's comments in their original positions: leading comments stay above the statement they precede and trailing comments stay on the same line.
func sourceStatList(stats []AstStat, comments []Comment) string {
	return sourceStatListSorted(stats, comments, false)
}

// sourceStatListSorted renders a statement list. When root is set (the top-level chunk), the directives, services, requires and remaining code sections (ordered beforehand by formatAST) are separated by blank lines.
func sourceStatListSorted(stats []AstStat, comments []Comment, root bool) string {
	units := sourceStatUnits(stats, comments)

	if !root {
		return renderScopedUnits(units)
	}

	return renderRoot(units)
}

// renderUnits renders units as newline-separated lines, with each unit's leading comments above its statement and trailing comments on the same line.
func renderUnits(units []sourceStatUnit) string {
	var lines []string

	for _, unit := range units {
		lines = append(lines, unitLines(unit)...)
	}

	return strings.Join(lines, "\n")
}

// renderScopedUnits renders a scope's units, giving each block statement (`if`/`for`/`while`/`repeat`/`do`) its own paragraph: consecutive non-block statements stay grouped, and groups are joined by a single blank line. Function declarations are blocks too, so they are set off as before. Top-level sections share this layout. A comment attached to the top of a unit stays with it, so the blank line lands above that comment.
func renderScopedUnits(units []sourceStatUnit) string {
	var (
		blocks []string
		run []sourceStatUnit
	)

	flush := func() {
		if len(run) > 0 {
			blocks = append(blocks, renderUnits(run))
			run = nil
		}
	}

	for _, unit := range units {
		if unit.stat == nil {
			// A trailing comment with no statement stays glued to the preceding code.
			flush()

			if len(blocks) > 0 {
				blocks[len(blocks)-1] += "\n" + renderUnits([]sourceStatUnit{unit})
			} else {
				run = append(run, unit)
			}

			continue
		}

		if isFunctionDecl(unit.stat) || sourceIsBlock(unit.stat) {
			flush()

			blocks = append(blocks, renderUnits([]sourceStatUnit{unit}))

			continue
		}

		run = append(run, unit)
	}

	flush()

	return strings.Join(blocks, "\n\n")
}

// unitLines renders a single unit's lines.
func unitLines(unit sourceStatUnit) []string {
	lines := make([]string, 0, len(unit.leading)+1)

	for _, c := range unit.leading {
		lines = append(lines, sourceComment(c))
	}

	if unit.stat == nil {
		return lines
	}

	var src strings.Builder

	src.WriteString(sourceStat(unit.stat))

	for _, c := range unit.trailing {
		src.WriteString(" " + sourceComment(c))
	}

	return append(lines, src.String())
}

// renderRoot renders the top-level chunk, separating each present section (directives, services, requires and the remaining code, ordered beforehand by formatAST) with a blank line.
func renderRoot(units []sourceStatUnit) string {
	serviceEnd := serviceSectionEnd(units)
	requireEnd := serviceEnd

	for requireEnd < len(units) {
		if _, _, ok := requireDeclaration(units[requireEnd].stat); !ok {
			break
		}

		requireEnd++
	}

	// the leading comments form their own section when they hold a directive, or when a sorted section follows them, so they aren't glued to the first declaration
	var header []Comment

	if len(units) > 0 && len(units[0].leading) > 0 && (hasDirective(units[0].leading) || serviceEnd > 0 || requireEnd > 0) {
		header = units[0].leading
		units[0].leading = nil
	}

	// the first declaration may carry its own comments; fold them into the header so reformatting the result doesn't reclassify them
	if header != nil && len(units) > 0 && len(units[0].leading) > 0 {
		header = append(header, units[0].leading...)
		units[0].leading = nil
	}

	var blocks []string

	appendBlock := func(u []sourceStatUnit) {
		if s := renderScopedUnits(u); s != "" {
			blocks = append(blocks, s)
		}
	}

	if header != nil {
		blocks = append(blocks, renderUnits([]sourceStatUnit{
			{
				leading: header,
			},
		}))
	}

	appendBlock(units[:serviceEnd])
	appendBlock(units[serviceEnd:requireEnd])
	appendBlock(units[requireEnd:])

	return strings.Join(blocks, "\n\n")
}

// sourceBlockBody renders a block's statements indented one level, preceded by a newline. Empty blocks render as an empty string.
func sourceBlockBody(body AstStatBlock) string {
	s := sourceStatList(body.Body, body.Comments)
	if s == "" {
		return ""
	}

	return "\n" + sourceIndent(s, 1)
}

// requireDeclaration returns the sort key of a `local X = require "..."` (or instance path) declaration, whether the require is a string, and whether stat is a require declaration at all. String requires sort before instance-path ones; within a group the key is the filename or the rendered instance path.
func requireDeclaration(stat AstStat) (key string, isString, ok bool) {
	decl := asStatLocal(stat)
	if decl == nil || len(decl.Vars) != 1 || len(decl.Values) != 1 {
		return "", false, false
	}

	call := asExprCall(decl.Values[0])
	if call == nil || len(call.Args) != 1 {
		return "", false, false
	}

	if fn := asExprGlobal(call.Func); fn == nil || fn.Name != "require" {
		return "", false, false
	}

	arg := sourceUnwrapExpr(call.Args[0])

	if str := asExprConstantString(arg); str != nil {
		return str.Value, true, true
	}

	return arg.Source(), false, true
}

// sourceExpr renders expr in a context requiring at least minPrec. When expand is true the expression sits where a bare call or `...` would expand to multiple values, so parentheses around one are kept. Groups are dropped when they affect neither operator precedence nor the number of values.
func sourceExpr(expr AstExpr, minPrec int, expand bool) string {
	var group *AstExprGroup

	switch e := expr.(type) {
	case *AstExprGroup:
		group = e
	case AstExprGroup:
		group = &e
	}

	if group != nil {
		inner := group.Expr

		// a group around a call or `...` truncates it to a single value
		if expand && sourceExprExpands(inner) {
			return sourceParens(inner, sourceExpr(inner, 0, false))
		}

		return sourceExpr(inner, minPrec, expand)
	}

	s := expr.Source()

	// a cast is written bare only where a whole expression is. As an operand, its type would run into the operator after it, as in `x :: number < 0`, so it is wrapped
	if sourceExprPrecedence(expr) < minPrec || minPrec > 0 && sourceIsTypeAssertion(expr) {
		return sourceParens(expr, s)
	}

	return s
}

// sourceExprPrec renders expr in a single-value context requiring at least minPrec.
func sourceExprPrec(expr AstExpr, minPrec int) string {
	return sourceExpr(expr, minPrec, false)
}

// sourceExprPostfix renders an expression used as the base of a postfix operation. Unlike other primary expressions, literals, tables, functions and `...` can't be indexed or called without parentheses.
func sourceExprPostfix(expr AstExpr) string {
	var inner AstExpr

	switch e := expr.(type) {
	case *AstExprGroup:
		inner = e.Expr
	case AstExprGroup:
		inner = e.Expr
	}

	if inner != nil {
		if unwrapped := sourceUnwrapGroup(inner); !sourcePostfixBase(unwrapped) {
			return sourceParens(unwrapped, sourceExprPrec(unwrapped, 0))
		}
	}

	return sourceExprPrec(expr, precPrimary)
}

// sourceExprList renders comma-separated expressions, allowing the last one to expand into multiple values.
func sourceExprList(exprs []AstExpr) string {
	parts := make([]string, len(exprs))

	for i, expr := range exprs {
		parts[i] = sourceExpr(expr, 0, i == len(exprs)-1)
	}

	return strings.Join(parts, ", ")
}

// sourceExprListLines renders comma-separated expressions one per line, for a list that has to break.
func sourceExprListLines(exprs []AstExpr) string {
	parts := make([]string, len(exprs))

	for i, expr := range exprs {
		parts[i] = sourceExpr(expr, 0, i == len(exprs)-1)
	}

	return strings.Join(parts, ",\n")
}

// sourceTypeOrPackList renders comma-separated types/type packs.
func sourceTypeOrPackList(items []AstTypeOrPack) string {
	parts := make([]string, len(items))

	for i, item := range items {
		parts[i] = item.Source()
	}

	return strings.Join(parts, ", ")
}

// sourceGenerics renders a generic list, e.g. `T, U..., V = string`.
func sourceGenerics(generics []AstGenericType, packs []AstGenericTypePack) string {
	parts := make([]string, 0, len(generics)+len(packs))

	for _, generic := range generics {
		parts = append(parts, generic.Source())
	}

	for _, pack := range packs {
		parts = append(parts, pack.Source())
	}

	return strings.Join(parts, ", ")
}

// sourceAttrs renders attributes followed by newlines, or "" when there are none.
func sourceAttrs(attrs []AstAttr) string {
	if len(attrs) == 0 {
		return ""
	}

	var b strings.Builder

	for _, attr := range attrs {
		b.WriteString(attr.Source())
		b.WriteByte('\n')
	}

	return b.String()
}

// writeIfBranch writes an if-expression branch value on its own indented line, like an if statement body.
func writeIfBranch(b *strings.Builder, expr AstExpr) {
	b.WriteByte('\n')

	if expr == nil {
		b.WriteString(sourceIndent("nil", 1))
		return
	}

	b.WriteString(sourceIndent(sourceExprPrec(expr, 0), 1))
}

// writeAssignedValue writes ` = values`, putting if-expressions on their own indented lines.
func writeAssignedValue(b *strings.Builder, exprs []AstExpr) {
	value := sourceExprList(exprs)

	if sourceHasIfExpr(exprs) {
		b.WriteString(" =\n")
		b.WriteString(sourceIndent(value, 1))

		return
	}

	b.WriteString(" = ")
	b.WriteString(value)
}

// sourceVarargAnnotation renders a vararg annotation. The parser wraps parameter vararg annotations in a variadic type pack, but the `...` is already written as part of the parameter list.
func sourceVarargAnnotation(pack AstTypePack) string {
	switch p := pack.(type) {
	case *AstTypePackVariadic:
		return p.VariadicType.Source()
	case AstTypePackVariadic:
		return p.VariadicType.Source()
	}

	return pack.Source()
}

func sourceDeclareParams(params AstTypeList, names []AstArgumentName, vararg bool) string {
	parts := make([]string, 0, len(params.Types)+1)

	for i, param := range params.Types {
		p := param.Source()

		if i < len(names) && names[i].Name != "" {
			p = names[i].Name + ": " + p
		}

		parts = append(parts, p)
	}

	if vararg {
		p := "..."

		if params.TailType != nil {
			p += ": " + sourceVarargAnnotation(*params.TailType)
		}

		parts = append(parts, p)
	} else if params.TailType != nil {
		parts = append(parts, (*params.TailType).Source())
	}

	return strings.Join(parts, ", ")
}

// writeTypeAnnotation writes `: type`, putting a multi-line type on its own indented lines.
func writeTypeAnnotation(b *strings.Builder, annotation AstType) {
	if annotation == nil {
		return
	}

	writeAnnotation(b, annotation.Source())
}

// sourceTableItem renders a table item, allowing the value of a trailing list item to expand into multiple values.
func sourceTableItem(item AstExprTableItem, expand bool) string {
	if item.Key == nil {
		return sourceExpr(item.Value, 0, expand)
	}

	value := sourceExpr(item.Value, 0, expand)

	switch item.Kind {
	case General:
		// a string key that's a valid identifier can use the record form
		if key, ok := sourceRecordKey(*item.Key); ok {
			return key + " = " + value
		}

		return "[" + sourceExprPrec(*item.Key, 0) + "] = " + value
	case Record:
		if key, ok := (*item.Key).(AstExprConstantString); ok {
			return key.Value + " = " + value
		}

		return sourceExprPrec(*item.Key, 0) + " = " + value
	}

	return value
}

// sourceTableItemsInline renders a table's items on one line, each keeping the separator written after it. The last item has none.
func sourceTableItemsInline(items []AstExprTableItem) string {
	parts := make([]string, len(items))

	for i, item := range items {
		parts[i] = sourceTableItem(item, i == len(items)-1 && item.Kind == List)

		if i < len(items)-1 {
			parts[i] += sourceInlineSeparator(item.Separator)
		}
	}

	return strings.Join(parts, " ")
}

// sourceTableItems renders a table's items with their comments, one per line, each item followed by a comma. An item followed by a semicolon keeps the next item on its line, unless a comment comes between them.
func sourceTableItems(items []AstExprTableItem, comments []Comment) string {
	var (
		lines []string
		ci int
		joinNext bool
	)

	for i, item := range items {
		start := sourceTableItemStart(item)
		end := sourceTableItemEnd(item)
		last := i == len(items)-1

		// comments that start before this item go on their own line
		before := ci

		for ci < len(comments) && !comments[ci].Location.Begin.After(start) {
			lines = append(lines, sourceComment(comments[ci]))
			ci++
		}

		// a comment before the item means it cannot join the line before it
		joins := joinNext && ci == before
		sep := ","

		if item.Separator == SemicolonSeparator && !last {
			sep = ";"
		}

		var src strings.Builder

		src.WriteString(sourceTableItem(item, last && item.Kind == List) + sep)

		// comments on the same line as the end of the item stay there
		var trailing bool

		for ci < len(comments) && comments[ci].Location.Begin.Line == end.Line && (last || comments[ci].Location.Begin.Before(sourceTableItemStart(items[i+1]))) {
			src.WriteString(" " + sourceComment(comments[ci]))

			ci++
			trailing = true
		}

		// the item joins the line of the item before it, when that one ends with a semicolon and no comment came between them
		if joins {
			lines[len(lines)-1] += " " + src.String()
		} else {
			lines = append(lines, src.String())
		}

		joinNext = item.Separator == SemicolonSeparator && !last && !trailing
	}

	// comments after the last item
	for ci < len(comments) {
		lines = append(lines, sourceComment(comments[ci]))
		ci++
	}

	return strings.Join(lines, "\n")
}

// sourceUnionIntersection renders union and intersection types. Types are always split across multiple lines, one per line, each prefixed by op.
// splitMultilineTypes, set by -leading-symbol, splits a union or intersection that is over several lines in the source, with a leading symbol.
var splitMultilineTypes bool

// sourceSplitsOperands reports whether a union or intersection is split onto several lines, one operand to a line. It is when its source had a leading symbol, or, with -leading-symbol, when it spans several lines.
func sourceSplitsOperands(leading bool, loc *NodeLoc) bool {
	if leading {
		return true
	}

	return splitMultilineTypes && loc != nil && loc.Location.Begin.Line != loc.Location.End.Line
}

// sourceUnionIntersection renders the operands of a union or intersection, on one line unless split is set.
func sourceUnionIntersection(types []AstType, op string, split bool) string {
	var (
		nonOptional []AstType
		seenOptional bool
	)

	for _, typ := range types {
		if _, ok := typ.(AstTypeOptional); ok {
			seenOptional = true
			continue
		}

		nonOptional = append(nonOptional, typ)
	}

	if len(nonOptional) == 0 {
		return "?"
	}

	parts := make([]string, len(nonOptional))

	for i, typ := range nonOptional {
		parts[i] = typ.Source()
	}

	if len(nonOptional) == 1 {
		if seenOptional {
			// `(A | B)?` is the same type as `A | B?`, so a parenthesised union formats without the parentheses and converges with the bare form. Intersections keep theirs: `&` mixed with the `nil` the marker stands for would be rejected.
			if inner, innerOp, ok := unwrapOptionalGroup(nonOptional[0]); ok && innerOp == "|" {
				return sourceUnionIntersection(append(inner, AstTypeOptional{}), innerOp, split)
			}

			return parts[0] + "?"
		}

		return parts[0]
	}

	// on one line, a union takes its trailing ? on its last part, so `(A | B)?` is written `A | B?`. Intersections, and a union whose last part is a function type, keep the split form for the ?.
	_, lastIsFunction := nonOptional[len(nonOptional)-1].(AstTypeFunction)

	if !split && (!seenOptional || (op == "|" && !lastIsFunction)) {
		inline := strings.Join(parts, " "+op+" ")

		if seenOptional {
			return inline + "?"
		}

		return inline
	}

	var b strings.Builder

	for i, part := range parts {
		if i > 0 {
			b.WriteByte('\n')
		}

		b.WriteString(op)
		b.WriteByte(' ')
		b.WriteString(part)
	}

	if seenOptional {
		// A trailing `?` stands for `| nil`, so it can only stand alone in a union; intersections keep their parentheses.
		if op == "|" {
			return b.String() + "\n?"
		}

		return "(\n" + sourceIndent(b.String(), 1) + "\n)?"
	}

	return b.String()
}

// sourceLogicalChain renders an `and` chain that starts with `true`, or an `or` chain that starts with `false`, with each operand on a line of its own and the operator leading the line. It reports false for any other expression, which renders on one line.
func sourceLogicalChain(n AstExprBinary) (string, bool) {
	op := BinaryOp(n.Op)
	operands := sourceChainOperands(n, n.Op)

	// `and` starts with true, which does not change it; `or` starts with false, which does not change it either
	startsWithConstant := sourceIsBoolConstant(operands[0], op == BinaryOp_And)
	if multiline := splitMultilineLogical && len(operands) > 2 && n.NodeLoc != nil && n.Location.Begin.Line != n.Location.End.Line; !startsWithConstant && !multiline {
		return "", false
	}

	leftMin, rightMin := sourceBinaryMins(op)
	var first string

	if startsWithConstant {
		first = sourceBinaryOperand(operands[0], leftMin, true, op)
		operands = operands[1:]
	} else {
		// a chain that is already on several lines gets a leading true for and, or false for or, which does not change its value
		first = "true"

		if op == BinaryOp_Or {
			first = "false"
		}
	}

	rest := make([]string, 0, len(operands))

	for _, operand := range operands {
		rest = append(rest, sourceBinaryOp(op)+" "+sourceBinaryOperand(operand, rightMin, false, op))
	}

	return first + "\n" + sourceIndent(strings.Join(rest, "\n"), 1), true
}

// sourceBinaryInline renders a binary expression on one line.
func sourceBinaryInline(n AstExprBinary) string {
	op := BinaryOp(n.Op)
	leftMin, rightMin := sourceBinaryMins(op)
	left := sourceBinaryOperand(n.Left, leftMin, true, op)
	right := sourceBinaryOperand(n.Right, rightMin, false, op)

	return left + " " + sourceBinaryOp(op) + " " + right
}

// sourceIsComparison reports whether op is a comparison: ==, ~=, <, <=, > or >=.
func sourceIsComparison(op BinaryOp) bool {
	switch op {
	case BinaryOp_CompareEq, BinaryOp_CompareNe, BinaryOp_CompareLt, BinaryOp_CompareLe, BinaryOp_CompareGt, BinaryOp_CompareGe:
		return true
	}

	return false
}

// sourceEndsInCast reports whether expr is written with a bare cast at its end, as the last operand of its right side.
func sourceEndsInCast(expr AstExpr) bool {
	inner := sourceUnwrapGroup(expr)
	if sourceIsTypeAssertion(inner) {
		return true
	}

	var bin AstExprBinary

	switch e := inner.(type) {
	case *AstExprBinary:
		bin = *e
	case AstExprBinary:
		bin = e
	default:
		return false
	}

	// a right operand in parentheses closes off its cast
	_, rightMin := sourceBinaryMins(BinaryOp(bin.Op))

	return sourceExprPrecedence(sourceUnwrapGroup(bin.Right)) >= rightMin && sourceEndsInCast(bin.Right)
}

// sourceBinaryOperand renders an operand of a binary expression on one line. Only a chain at the top of an expression is split, so an operand is never.
func sourceBinaryOperand(expr AstExpr, minPrec int, left bool, op BinaryOp) string {
	inner := sourceUnwrapGroup(expr)

	// a cast ends where its type does, and the operator after it binds to the cast. Only a < after a type is a problem: the type parser reads it as type arguments, so a cast that is the left operand of < is wrapped.
	if sourceIsTypeAssertion(inner) {
		if left && op == BinaryOp_CompareLt {
			return sourceParens(inner, inner.Source())
		}

		return inner.Source()
	}

	var bin AstExprBinary

	switch e := inner.(type) {
	case *AstExprBinary:
		bin = *e
	case AstExprBinary:
		bin = e
	default:
		return sourceExpr(expr, minPrec, false)
	}

	// the linter flags two comparisons in a row without parentheses, so a comparison under a comparison is wrapped
	if sourceIsComparison(op) && sourceIsComparison(BinaryOp(bin.Op)) {
		return sourceParens(inner, sourceBinaryInline(bin))
	}

	s := sourceBinaryInline(bin)

	// a cast at the end of the left operand of < runs into it, like a cast that is the whole operand
	if sourceExprPrecedence(inner) < minPrec || left && op == BinaryOp_CompareLt && sourceEndsInCast(inner) {
		return sourceParens(inner, s)
	}

	return s
}

// -------------------------------------------------------------------------------- -- LOCALS, GENERICS AND ATTRIBUTES --------------------------------------------------------------------------------

func (n AstAttr) Source() string {
	name := n.Type

	if n.Name != nil {
		name = *n.Name
	}

	if len(n.Args) > 0 {
		return "@[" + name + "(" + sourceExprList(n.Args) + ")]"
	}

	return "@" + name
}

func (n AstGenericType) Source() string {
	s := n.Name

	if n.DefaultValue != nil {
		s += " = " + (*n.DefaultValue).Source()
	}

	return s
}

func (n AstGenericTypePack) Source() string {
	s := n.Name + "..."

	if n.DefaultValue != nil {
		s += " = " + (*n.DefaultValue).Source()
	}

	return s
}

// Source renders a binding, i.e. `name` or `name: type`.
func (n AstLocal) Source() string {
	var b strings.Builder

	b.WriteString(n.Name)
	writeTypeAnnotation(&b, n.Annotation)

	return b.String()
}
