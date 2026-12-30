package main

import (
	"fmt"
	"strings"

	"github.com/Heliodex/coputer/ast/lex"
)

type (
	// TableSeparator is the separator written after a table item or a type table entry: nothing, a comma, or a semicolon.
	TableSeparator uint8

	AstArgumentName struct {
		Name string
		Location lex.Location
	}

	// --------------------------------------------------------------------------------
	// -- AST NODE UNION TYPE
	// --------------------------------------------------------------------------------

	// Union type representing all possible AST nodes that can be stored in the CST map.
	// This includes statements, expressions, types, locals, and various helper nodes.
	AstNode interface {
		// Minify renders the node as compact Luau code.
		Minify() string
		// Source renders the node as formatted Luau code.
		Source() string
		String() string
		isAstNode()
	}

	// --------------------------------------------------------------------------------
	// -- EXPRESSION UNION TYPES
	// --------------------------------------------------------------------------------

	// Union type representing all possible expression nodes in the AST.
	// Expressions are constructs that evaluate to a value.
	AstExpr interface {
		AstNode
		GetLocation() lex.Location
		isAstExpr()
	}

	AstExprConstantNumberOrError interface {
		AstExpr
		isAstExprConstantNumberOrError()
	}

	AstExprConstantStringOrError interface {
		AstExpr
		isAstExprConstantStringOrError()
	}

	AstExprInterpStringOrError interface {
		AstExpr
		isAstExprInterpStringOrError()
	}

	AstExprLocalOrGlobalOrError interface {
		AstExpr
		isAstExprLocalOrGlobalOrError()
	}

	// --------------------------------------------------------------------------------
	// -- STATEMENT UNION TYPES
	// --------------------------------------------------------------------------------

	// Union type representing all possible statement nodes in the AST.
	// Statements are constructs that perform actions but don't produce values.
	AstStat interface {
		AstNode
		GetLocation() lex.Location
		SetHasSemicolon()
		SetLocation(loc lex.Location)
		isAstStat()
	}

	AstStatBreakOrError interface {
		AstStat
		isAstStatBreakOrError()
	}

	AstStatContinueOrError interface {
		AstStat
		isAstStatContinueOrError()
	}

	// extra bonus
	AstStatForOrForIn interface {
		AstStat
		isAstStatForOrForIn()
	}

	AstStatTypeAliasOrTypeFunction interface {
		AstStat
		isAstStatTypeAliasOrTypeFunction()
	}

	// --------------------------------------------------------------------------------
	// -- TYPE ANNOTATION UNION TYPES
	// --------------------------------------------------------------------------------

	// Union type representing all possible type annotation nodes.
	// Type annotations specify the expected types of values in Luau's type system.
	AstType interface {
		AstNode
		// isAstNodePack() 😭
		GetLocation() lex.Location
		isAstType()
	}

	AstDeclaredExternTypeProperty struct {
		Location lex.Location
		Name lex.AstName
		NameLocation lex.Location
		Ty AstType
		IsMethod bool
	}

	AstTableIndexer struct {
		Location lex.Location
		IndexType, ResultType AstType
		Access string
		AccessLocation *lex.Location
		// Separator is the separator written after the indexer. The last entry of a type table may have none.
		Separator TableSeparator
	}

	// --------------------------------------------------------------------------------
	// -- TYPE PACK UNION TYPES
	// --------------------------------------------------------------------------------

	// Union type representing all possible type pack nodes.
	// Type packs represent multiple types, used for function return types and variadic arguments.
	AstTypePack interface {
		AstNode
		GetLocation() lex.Location
	}

	AstTypeList struct {
		Types []AstType
		TailType *AstTypePack
	}

	AstTypeOrPack struct {
		Type *AstType
		Pack *AstTypePack
	}

	// bonus round
	AstTypePackVariadicOrGeneric interface {
		AstTypePack
		isAstTypePackVariadicOrGeneric()
	}

	ExprTableItemKind uint8

	// base for every node
	NodeLoc struct {
		Location lex.Location
	}

	// node types (ok, real ast now)
	AstAttr struct {
		*NodeLoc

		Type string
		Args []AstExpr
		Name *string
	}

	AstExprBinary struct {
		*NodeLoc

		Op int
		Left, Right AstExpr
	}

	AstExprCall struct {
		*NodeLoc

		Func AstExpr
		Args []AstExpr
		Self bool
		ArgLocation lex.Location
		TypeArguments *[]AstTypeOrPack
	}

	AstExprConstantBool struct {
		*NodeLoc

		Value bool
	}

	AstExprConstantNil struct {
		*NodeLoc
	}

	AstExprConstantNumber struct {
		*NodeLoc

		Value float64
		ParseResult NumberParseResult
	}

	AstExprConstantString struct {
		*NodeLoc

		Value string
		QuoteStyle QuoteStyle
	}

	AstExprError struct {
		*NodeLoc

		Expressions []AstExpr
		MessageIndex int
	}

	AstExprGlobal struct {
		*NodeLoc

		Name string
	}

	AstExprGroup struct {
		*NodeLoc

		Expr AstExpr
	}

	AstExprIndexExpr struct {
		*NodeLoc

		Expr, Index AstExpr
	}

	AstExprIndexName struct {
		*NodeLoc

		Expr AstExpr
		Index string
		IndexLocation lex.Location
		OpPosition lex.Position
		Op rune
	}

	AstExprInstantiate struct {
		*NodeLoc

		Expr AstExpr
		TypeArguments []AstTypeOrPack
	}

	AstExprInterpString struct {
		*NodeLoc

		Strings []string
		Expressions []AstExpr
	}

	AstExprTableItem struct {
		*NodeLoc

		Kind ExprTableItemKind
		Key *AstExpr
		Value AstExpr
		// Separator is the separator written after the item. The last item of a table may have none.
		Separator TableSeparator
	}

	AstExprTypeAssertion struct {
		*NodeLoc

		Expr AstExpr
		Annotation AstType
	}

	AstExprUnary struct {
		*NodeLoc

		Op UnaryOp
		Expr AstExpr
	}

	AstExprVarargs struct {
		*NodeLoc
	}

	AstGenericType struct {
		*NodeLoc

		Name string
		DefaultValue *AstType
	}

	AstGenericTypePack struct {
		*NodeLoc

		Name string
		DefaultValue *AstTypePack
	}

	AstLocal struct {
		*NodeLoc

		Name string
		Shadow *AstLocal
		FunctionDepth, LoopDepth int
		Annotation AstType
		IsConst, IsExported bool
	}

	AstExprIfElse struct {
		*NodeLoc

		Condition AstExpr
		HasThen bool
		TrueExpr AstExpr
		HasElse bool
		FalseExpr AstExpr
		// Active for `if local` / `if const` expressions; ConditionLocal is in scope for TrueExpr only
		ConditionLocal *AstLocal
		ConditionIsConst bool
		ConditionKeywordLocation, ConditionEqualsLocation *lex.Location
	}

	AstExprLocal struct {
		*NodeLoc

		Local AstLocal
		Upvalue bool
	}

	AstStatAssign struct {
		*NodeLoc

		Vars, Values []AstExpr
		HasSemicolon *bool
	}

	AstStatBreak struct {
		*NodeLoc

		HasSemicolon *bool
	}

	AstStatCompoundAssign struct {
		*NodeLoc

		Op BinaryOp
		Var, Value AstExpr
		HasSemicolon *bool
	}

	AstStatContinue struct {
		*NodeLoc

		HasSemicolon *bool
	}

	AstStatDeclareExternType struct {
		*NodeLoc

		Name string
		SuperName *string
		Props []AstDeclaredExternTypeProperty
		Indexer *AstTableIndexer
		HasSemicolon *bool
	}

	AstStatDeclareFunction struct {
		*NodeLoc

		Attributes []AstAttr
		Name string
		NameLocation lex.Location
		Generics []AstGenericType
		GenericPacks []AstGenericTypePack
		Params AstTypeList
		ParamNames []AstArgumentName
		Vararg bool
		VarargLocation lex.Location
		RetTypes AstTypePack
		HasSemicolon *bool
	}

	AstStatDeclareGlobal struct {
		*NodeLoc

		Name string
		NameLocation lex.Location
		Type AstType
		HasSemicolon *bool
	}

	AstStatError struct {
		*NodeLoc

		Expressions []AstExpr
		Statements []AstStat
		MessageIndex int
		HasSemicolon *bool
	}

	AstStatExpr struct {
		*NodeLoc

		Expr AstExpr
		HasSemicolon *bool
	}

	AstStatLocal struct {
		*NodeLoc

		Vars []AstLocal
		Values []AstExpr
		EqualsSignLocation *lex.Location
		IsConst, IsExported bool
		KeywordLocation *lex.Location
		HasSemicolon *bool
	}

	AstStatReturn struct {
		*NodeLoc

		List []AstExpr
		HasSemicolon *bool
	}

	AstStatTypeAlias struct {
		*NodeLoc

		Name string
		NameLocation lex.Location
		Generics []AstGenericType
		GenericPacks []AstGenericTypePack
		Type AstType
		Exported bool
		HasSemicolon *bool
	}

	AstTableProp struct {
		Name lex.AstName
		*NodeLoc

		Type AstType
		Access string
		AccessLocation *lex.Location
		// Separator is the separator written after the property. The last entry of a type table may have none.
		Separator TableSeparator
	}

	AstTypeError struct {
		*NodeLoc

		Types []AstType
		IsMissing bool
		MessageIndex int
	}

	AstTypeFunction struct {
		*NodeLoc

		Attributes []AstAttr
		Generics []AstGenericType
		GenericPacks []AstGenericTypePack
		ArgTypes AstTypeList
		ArgNames []*AstArgumentName
		ReturnTypes AstTypePack
	}

	AstTypeGroup struct {
		*NodeLoc

		Type AstType
	}

	AstTypeIntersection struct {
		*NodeLoc

		Types []AstType
		// LeadingSymbol is set when the intersection is written with a leading &.
		LeadingSymbol bool
	}

	AstTypeOptional struct {
		*NodeLoc
	}

	AstTypePackExplicit struct {
		*NodeLoc

		Types AstTypeList
		TailType *AstTypePack
	}

	AstTypePackGeneric struct {
		*NodeLoc

		GenericName string
	}

	AstTypePackVariadic struct {
		*NodeLoc

		VariadicType AstType
	}

	AstTypeReference struct {
		*NodeLoc

		HasParameterList bool
		Prefix *string
		PrefixLocation *lex.Location
		Name string
		NameLocation lex.Location
		Parameters []AstTypeOrPack
	}

	AstTypeSingletonBool struct {
		*NodeLoc

		Value bool
	}

	AstTypeSingletonString struct {
		*NodeLoc

		Value string
	}

	// lol
	AstTypeTypeof struct {
		*NodeLoc

		Expr AstExpr
	}

	AstTypeUnion struct {
		*NodeLoc

		Types []AstType
		// LeadingSymbol is set when the union is written with a leading |.
		LeadingSymbol bool
	}

	// ast
	Comment struct {
		Type lex.LexemeType
		// Content is the comment body, without the `--` or block delimiters.
		Content string
		*NodeLoc
	}

	AstExprTable struct {
		*NodeLoc

		Items []AstExprTableItem
		// Comments contains the comments lexed within this table, in source order.
		Comments []Comment
	}

	AstStatBlock struct {
		*NodeLoc

		Body []AstStat
		HasEnd bool
		HasSemicolon *bool
		// Comments contains the comments lexed within this block, in source order.
		Comments []Comment
	}

	AstExprFunction struct {
		*NodeLoc

		Attributes []AstAttr
		Generics []AstGenericType
		GenericPacks []AstGenericTypePack
		Self *AstLocal
		Args []AstLocal
		ReturnAnnotation *AstTypePack
		Vararg bool
		VarargLocation lex.Location
		VarargAnnotation *AstTypePack
		Body AstStatBlock
		FunctionDepth int
		Debugname string
		ArgLocation *lex.Location
	}

	AstStatFor struct {
		*NodeLoc

		Var *AstLocal
		From, To, Step AstExpr
		Body *AstStatBlock
		HasDo bool
		DoLocation lex.Location
		HasSemicolon *bool
	}

	AstStatForIn struct {
		*NodeLoc

		Vars []*AstLocal
		Values []AstExpr
		Body *AstStatBlock
		HasIn bool
		InLocation lex.Location
		HasDo bool
		DoLocation lex.Location
		HasSemicolon *bool
	}

	AstStatFunction struct {
		*NodeLoc

		Name AstExpr
		Func AstExprFunction
		HasSemicolon *bool
	}

	AstStatIf struct {
		*NodeLoc

		Condition AstExpr
		ThenBody AstStatBlock
		ElseBody AstStat
		ThenLocation, ElseLocation *lex.Location
		// Active for `if local` and `if const` statements
		ConditionLocal *AstLocal
		ConditionIsConst bool
		ConditionKeywordLocation, ConditionEqualsLocation *lex.Location
		HasSemicolon *bool
	}

	AstStatLocalFunction struct {
		*NodeLoc

		Name AstLocal
		Func AstExprFunction
		IsConst bool
		HasSemicolon *bool
	}

	AstStatRepeat struct {
		*NodeLoc

		Condition AstExpr
		Body *AstStatBlock
		HasUntil bool
		HasSemicolon *bool
	}

	AstStatTypeFunction struct {
		*NodeLoc

		Name string
		NameLocation lex.Location
		Body AstExprFunction
		Exported, HasErrors bool
		HasSemicolon *bool
	}

	AstStatWhile struct {
		*NodeLoc

		Condition AstExpr
		Body *AstStatBlock
		HasDo bool
		DoLocation lex.Location
		HasSemicolon *bool
	}

	AstTypeTable struct {
		*NodeLoc

		Props []AstTableProp
		Indexer *AstTableIndexer
		// Comments contains the comments lexed within this table, in source order.
		Comments []Comment
	}
)

const (
	Ext = ".luau"
	AstDir = "../test/ast"
	BenchmarkDir = "../test/benchmark"
	ConformanceDir = "../test/conformance"
	FormattingDir = "../test/formatting"
	// FormattingOutSuffix is appended to a formatting test's name to get the file containing its expected formatted output.
	FormattingOutSuffix = "_out"
)

const (
	General ExprTableItemKind = iota
	Record
	List
)

const (
	NoSeparator TableSeparator = iota
	CommaSeparator
	SemicolonSeparator
)

var (
	_ AstExpr = AstExprGroup{}
	_ AstExpr = AstExprConstantNil{}
	_ AstExpr = AstExprConstantBool{}
	_ AstExpr = AstExprConstantNumber{}
	_ AstExpr = AstExprConstantString{}
	_ AstExpr = AstExprLocal{}
	_ AstExpr = AstExprGlobal{}
	_ AstExpr = AstExprVarargs{}
	_ AstExpr = AstExprCall{}
	_ AstExpr = AstExprIndexName{}
	_ AstExpr = AstExprIndexExpr{}
	_ AstExpr = AstExprFunction{}
	_ AstExpr = AstExprTable{}
	_ AstExpr = AstExprUnary{}
	_ AstExpr = AstExprBinary{}
	_ AstExpr = AstExprTypeAssertion{}
	_ AstExpr = AstExprIfElse{}
	_ AstExpr = AstExprInterpString{}
	_ AstExpr = AstExprInstantiate{}
	_ AstExpr = AstExprError{}
	_ AstStat = &AstStatBlock{}
	_ AstStat = &AstStatIf{}
	_ AstStat = &AstStatWhile{}
	_ AstStat = &AstStatRepeat{}
	_ AstStat = &AstStatBreak{}
	_ AstStat = &AstStatContinue{}
	_ AstStat = &AstStatReturn{}
	_ AstStat = &AstStatExpr{}
	_ AstStat = &AstStatLocal{}
	_ AstStat = &AstStatFor{}
	_ AstStat = &AstStatForIn{}
	_ AstStat = &AstStatAssign{}
	_ AstStat = &AstStatCompoundAssign{}
	_ AstStat = &AstStatFunction{}
	_ AstStat = &AstStatLocalFunction{}
	_ AstStat = &AstStatTypeAlias{}
	_ AstStat = &AstStatTypeFunction{}
	_ AstStat = &AstStatDeclareGlobal{}
	_ AstStat = &AstStatDeclareFunction{}
	_ AstStat = &AstStatDeclareExternType{}
	_ AstStat = &AstStatError{}
	_ AstStatForOrForIn = &AstStatFor{}
	_ AstStatForOrForIn = &AstStatForIn{}
	_ AstStatBreakOrError = &AstStatBreak{}
	_ AstStatBreakOrError = &AstStatError{}
	_ AstStatContinueOrError = &AstStatContinue{}
	_ AstStatContinueOrError = &AstStatError{}
	_ AstStatTypeAliasOrTypeFunction = &AstStatTypeAlias{}
	_ AstStatTypeAliasOrTypeFunction = &AstStatTypeFunction{}
	_ AstExprLocalOrGlobalOrError = AstExprLocal{}
	_ AstExprLocalOrGlobalOrError = AstExprGlobal{}
	_ AstExprLocalOrGlobalOrError = AstExprError{}
	_ AstExprInterpStringOrError = AstExprInterpString{}
	_ AstExprInterpStringOrError = AstExprError{}
	_ AstExprConstantStringOrError = AstExprConstantString{}
	_ AstExprConstantStringOrError = AstExprError{}
	_ AstExprConstantNumberOrError = AstExprConstantNumber{}
	_ AstExprConstantNumberOrError = AstExprError{}
	_ AstTypePack = AstTypePackExplicit{}
	_ AstTypePack = AstTypePackGeneric{}
	_ AstTypePack = AstTypePackVariadic{}
	_ AstTypePackVariadicOrGeneric = AstTypePackGeneric{}
	_ AstTypePackVariadicOrGeneric = AstTypePackVariadic{}
	_ AstType = AstTypeReference{}
	_ AstType = AstTypeTable{}
	_ AstType = AstTypeFunction{}
	_ AstType = AstTypeTypeof{}
	_ AstType = AstTypeUnion{}
	_ AstType = AstTypeIntersection{}
	_ AstType = AstTypeSingletonBool{}
	_ AstType = AstTypeSingletonString{}
	_ AstType = AstTypeGroup{}
	_ AstType = AstTypeError{}
	_ AstType = AstTypeOptional{}
	// tru is an immutable sentinel used for HasSemicolon flags.
	tru = true
)

func (AstExprBinary) isAstExpr() {}
func (AstExprBinary) isAstNode() {}
func (AstExprCall) isAstExpr() {}
func (AstExprCall) isAstNode() {}
func (AstExprConstantBool) isAstExpr() {}
func (AstExprConstantBool) isAstNode() {}
func (AstExprConstantNil) isAstExpr() {}
func (AstExprConstantNil) isAstNode() {}
func (AstExprConstantNumber) isAstExpr() {}
func (AstExprConstantNumber) isAstExprConstantNumberOrError() {}
func (AstExprConstantNumber) isAstNode() {}
func (AstExprConstantString) isAstExpr() {}
func (AstExprConstantString) isAstExprConstantStringOrError() {}
func (AstExprConstantString) isAstNode() {}
func (AstExprError) isAstExpr() {}
func (AstExprError) isAstExprConstantNumberOrError() {}
func (AstExprError) isAstExprConstantStringOrError() {}
func (AstExprError) isAstExprInterpStringOrError() {}
func (AstExprError) isAstExprLocalOrGlobalOrError() {}
func (AstExprError) isAstNode() {}
func (AstExprFunction) isAstExpr() {}
func (AstExprFunction) isAstNode() {}
func (AstExprGlobal) isAstExpr() {}
func (AstExprGlobal) isAstExprLocalOrGlobalOrError() {}
func (AstExprGlobal) isAstNode() {}
func (AstExprGroup) isAstExpr() {}
func (AstExprGroup) isAstNode() {}
func (AstExprIfElse) isAstExpr() {}
func (AstExprIfElse) isAstNode() {}
func (AstExprIndexExpr) isAstExpr() {}
func (AstExprIndexExpr) isAstNode() {}
func (AstExprIndexName) isAstExpr() {}
func (AstExprIndexName) isAstNode() {}
func (AstExprInstantiate) isAstExpr() {}
func (AstExprInstantiate) isAstNode() {}
func (AstExprInterpString) isAstExpr() {}
func (AstExprInterpString) isAstExprInterpStringOrError() {}
func (AstExprInterpString) isAstNode() {}
func (AstExprLocal) isAstExpr() {}
func (AstExprLocal) isAstExprLocalOrGlobalOrError() {}
func (AstExprLocal) isAstNode() {}
func (AstExprTable) isAstExpr() {}
func (AstExprTable) isAstNode() {}
func (AstExprTypeAssertion) isAstExpr() {}
func (AstExprTypeAssertion) isAstNode() {}
func (AstExprUnary) isAstExpr() {}
func (AstExprUnary) isAstNode() {}
func (AstExprVarargs) isAstExpr() {}
func (AstExprVarargs) isAstNode() {}

func (a *AstStatAssign) SetHasSemicolon() {
	a.HasSemicolon = &tru
}

func (AstStatAssign) isAstNode() {}
func (AstStatAssign) isAstStat() {}

func (b *AstStatBlock) SetHasSemicolon() {
	b.HasSemicolon = &tru
}

func (AstStatBlock) isAstNode() {}
func (AstStatBlock) isAstStat() {}

func (b *AstStatBreak) SetHasSemicolon() {
	b.HasSemicolon = &tru
}

func (AstStatBreak) isAstNode() {}
func (AstStatBreak) isAstStat() {}
func (AstStatBreak) isAstStatBreakOrError() {}

func (a *AstStatCompoundAssign) SetHasSemicolon() {
	a.HasSemicolon = &tru
}

func (AstStatCompoundAssign) isAstNode() {}
func (AstStatCompoundAssign) isAstStat() {}

func (c *AstStatContinue) SetHasSemicolon() {
	c.HasSemicolon = &tru
}

func (AstStatContinue) isAstNode() {}
func (AstStatContinue) isAstStat() {}
func (AstStatContinue) isAstStatContinueOrError() {}

func (t *AstStatDeclareExternType) SetHasSemicolon() {
	t.HasSemicolon = &tru
}

func (AstStatDeclareExternType) isAstNode() {}
func (AstStatDeclareExternType) isAstStat() {}

func (f *AstStatDeclareFunction) SetHasSemicolon() {
	f.HasSemicolon = &tru
}

func (AstStatDeclareFunction) isAstNode() {}
func (AstStatDeclareFunction) isAstStat() {}

func (g *AstStatDeclareGlobal) SetHasSemicolon() {
	g.HasSemicolon = &tru
}

func (AstStatDeclareGlobal) isAstNode() {}
func (AstStatDeclareGlobal) isAstStat() {}

func (e *AstStatError) SetHasSemicolon() {
	e.HasSemicolon = &tru
}

func (AstStatError) isAstNode() {}
func (AstStatError) isAstStat() {}
func (AstStatError) isAstStatBreakOrError() {}
func (AstStatError) isAstStatContinueOrError() {}

func (e *AstStatExpr) SetHasSemicolon() {
	e.HasSemicolon = &tru
}

func (AstStatExpr) isAstNode() {}
func (AstStatExpr) isAstStat() {}

func (f *AstStatFor) SetHasSemicolon() {
	f.HasSemicolon = &tru
}

func (AstStatFor) isAstNode() {}
func (AstStatFor) isAstStat() {}
func (AstStatFor) isAstStatForOrForIn() {}

func (i *AstStatForIn) SetHasSemicolon() {
	i.HasSemicolon = &tru
}

func (AstStatForIn) isAstNode() {}
func (AstStatForIn) isAstStat() {}
func (AstStatForIn) isAstStatForOrForIn() {}

func (f *AstStatFunction) SetHasSemicolon() {
	f.HasSemicolon = &tru
}

func (AstStatFunction) isAstNode() {}
func (AstStatFunction) isAstStat() {}

func (i *AstStatIf) SetHasSemicolon() {
	i.HasSemicolon = &tru
}

func (AstStatIf) isAstNode() {}
func (AstStatIf) isAstStat() {}

func (l *AstStatLocal) SetHasSemicolon() {
	l.HasSemicolon = &tru
}

func (AstStatLocal) isAstNode() {}
func (AstStatLocal) isAstStat() {}

func (f *AstStatLocalFunction) SetHasSemicolon() {
	f.HasSemicolon = &tru
}

func (AstStatLocalFunction) isAstNode() {}
func (AstStatLocalFunction) isAstStat() {}

func (r *AstStatRepeat) SetHasSemicolon() {
	r.HasSemicolon = &tru
}

func (AstStatRepeat) isAstNode() {}
func (AstStatRepeat) isAstStat() {}

func (r *AstStatReturn) SetHasSemicolon() {
	r.HasSemicolon = &tru
}

func (AstStatReturn) isAstNode() {}
func (AstStatReturn) isAstStat() {}

func (a *AstStatTypeAlias) SetHasSemicolon() {
	a.HasSemicolon = &tru
}

func (AstStatTypeAlias) isAstNode() {}
func (AstStatTypeAlias) isAstStat() {}
func (AstStatTypeAlias) isAstStatTypeAliasOrTypeFunction() {}

func (f *AstStatTypeFunction) SetHasSemicolon() {
	f.HasSemicolon = &tru
}

func (AstStatTypeFunction) isAstNode() {}
func (AstStatTypeFunction) isAstStat() {}
func (AstStatTypeFunction) isAstStatTypeAliasOrTypeFunction() {}

func (w *AstStatWhile) SetHasSemicolon() {
	w.HasSemicolon = &tru
}

func (AstStatWhile) isAstNode() {}
func (AstStatWhile) isAstStat() {}
func (AstTypeError) isAstNode() {}
func (AstTypeError) isAstType() {}
func (AstTypeFunction) isAstNode() {}
func (AstTypeFunction) isAstType() {}
func (AstTypeGroup) isAstNode() {}
func (AstTypeGroup) isAstType() {}
func (AstTypeIntersection) isAstNode() {}
func (AstTypeIntersection) isAstType() {}
func (AstTypeList) isAstNode() {}
func (AstTypeOptional) isAstNode() {}
func (AstTypeOptional) isAstType() {}
func (AstTypePackExplicit) isAstNode() {}
func (AstTypePackGeneric) isAstNode() {}
func (AstTypePackGeneric) isAstTypePackVariadicOrGeneric() {}
func (AstTypePackVariadic) isAstNode() {}
func (AstTypePackVariadic) isAstTypePackVariadicOrGeneric() {}
func (AstTypeReference) isAstNode() {}
func (AstTypeReference) isAstType() {}
func (AstTypeSingletonBool) isAstNode() {}
func (AstTypeSingletonBool) isAstType() {}
func (AstTypeSingletonString) isAstNode() {}
func (AstTypeSingletonString) isAstType() {}
func (AstTypeTable) isAstNode() {}
func (AstTypeTable) isAstType() {}
func (AstTypeTypeof) isAstNode() {}
func (AstTypeTypeof) isAstType() {}
func (AstTypeUnion) isAstNode() {}
func (AstTypeUnion) isAstType() {}

func (k ExprTableItemKind) String() string {
	switch k {
	case General:
		return "General"
	case Record:
		return "Record"
	case List:
		return "List"
	}

	return "Unknown"
}

func (l NodeLoc) GetLocation() lex.Location {
	return l.Location
}

func (l *NodeLoc) SetLocation(loc lex.Location) {
	l.Location = loc
}

// ast groops
func indentStart(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")

	for i, line := range lines {
		lines[i] = strings.Repeat("  ", n) + line
	}

	return strings.Join(lines, "\n")
}

// writeChild writes the label of a field, and the node in it indented below.
func writeChild(b *strings.Builder, label string, node fmt.Stringer) {
	fmt.Fprintf(b, "%s:\n%s\n", label, indentStart(node.String(), 2))
}

// writeChildren writes the label of a field, and the nodes in it indented below.
func writeChildren[T fmt.Stringer](b *strings.Builder, label string, nodes []T) {
	fmt.Fprintf(b, "%s:\n", label)

	for _, node := range nodes {
		b.WriteString(indentStart(node.String(), 2))
		b.WriteByte('\n')
	}
}

func (l *NodeLoc) String() string {
	return fmt.Sprintf("Location: %s\n", l.Location.String())
}

func (c Comment) String() string {
	var b strings.Builder

	b.WriteString("Comment\n")
	b.WriteString(c.NodeLoc.String())
	fmt.Fprintf(&b, "Type: %v\n", c.Type)

	return b.String()
}

func (a AstAttr) String() string {
	var b strings.Builder

	b.WriteString("Attr\n")
	b.WriteString(a.NodeLoc.String())
	fmt.Fprintf(&b, "Type: %q\n", a.Type)

	if len(a.Args) > 0 {
		writeChildren(&b, "Args", a.Args)
	}

	if a.Name != nil {
		fmt.Fprintf(&b, "Name: %q\n", *a.Name)
	}

	return b.String()
}

func (n AstArgumentName) String() string {
	var b strings.Builder

	b.WriteString("ArgumentName\n")
	fmt.Fprintf(&b, "Name: %q\n", n.Name)
	fmt.Fprintf(&b, "Location: %s\n", n.Location.String())

	return b.String()
}

func (n AstExprBinary) String() string {
	var b strings.Builder

	b.WriteString("ExprBinary\n")
	b.WriteString(n.NodeLoc.String())
	fmt.Fprintf(&b, "Op: %d\n", n.Op)
	writeChild(&b, "Left", n.Left)
	writeChild(&b, "Right", n.Right)

	return b.String()
}

func (c AstExprCall) String() string {
	var b strings.Builder

	b.WriteString("ExprCall\n")
	b.WriteString(c.NodeLoc.String())
	writeChild(&b, "Func", c.Func)

	if len(c.Args) > 0 {
		writeChildren(&b, "Args", c.Args)
	}

	fmt.Fprintf(&b, "Self: %t\n", c.Self)
	fmt.Fprintf(&b, "ArgLocation: %s\n", c.ArgLocation.String())

	if c.TypeArguments != nil {
		writeChildren(&b, "TypeArguments", *c.TypeArguments)
	}

	return b.String()
}

func (n AstExprConstantBool) String() string {
	var b strings.Builder

	b.WriteString("ExprConstantBool\n")
	b.WriteString(n.NodeLoc.String())
	fmt.Fprintf(&b, "Value: %t\n", n.Value)

	return b.String()
}

func (n AstExprConstantNil) String() string {
	var b strings.Builder

	b.WriteString("ExprConstantNil\n")
	b.WriteString(n.NodeLoc.String())

	return b.String()
}

func (n AstExprConstantNumber) String() string {
	var b strings.Builder

	b.WriteString("ExprConstantNumber\n")
	b.WriteString(n.NodeLoc.String())
	fmt.Fprintf(&b, "Value: %f\n", n.Value)

	return b.String()
}

func (s AstExprConstantString) String() string {
	var b strings.Builder

	b.WriteString("ExprConstantString\n")
	b.WriteString(s.NodeLoc.String())
	fmt.Fprintf(&b, "Value: %q\n", s.Value)
	fmt.Fprintf(&b, "QuoteStyle: %v\n", s.QuoteStyle)

	return b.String()
}

func (e AstExprError) String() string {
	var b strings.Builder

	b.WriteString("ExprError\n")
	b.WriteString(e.NodeLoc.String())
	writeChildren(&b, "Expressions", e.Expressions)
	fmt.Fprintf(&b, "MessageIndex: %d\n", e.MessageIndex)

	return b.String()
}

func (f AstExprFunction) String() string {
	var b strings.Builder

	b.WriteString("ExprFunction\n")
	b.WriteString(f.NodeLoc.String())

	if len(f.Attributes) > 0 {
		writeChildren(&b, "Attributes", f.Attributes)
	}

	if len(f.Generics) > 0 {
		writeChildren(&b, "Generics", f.Generics)
	}

	if len(f.GenericPacks) > 0 {
		writeChildren(&b, "GenericPacks", f.GenericPacks)
	}

	if f.Self != nil {
		writeChild(&b, "Self", f.Self)
	}

	if len(f.Args) > 0 {
		writeChildren(&b, "Args", f.Args)
	}

	if f.ReturnAnnotation != nil {
		writeChild(&b, "ReturnAnnotation", *f.ReturnAnnotation)
	}

	fmt.Fprintf(&b, "Vararg: %t\n", f.Vararg)
	fmt.Fprintf(&b, "VarargLocation: %s\n", f.VarargLocation.String())

	if f.VarargAnnotation != nil {
		writeChild(&b, "VarargAnnotation", *f.VarargAnnotation)
	}

	writeChild(&b, "Body", f.Body)
	fmt.Fprintf(&b, "FunctionDepth: %d\n", f.FunctionDepth)
	fmt.Fprintf(&b, "Debugname: %q\n", f.Debugname)

	if f.ArgLocation != nil {
		fmt.Fprintf(&b, "ArgLocation: %s\n", f.ArgLocation.String())
	}

	return b.String()
}

func (g AstExprGlobal) String() string {
	var b strings.Builder

	b.WriteString("ExprGlobal\n")
	b.WriteString(g.NodeLoc.String())
	fmt.Fprintf(&b, "Name: %q\n", g.Name)

	return b.String()
}

func (g AstExprGroup) String() string {
	var b strings.Builder

	b.WriteString("ExprGroup\n")
	b.WriteString(g.NodeLoc.String())
	b.WriteString("Expr:\n")
	b.WriteString(indentStart(g.Expr.String(), 2))

	return b.String()
}

func (e AstExprIfElse) String() string {
	var b strings.Builder

	b.WriteString("ExprIfElse\n")
	b.WriteString(e.NodeLoc.String())
	writeChild(&b, "Condition", e.Condition)
	fmt.Fprintf(&b, "HasThen: %t\n", e.HasThen)
	writeChild(&b, "TrueExpr", e.TrueExpr)
	fmt.Fprintf(&b, "HasElse: %t\n", e.HasElse)
	writeChild(&b, "FalseExpr", e.FalseExpr)

	return b.String()
}

func (e AstExprIndexExpr) String() string {
	var b strings.Builder

	b.WriteString("ExprIndexExpr\n")
	b.WriteString(e.NodeLoc.String())
	writeChild(&b, "Expr", e.Expr)
	writeChild(&b, "Index", e.Index)

	return b.String()
}

func (n AstExprIndexName) String() string {
	var b strings.Builder

	b.WriteString("ExprIndexName\n")
	b.WriteString(n.NodeLoc.String())
	writeChild(&b, "Expr", n.Expr)
	fmt.Fprintf(&b, "Index: %q\n", n.Index)
	fmt.Fprintf(&b, "IndexLocation: %s\n", n.IndexLocation.String())
	fmt.Fprintf(&b, "Op: %c\n", n.Op)

	return b.String()
}

func (n AstExprInterpString) String() string {
	var b strings.Builder

	b.WriteString("ExprInterpString\n")
	b.WriteString(n.NodeLoc.String())

	if len(n.Strings) > 0 {
		b.WriteString("Strings:\n")

		for _, s := range n.Strings {
			b.WriteString(indentStart(fmt.Sprintf("%q", s), 2))
			b.WriteByte('\n')
		}
	}

	if len(n.Expressions) > 0 {
		writeChildren(&b, "Expressions", n.Expressions)
	}

	return b.String()
}

func (i AstExprInstantiate) String() string {
	var b strings.Builder

	b.WriteString("ExprInstantiate\n")
	b.WriteString(i.NodeLoc.String())
	writeChild(&b, "Expr", i.Expr)

	if len(i.TypeArguments) > 0 {
		writeChildren(&b, "TypeArguments", i.TypeArguments)
	}

	return b.String()
}

func (l AstExprLocal) String() string {
	var b strings.Builder

	b.WriteString("ExprLocal\n")
	b.WriteString(l.NodeLoc.String())
	writeChild(&b, "Local", l.Local)
	fmt.Fprintf(&b, "Upvalue: %t\n", l.Upvalue)

	return b.String()
}

func (t AstExprTable) String() string {
	var b strings.Builder

	b.WriteString("ExprTable\n")
	b.WriteString(t.NodeLoc.String())

	if len(t.Items) > 0 {
		writeChildren(&b, "Items", t.Items)
	}

	return b.String()
}

func (i AstExprTableItem) String() string {
	var b strings.Builder

	b.WriteString("ExprTableItem\n")
	b.WriteString(i.NodeLoc.String())
	fmt.Fprintf(&b, "Kind: %q\n", i.Kind)

	if i.Key != nil {
		writeChild(&b, "Key", *i.Key)
	}

	writeChild(&b, "Value", i.Value)

	return b.String()
}

func (a AstExprTypeAssertion) String() string {
	var b strings.Builder

	b.WriteString("ExprTypeAssertion\n")
	b.WriteString(a.NodeLoc.String())
	writeChild(&b, "Expr", a.Expr)
	writeChild(&b, "Annotation", a.Annotation)

	return b.String()
}

func (v AstExprVarargs) String() string {
	var b strings.Builder

	b.WriteString("ExprVarargs\n")
	b.WriteString(v.NodeLoc.String())

	return b.String()
}

func (u AstExprUnary) String() string {
	var b strings.Builder

	b.WriteString("ExprUnary\n")
	b.WriteString(u.NodeLoc.String())
	fmt.Fprintf(&b, "Op: %v\n", u.Op)
	writeChild(&b, "Expr", u.Expr)

	return b.String()
}

func (t AstGenericType) String() string {
	var b strings.Builder

	b.WriteString("GenericType\n")
	b.WriteString(t.NodeLoc.String())
	fmt.Fprintf(&b, "Name: %q\n", t.Name)

	if t.DefaultValue != nil {
		writeChild(&b, "DefaultValue", *t.DefaultValue)
	}

	return b.String()
}

func (p AstGenericTypePack) String() string {
	var b strings.Builder

	b.WriteString("GenericTypePack\n")
	b.WriteString(p.NodeLoc.String())
	fmt.Fprintf(&b, "Name: %q\n", p.Name)

	if p.DefaultValue != nil {
		writeChild(&b, "DefaultValue", *p.DefaultValue)
	}

	return b.String()
}

func (l AstLocal) String() string {
	var b strings.Builder

	b.WriteString("Local\n")
	b.WriteString(l.NodeLoc.String())
	fmt.Fprintf(&b, "Name: %q\n", l.Name)

	if l.Shadow != nil {
		fmt.Fprintf(&b, "Shadow: %q\n", l.Shadow.Name)
	}

	if l.IsConst {
		b.WriteString("IsConst: true\n")
	}

	if l.IsExported {
		b.WriteString("IsExported: true\n")
	}

	fmt.Fprintf(&b, "FunctionDepth: %d\n", l.FunctionDepth)
	fmt.Fprintf(&b, "LoopDepth: %d\n", l.LoopDepth)

	if l.Annotation != nil {
		writeChild(&b, "Annotation", l.Annotation)
	}

	return b.String()
}

func (a AstStatAssign) String() string {
	var b strings.Builder

	b.WriteString("StatAssign\n")
	b.WriteString(a.NodeLoc.String())
	writeChildren(&b, "Vars", a.Vars)

	if len(a.Values) > 0 {
		writeChildren(&b, "Values", a.Values)
	}

	return b.String()
}

func (n AstStatBlock) String() string {
	var b strings.Builder

	b.WriteString("StatBlock\n")
	b.WriteString(n.NodeLoc.String())

	if len(n.Body) > 0 {
		writeChildren(&b, "Body", n.Body)
	}

	fmt.Fprintf(&b, "HasEnd: %t\n", n.HasEnd)

	return b.String()
}

func (n AstStatBreak) String() string {
	var b strings.Builder

	b.WriteString("StatBreak\n")
	b.WriteString(n.NodeLoc.String())

	return b.String()
}

func (a AstStatCompoundAssign) String() string {
	var b strings.Builder

	b.WriteString("StatCompoundAssign\n")
	b.WriteString(a.NodeLoc.String())
	fmt.Fprintf(&b, "Op: %d\n", a.Op)
	writeChild(&b, "Var", a.Var)
	writeChild(&b, "Value", a.Value)

	return b.String()
}

func (c AstStatContinue) String() string {
	var b strings.Builder

	b.WriteString("StatContinue\n")
	b.WriteString(c.NodeLoc.String())

	return b.String()
}

func (f AstStatDeclareFunction) String() string {
	var b strings.Builder

	b.WriteString("StatDeclareFunction\n")
	b.WriteString(f.NodeLoc.String())

	if len(f.Attributes) > 0 {
		writeChildren(&b, "Attributes", f.Attributes)
	}

	fmt.Fprintf(&b, "Name: %q\n", f.Name)
	fmt.Fprintf(&b, "NameLocation: %s\n", f.NameLocation.String())

	if len(f.Generics) > 0 {
		writeChildren(&b, "Generics", f.Generics)
	}

	if len(f.GenericPacks) > 0 {
		writeChildren(&b, "GenericPacks", f.GenericPacks)
	}

	writeChild(&b, "Params", f.Params)

	if len(f.ParamNames) > 0 {
		writeChildren(&b, "ParamNames", f.ParamNames)
	}

	fmt.Fprintf(&b, "Vararg: %t\n", f.Vararg)
	fmt.Fprintf(&b, "VarargLocation: %s\n", f.VarargLocation.String())

	if f.RetTypes != nil {
		writeChild(&b, "RetTypes", f.RetTypes)
	}

	return b.String()
}

func (g AstStatDeclareGlobal) String() string {
	var b strings.Builder

	b.WriteString("StatDeclareGlobal\n")
	b.WriteString(g.NodeLoc.String())
	fmt.Fprintf(&b, "Name: %q\n", g.Name)
	fmt.Fprintf(&b, "NameLocation: %s\n", g.NameLocation.String())
	writeChild(&b, "Type", g.Type)

	return b.String()
}

func (t AstStatDeclareExternType) String() string {
	var b strings.Builder

	b.WriteString("StatDeclareExternType\n")
	b.WriteString(t.NodeLoc.String())
	fmt.Fprintf(&b, "Name: %q\n", t.Name)

	if t.SuperName != nil {
		fmt.Fprintf(&b, "SuperName: %q\n", *t.SuperName)
	}

	if len(t.Props) > 0 {
		writeChildren(&b, "Props", t.Props)
	}

	if t.Indexer != nil {
		writeChild(&b, "Indexer", t.Indexer)
	}

	return b.String()
}

func (p AstDeclaredExternTypeProperty) String() string {
	var b strings.Builder

	b.WriteString("DeclaredExternTypeProperty\n")
	fmt.Fprintf(&b, "Location: %s\n", p.Location.String())
	fmt.Fprintf(&b, "Name: %q\n", p.Name.Value)
	fmt.Fprintf(&b, "NameLocation: %s\n", p.NameLocation.String())
	writeChild(&b, "Ty", p.Ty)
	fmt.Fprintf(&b, "IsMethod: %t\n", p.IsMethod)

	return b.String()
}

func (e AstStatError) String() string {
	var b strings.Builder

	b.WriteString("StatError\n")
	b.WriteString(e.NodeLoc.String())

	if len(e.Expressions) > 0 {
		writeChildren(&b, "Expressions", e.Expressions)
	}

	if len(e.Statements) > 0 {
		writeChildren(&b, "Statements", e.Statements)
	}

	fmt.Fprintf(&b, "MessageIndex: %d\n", e.MessageIndex)

	return b.String()
}

func (e AstStatExpr) String() string {
	var b strings.Builder

	b.WriteString("StatExpr\n")
	b.WriteString(e.NodeLoc.String())
	writeChild(&b, "Expr", e.Expr)

	return b.String()
}

func (f AstStatFor) String() string {
	var b strings.Builder

	b.WriteString("StatFor\n")
	b.WriteString(f.NodeLoc.String())

	if f.Var != nil {
		writeChild(&b, "Var", f.Var)
	}

	writeChild(&b, "From", f.From)
	writeChild(&b, "To", f.To)

	if f.Step != nil {
		writeChild(&b, "Step", f.Step)
	}

	if f.Body != nil {
		writeChild(&b, "Body", f.Body)
	}

	fmt.Fprintf(&b, "HasDo: %t\n", f.HasDo)
	fmt.Fprintf(&b, "DoLocation: %s\n", f.DoLocation.String())

	return b.String()
}

func (i AstStatForIn) String() string {
	var b strings.Builder

	b.WriteString("StatForIn\n")
	b.WriteString(i.NodeLoc.String())

	if len(i.Vars) > 0 {
		writeChildren(&b, "Vars", i.Vars)
	}

	if len(i.Values) > 0 {
		writeChildren(&b, "Values", i.Values)
	}

	if i.Body != nil {
		writeChild(&b, "Body", i.Body)
	}

	fmt.Fprintf(&b, "HasIn: %t\n", i.HasIn)
	fmt.Fprintf(&b, "InLocation: %s\n", i.InLocation.String())
	fmt.Fprintf(&b, "HasDo: %t\n", i.HasDo)
	fmt.Fprintf(&b, "DoLocation: %s\n", i.DoLocation.String())

	return b.String()
}

func (f AstStatFunction) String() string {
	var b strings.Builder

	b.WriteString("StatFunction\n")
	b.WriteString(f.NodeLoc.String())

	if f.Name != nil {
		b.WriteString("Name:\n")
		b.WriteString(indentStart(f.Name.String(), 2))
	}

	b.WriteByte('\n')
	writeChild(&b, "Func", f.Func)

	return b.String()
}

func (i AstStatIf) String() string {
	var b strings.Builder

	b.WriteString("StatIf\n")
	b.WriteString(i.NodeLoc.String())
	writeChild(&b, "Condition", i.Condition)
	writeChild(&b, "ThenBody", i.ThenBody)

	if i.ElseBody != nil {
		writeChild(&b, "ElseBody", i.ElseBody)
	}

	if i.ThenLocation != nil {
		fmt.Fprintf(&b, "ThenLocation: %s\n", i.ThenLocation.String())
	}

	if i.ElseLocation != nil {
		fmt.Fprintf(&b, "ElseLocation: %s\n", i.ElseLocation.String())
	}

	return b.String()
}

func (l AstStatLocal) String() string {
	var b strings.Builder

	b.WriteString("StatLocal\n")
	b.WriteString(l.NodeLoc.String())
	writeChildren(&b, "Vars", l.Vars)

	if len(l.Values) > 0 {
		writeChildren(&b, "Values", l.Values)
	}

	if l.EqualsSignLocation != nil {
		fmt.Fprintf(&b, "EqualsSignLocation: %s\n", l.EqualsSignLocation.String())
	}

	return b.String()
}

func (f AstStatLocalFunction) String() string {
	var b strings.Builder

	b.WriteString("StatLocalFunction\n")
	b.WriteString(f.NodeLoc.String())
	writeChild(&b, "Name", f.Name)
	writeChild(&b, "Func", f.Func)

	return b.String()
}

func (r AstStatRepeat) String() string {
	var b strings.Builder

	b.WriteString("StatRepeat\n")
	b.WriteString(r.NodeLoc.String())
	writeChild(&b, "Condition", r.Condition)

	if r.Body != nil {
		writeChild(&b, "Body", r.Body)
	}

	fmt.Fprintf(&b, "HasUntil: %t\n", r.HasUntil)

	return b.String()
}

func (r AstStatReturn) String() string {
	var b strings.Builder

	b.WriteString("StatReturn\n")
	b.WriteString(r.NodeLoc.String())

	if len(r.List) > 0 {
		writeChildren(&b, "List", r.List)
	}

	return b.String()
}

func (a AstStatTypeAlias) String() string {
	var b strings.Builder

	b.WriteString("StatTypeAlias\n")
	b.WriteString(a.NodeLoc.String())
	fmt.Fprintf(&b, "Name: %q\n", a.Name)
	fmt.Fprintf(&b, "NameLocation: %s\n", a.NameLocation.String())

	if len(a.Generics) > 0 {
		writeChildren(&b, "Generics", a.Generics)
	}

	if len(a.GenericPacks) > 0 {
		writeChildren(&b, "GenericPacks", a.GenericPacks)
	}

	writeChild(&b, "Type", a.Type)
	fmt.Fprintf(&b, "Exported: %t\n", a.Exported)

	return b.String()
}

func (f AstStatTypeFunction) String() string {
	var b strings.Builder

	b.WriteString("StatTypeFunction\n")
	b.WriteString(f.NodeLoc.String())
	fmt.Fprintf(&b, "Name: %q\n", f.Name)
	fmt.Fprintf(&b, "NameLocation: %s\n", f.NameLocation.String())
	writeChild(&b, "Body", f.Body)
	fmt.Fprintf(&b, "Exported: %t\n", f.Exported)
	fmt.Fprintf(&b, "HasErrors: %t\n", f.HasErrors)

	return b.String()
}

func (w AstStatWhile) String() string {
	var b strings.Builder

	b.WriteString("StatWhile\n")
	b.WriteString(w.NodeLoc.String())
	writeChild(&b, "Condition", w.Condition)

	if w.Body != nil {
		writeChild(&b, "Body", w.Body)
	}

	fmt.Fprintf(&b, "HasDo: %t\n", w.HasDo)
	fmt.Fprintf(&b, "DoLocation: %s\n", w.DoLocation.String())

	return b.String()
}

func (i AstTableIndexer) String() string {
	var b strings.Builder

	b.WriteString("TableIndexer\n")
	fmt.Fprintf(&b, "Location: %s\n", i.Location.String())
	writeChild(&b, "IndexType", i.IndexType)
	writeChild(&b, "ResultType", i.ResultType)
	fmt.Fprintf(&b, "Access: %q\n", i.Access)

	if i.AccessLocation != nil {
		fmt.Fprintf(&b, "AccessLocation: %s\n", i.AccessLocation.String())
	}

	return b.String()
}

func (p AstTableProp) String() string {
	var b strings.Builder

	b.WriteString("TableProp\n")
	b.WriteString(p.NodeLoc.String())
	fmt.Fprintf(&b, "Name: %q\n", p.Name.Value)
	writeChild(&b, "Type", p.Type)
	fmt.Fprintf(&b, "Access: %q\n", p.Access)

	if p.AccessLocation != nil {
		fmt.Fprintf(&b, "AccessLocation: %s\n", p.AccessLocation.String())
	}

	return b.String()
}

func (e AstTypeError) String() string {
	var b strings.Builder

	b.WriteString("TypeError\n")
	b.WriteString(e.NodeLoc.String())

	if len(e.Types) > 0 {
		writeChildren(&b, "Types", e.Types)
	}

	fmt.Fprintf(&b, "IsMissing: %t\n", e.IsMissing)
	fmt.Fprintf(&b, "MessageIndex: %d\n", e.MessageIndex)

	return b.String()
}

func (f AstTypeFunction) String() string {
	var b strings.Builder

	b.WriteString("TypeFunction\n")
	b.WriteString(f.NodeLoc.String())

	if len(f.Attributes) > 0 {
		writeChildren(&b, "Attributes", f.Attributes)
	}

	if len(f.Generics) > 0 {
		writeChildren(&b, "Generics", f.Generics)
	}

	if len(f.GenericPacks) > 0 {
		writeChildren(&b, "GenericPacks", f.GenericPacks)
	}

	writeChild(&b, "ArgTypes", f.ArgTypes)

	if len(f.ArgNames) > 0 {
		b.WriteString("ArgNames:\n")

		for _, name := range f.ArgNames {
			if name != nil {
				b.WriteString(indentStart(name.String(), 2))
				b.WriteByte('\n')
			}
		}
	}

	writeChild(&b, "ReturnTypes", f.ReturnTypes)

	return b.String()
}

func (g AstTypeGroup) String() string {
	var b strings.Builder

	b.WriteString("TypeGroup\n")
	b.WriteString(g.NodeLoc.String())
	writeChild(&b, "Type", g.Type)

	return b.String()
}

func (i AstTypeIntersection) String() string {
	var b strings.Builder

	b.WriteString("TypeIntersection\n")
	b.WriteString(i.NodeLoc.String())
	writeChildren(&b, "Types", i.Types)

	return b.String()
}

func (l AstTypeList) String() string {
	var b strings.Builder

	b.WriteString("TypeList\n")

	if len(l.Types) > 0 {
		writeChildren(&b, "Types", l.Types)
	}

	if l.TailType != nil {
		writeChild(&b, "TailType", *l.TailType)
	}

	return b.String()
}

func (o AstTypeOptional) String() string {
	var b strings.Builder

	b.WriteString("TypeOptional\n")
	b.WriteString(o.NodeLoc.String())

	return b.String()
}

func (p AstTypeOrPack) String() string {
	var b strings.Builder

	b.WriteString("TypeOrPack\n")

	if p.Type != nil {
		writeChild(&b, "Type", *p.Type)
	}

	if p.Pack != nil {
		writeChild(&b, "Pack", *p.Pack)
	}

	return b.String()
}

func (e AstTypePackExplicit) String() string {
	var b strings.Builder

	b.WriteString("TypePackExplicit\n")
	b.WriteString(e.NodeLoc.String())
	writeChild(&b, "Types", e.Types)

	if e.TailType != nil {
		writeChild(&b, "TailType", *e.TailType)
	}

	return b.String()
}

func (g AstTypePackGeneric) String() string {
	var b strings.Builder

	b.WriteString("TypePackGeneric\n")
	b.WriteString(g.NodeLoc.String())
	fmt.Fprintf(&b, "GenericName: %q\n", g.GenericName)

	return b.String()
}

func (v AstTypePackVariadic) String() string {
	var b strings.Builder

	b.WriteString("TypePackVariadic\n")
	b.WriteString(v.NodeLoc.String())
	b.WriteString("VariadicType:\n")
	b.WriteString(indentStart(v.VariadicType.String(), 2))

	return b.String()
}

func (r AstTypeReference) String() string {
	var b strings.Builder

	b.WriteString("TypeReference\n")
	b.WriteString(r.NodeLoc.String())
	fmt.Fprintf(&b, "HasParameterList: %t\n", r.HasParameterList)

	if r.Prefix != nil {
		fmt.Fprintf(&b, "Prefix: %q\n", *r.Prefix)
	}

	if r.PrefixLocation != nil {
		fmt.Fprintf(&b, "PrefixLocation: %s\n", r.PrefixLocation.String())
	}

	fmt.Fprintf(&b, "Name: %q\n", r.Name)
	fmt.Fprintf(&b, "NameLocation: %s\n", r.NameLocation.String())

	if len(r.Parameters) > 0 {
		writeChildren(&b, "Parameters", r.Parameters)
	}

	return b.String()
}

func (n AstTypeSingletonBool) String() string {
	var b strings.Builder

	b.WriteString("TypeSingletonBool\n")
	b.WriteString(n.NodeLoc.String())
	fmt.Fprintf(&b, "Value: %t\n", n.Value)

	return b.String()
}

func (s AstTypeSingletonString) String() string {
	var b strings.Builder

	b.WriteString("TypeSingletonString\n")
	b.WriteString(s.NodeLoc.String())
	fmt.Fprintf(&b, "Value: %q\n", s.Value)

	return b.String()
}

func (t AstTypeTable) String() string {
	var b strings.Builder

	b.WriteString("TypeTable\n")
	b.WriteString(t.NodeLoc.String())

	if len(t.Props) > 0 {
		writeChildren(&b, "Props", t.Props)
	}

	if t.Indexer != nil {
		writeChild(&b, "Indexer", t.Indexer)
	}

	return b.String()
}

func (t AstTypeTypeof) String() string {
	var b strings.Builder

	b.WriteString("TypeTypeof\n")
	b.WriteString(t.NodeLoc.String())
	b.WriteString("Expr:\n")
	b.WriteString(indentStart(t.Expr.String(), 2))

	return b.String()
}

func (u AstTypeUnion) String() string {
	var b strings.Builder

	b.WriteString("TypeUnion\n")
	b.WriteString(u.NodeLoc.String())
	writeChildren(&b, "Types", u.Types)

	return b.String()
}
