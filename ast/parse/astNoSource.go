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
		isAstNode()
		String() string
		// Source renders the node as formatted Luau code.
		Source() string
		// Minify renders the node as compact Luau code.
		Minify() string
	}

	// --------------------------------------------------------------------------------
	// -- EXPRESSION UNION TYPES
	// --------------------------------------------------------------------------------

	// Union type representing all possible expression nodes in the AST.
	// Expressions are constructs that evaluate to a value.
	AstExpr interface {
		AstNode
		isAstExpr()
		GetLocation() lex.Location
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
		isAstStat()
		GetLocation() lex.Location
		SetLocation(loc lex.Location)
		SetHasSemicolon()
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
		isAstType()
		// isAstNodePack() 😭
		GetLocation() lex.Location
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

	AstExprConstantInteger struct {
		*NodeLoc

		Value int64
		ParseResult NumberParseResult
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
	_ AstExprConstantNumberOrError = AstExprConstantInteger{}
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
func (AstExprConstantInteger) isAstExpr() {}
func (AstExprConstantInteger) isAstExprConstantNumberOrError() {}
func (AstExprConstantInteger) isAstNode() {}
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

func (n *AstStatAssign) SetHasSemicolon() {
	n.HasSemicolon = &tru
}

func (AstStatAssign) isAstNode() {}
func (AstStatAssign) isAstStat() {}

func (n *AstStatBlock) SetHasSemicolon() {
	n.HasSemicolon = &tru
}

func (AstStatBlock) isAstNode() {}
func (AstStatBlock) isAstStat() {}

func (n *AstStatBreak) SetHasSemicolon() {
	n.HasSemicolon = &tru
}

func (AstStatBreak) isAstNode() {}
func (AstStatBreak) isAstStat() {}
func (AstStatBreak) isAstStatBreakOrError() {}

func (n *AstStatCompoundAssign) SetHasSemicolon() {
	n.HasSemicolon = &tru
}

func (AstStatCompoundAssign) isAstNode() {}
func (AstStatCompoundAssign) isAstStat() {}

func (n *AstStatContinue) SetHasSemicolon() {
	n.HasSemicolon = &tru
}

func (AstStatContinue) isAstNode() {}
func (AstStatContinue) isAstStat() {}
func (AstStatContinue) isAstStatContinueOrError() {}

func (n *AstStatDeclareExternType) SetHasSemicolon() {
	n.HasSemicolon = &tru
}

func (AstStatDeclareExternType) isAstNode() {}
func (AstStatDeclareExternType) isAstStat() {}

func (n *AstStatDeclareFunction) SetHasSemicolon() {
	n.HasSemicolon = &tru
}

func (AstStatDeclareFunction) isAstNode() {}
func (AstStatDeclareFunction) isAstStat() {}

func (n *AstStatDeclareGlobal) SetHasSemicolon() {
	n.HasSemicolon = &tru
}

func (AstStatDeclareGlobal) isAstNode() {}
func (AstStatDeclareGlobal) isAstStat() {}

func (n *AstStatError) SetHasSemicolon() {
	n.HasSemicolon = &tru
}

func (AstStatError) isAstNode() {}
func (AstStatError) isAstStat() {}
func (AstStatError) isAstStatBreakOrError() {}
func (AstStatError) isAstStatContinueOrError() {}

func (n *AstStatExpr) SetHasSemicolon() {
	n.HasSemicolon = &tru
}

func (AstStatExpr) isAstNode() {}
func (AstStatExpr) isAstStat() {}

func (n *AstStatFor) SetHasSemicolon() {
	n.HasSemicolon = &tru
}

func (AstStatFor) isAstNode() {}
func (AstStatFor) isAstStat() {}
func (AstStatFor) isAstStatForOrForIn() {}

func (n *AstStatForIn) SetHasSemicolon() {
	n.HasSemicolon = &tru
}

func (AstStatForIn) isAstNode() {}
func (AstStatForIn) isAstStat() {}
func (AstStatForIn) isAstStatForOrForIn() {}

func (n *AstStatFunction) SetHasSemicolon() {
	n.HasSemicolon = &tru
}

func (AstStatFunction) isAstNode() {}
func (AstStatFunction) isAstStat() {}

func (n *AstStatIf) SetHasSemicolon() {
	n.HasSemicolon = &tru
}

func (AstStatIf) isAstNode() {}
func (AstStatIf) isAstStat() {}

func (n *AstStatLocal) SetHasSemicolon() {
	n.HasSemicolon = &tru
}

func (AstStatLocal) isAstNode() {}
func (AstStatLocal) isAstStat() {}

func (n *AstStatLocalFunction) SetHasSemicolon() {
	n.HasSemicolon = &tru
}

func (AstStatLocalFunction) isAstNode() {}
func (AstStatLocalFunction) isAstStat() {}

func (n *AstStatRepeat) SetHasSemicolon() {
	n.HasSemicolon = &tru
}

func (AstStatRepeat) isAstNode() {}
func (AstStatRepeat) isAstStat() {}

func (n *AstStatReturn) SetHasSemicolon() {
	n.HasSemicolon = &tru
}

func (AstStatReturn) isAstNode() {}
func (AstStatReturn) isAstStat() {}

func (n *AstStatTypeAlias) SetHasSemicolon() {
	n.HasSemicolon = &tru
}

func (AstStatTypeAlias) isAstNode() {}
func (AstStatTypeAlias) isAstStat() {}
func (AstStatTypeAlias) isAstStatTypeAliasOrTypeFunction() {}

func (n *AstStatTypeFunction) SetHasSemicolon() {
	n.HasSemicolon = &tru
}

func (AstStatTypeFunction) isAstNode() {}
func (AstStatTypeFunction) isAstStat() {}
func (AstStatTypeFunction) isAstStatTypeAliasOrTypeFunction() {}

func (n *AstStatWhile) SetHasSemicolon() {
	n.HasSemicolon = &tru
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

func (e ExprTableItemKind) String() string {
	switch e {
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

func (n Comment) String() string {
	var b strings.Builder

	b.WriteString("Comment\n")
	b.WriteString(n.NodeLoc.String())
	fmt.Fprintf(&b, "Type: %v\n", n.Type)

	return b.String()
}

func (n AstAttr) String() string {
	var b strings.Builder

	b.WriteString("Attr\n")
	b.WriteString(n.NodeLoc.String())
	fmt.Fprintf(&b, "Type: %q\n", n.Type)

	if len(n.Args) > 0 {
		writeChildren(&b, "Args", n.Args)
	}

	if n.Name != nil {
		fmt.Fprintf(&b, "Name: %q\n", *n.Name)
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

func (n AstExprCall) String() string {
	var b strings.Builder

	b.WriteString("ExprCall\n")
	b.WriteString(n.NodeLoc.String())
	writeChild(&b, "Func", n.Func)

	if len(n.Args) > 0 {
		writeChildren(&b, "Args", n.Args)
	}

	fmt.Fprintf(&b, "Self: %t\n", n.Self)
	fmt.Fprintf(&b, "ArgLocation: %s\n", n.ArgLocation.String())

	if n.TypeArguments != nil {
		writeChildren(&b, "TypeArguments", *n.TypeArguments)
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

func (n AstExprConstantInteger) String() string {
	var b strings.Builder

	b.WriteString("ExprConstantInteger\n")
	b.WriteString(n.NodeLoc.String())
	fmt.Fprintf(&b, "Value: %d\n", n.Value)

	return b.String()
}

func (n AstExprConstantString) String() string {
	var b strings.Builder

	b.WriteString("ExprConstantString\n")
	b.WriteString(n.NodeLoc.String())
	fmt.Fprintf(&b, "Value: %q\n", n.Value)
	fmt.Fprintf(&b, "QuoteStyle: %v\n", n.QuoteStyle)

	return b.String()
}

func (n AstExprError) String() string {
	var b strings.Builder

	b.WriteString("ExprError\n")
	b.WriteString(n.NodeLoc.String())
	writeChildren(&b, "Expressions", n.Expressions)

	fmt.Fprintf(&b, "MessageIndex: %d\n", n.MessageIndex)

	return b.String()
}

func (n AstExprFunction) String() string {
	var b strings.Builder

	b.WriteString("ExprFunction\n")
	b.WriteString(n.NodeLoc.String())

	if len(n.Attributes) > 0 {
		writeChildren(&b, "Attributes", n.Attributes)
	}

	if len(n.Generics) > 0 {
		writeChildren(&b, "Generics", n.Generics)
	}

	if len(n.GenericPacks) > 0 {
		writeChildren(&b, "GenericPacks", n.GenericPacks)
	}

	if n.Self != nil {
		writeChild(&b, "Self", n.Self)
	}

	if len(n.Args) > 0 {
		writeChildren(&b, "Args", n.Args)
	}

	if n.ReturnAnnotation != nil {
		writeChild(&b, "ReturnAnnotation", *n.ReturnAnnotation)
	}

	fmt.Fprintf(&b, "Vararg: %t\n", n.Vararg)
	fmt.Fprintf(&b, "VarargLocation: %s\n", n.VarargLocation.String())

	if n.VarargAnnotation != nil {
		writeChild(&b, "VarargAnnotation", *n.VarargAnnotation)
	}

	writeChild(&b, "Body", n.Body)
	fmt.Fprintf(&b, "FunctionDepth: %d\n", n.FunctionDepth)
	fmt.Fprintf(&b, "Debugname: %q\n", n.Debugname)

	if n.ArgLocation != nil {
		fmt.Fprintf(&b, "ArgLocation: %s\n", n.ArgLocation.String())
	}

	return b.String()
}

func (n AstExprGlobal) String() string {
	var b strings.Builder

	b.WriteString("ExprGlobal\n")
	b.WriteString(n.NodeLoc.String())
	fmt.Fprintf(&b, "Name: %q\n", n.Name)

	return b.String()
}

func (n AstExprGroup) String() string {
	var b strings.Builder

	b.WriteString("ExprGroup\n")
	b.WriteString(n.NodeLoc.String())
	b.WriteString("Expr:\n")
	b.WriteString(indentStart(n.Expr.String(), 2))

	return b.String()
}

func (n AstExprIfElse) String() string {
	var b strings.Builder

	b.WriteString("ExprIfElse\n")
	b.WriteString(n.NodeLoc.String())
	writeChild(&b, "Condition", n.Condition)
	fmt.Fprintf(&b, "HasThen: %t\n", n.HasThen)
	writeChild(&b, "TrueExpr", n.TrueExpr)
	fmt.Fprintf(&b, "HasElse: %t\n", n.HasElse)
	writeChild(&b, "FalseExpr", n.FalseExpr)

	return b.String()
}

func (n AstExprIndexExpr) String() string {
	var b strings.Builder

	b.WriteString("ExprIndexExpr\n")
	b.WriteString(n.NodeLoc.String())
	writeChild(&b, "Expr", n.Expr)
	writeChild(&b, "Index", n.Index)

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

func (n AstExprInstantiate) String() string {
	var b strings.Builder

	b.WriteString("ExprInstantiate\n")
	b.WriteString(n.NodeLoc.String())
	writeChild(&b, "Expr", n.Expr)

	if len(n.TypeArguments) > 0 {
		writeChildren(&b, "TypeArguments", n.TypeArguments)
	}

	return b.String()
}

func (n AstExprLocal) String() string {
	var b strings.Builder

	b.WriteString("ExprLocal\n")
	b.WriteString(n.NodeLoc.String())
	writeChild(&b, "Local", n.Local)
	fmt.Fprintf(&b, "Upvalue: %t\n", n.Upvalue)

	return b.String()
}

func (n AstExprTable) String() string {
	var b strings.Builder

	b.WriteString("ExprTable\n")
	b.WriteString(n.NodeLoc.String())

	if len(n.Items) > 0 {
		writeChildren(&b, "Items", n.Items)
	}

	return b.String()
}

func (n AstExprTableItem) String() string {
	var b strings.Builder

	b.WriteString("ExprTableItem\n")
	b.WriteString(n.NodeLoc.String())
	fmt.Fprintf(&b, "Kind: %q\n", n.Kind)

	if n.Key != nil {
		writeChild(&b, "Key", *n.Key)
	}

	writeChild(&b, "Value", n.Value)

	return b.String()
}

func (n AstExprTypeAssertion) String() string {
	var b strings.Builder

	b.WriteString("ExprTypeAssertion\n")
	b.WriteString(n.NodeLoc.String())
	writeChild(&b, "Expr", n.Expr)
	writeChild(&b, "Annotation", n.Annotation)

	return b.String()
}

func (n AstExprVarargs) String() string {
	var b strings.Builder

	b.WriteString("ExprVarargs\n")
	b.WriteString(n.NodeLoc.String())

	return b.String()
}

func (n AstExprUnary) String() string {
	var b strings.Builder

	b.WriteString("ExprUnary\n")
	b.WriteString(n.NodeLoc.String())
	fmt.Fprintf(&b, "Op: %v\n", n.Op)
	writeChild(&b, "Expr", n.Expr)

	return b.String()
}

func (n AstGenericType) String() string {
	var b strings.Builder

	b.WriteString("GenericType\n")
	b.WriteString(n.NodeLoc.String())
	fmt.Fprintf(&b, "Name: %q\n", n.Name)

	if n.DefaultValue != nil {
		writeChild(&b, "DefaultValue", *n.DefaultValue)
	}

	return b.String()
}

func (n AstGenericTypePack) String() string {
	var b strings.Builder

	b.WriteString("GenericTypePack\n")
	b.WriteString(n.NodeLoc.String())
	fmt.Fprintf(&b, "Name: %q\n", n.Name)

	if n.DefaultValue != nil {
		writeChild(&b, "DefaultValue", *n.DefaultValue)
	}

	return b.String()
}

func (n AstLocal) String() string {
	var b strings.Builder

	b.WriteString("Local\n")
	b.WriteString(n.NodeLoc.String())
	fmt.Fprintf(&b, "Name: %q\n", n.Name)

	if n.Shadow != nil {
		fmt.Fprintf(&b, "Shadow: %q\n", n.Shadow.Name)
	}

	if n.IsConst {
		b.WriteString("IsConst: true\n")
	}

	if n.IsExported {
		b.WriteString("IsExported: true\n")
	}

	fmt.Fprintf(&b, "FunctionDepth: %d\n", n.FunctionDepth)
	fmt.Fprintf(&b, "LoopDepth: %d\n", n.LoopDepth)

	if n.Annotation != nil {
		writeChild(&b, "Annotation", n.Annotation)
	}

	return b.String()
}

func (n AstStatAssign) String() string {
	var b strings.Builder

	b.WriteString("StatAssign\n")
	b.WriteString(n.NodeLoc.String())
	writeChildren(&b, "Vars", n.Vars)

	if len(n.Values) > 0 {
		writeChildren(&b, "Values", n.Values)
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

func (n AstStatCompoundAssign) String() string {
	var b strings.Builder

	b.WriteString("StatCompoundAssign\n")
	b.WriteString(n.NodeLoc.String())
	fmt.Fprintf(&b, "Op: %d\n", n.Op)
	writeChild(&b, "Var", n.Var)
	writeChild(&b, "Value", n.Value)

	return b.String()
}

func (n AstStatContinue) String() string {
	var b strings.Builder

	b.WriteString("StatContinue\n")
	b.WriteString(n.NodeLoc.String())

	return b.String()
}

func (n AstStatDeclareFunction) String() string {
	var b strings.Builder

	b.WriteString("StatDeclareFunction\n")
	b.WriteString(n.NodeLoc.String())

	if len(n.Attributes) > 0 {
		writeChildren(&b, "Attributes", n.Attributes)
	}

	fmt.Fprintf(&b, "Name: %q\n", n.Name)
	fmt.Fprintf(&b, "NameLocation: %s\n", n.NameLocation.String())

	if len(n.Generics) > 0 {
		writeChildren(&b, "Generics", n.Generics)
	}

	if len(n.GenericPacks) > 0 {
		writeChildren(&b, "GenericPacks", n.GenericPacks)
	}

	writeChild(&b, "Params", n.Params)

	if len(n.ParamNames) > 0 {
		writeChildren(&b, "ParamNames", n.ParamNames)
	}

	fmt.Fprintf(&b, "Vararg: %t\n", n.Vararg)
	fmt.Fprintf(&b, "VarargLocation: %s\n", n.VarargLocation.String())

	if n.RetTypes != nil {
		writeChild(&b, "RetTypes", n.RetTypes)
	}

	return b.String()
}

func (n AstStatDeclareGlobal) String() string {
	var b strings.Builder

	b.WriteString("StatDeclareGlobal\n")
	b.WriteString(n.NodeLoc.String())
	fmt.Fprintf(&b, "Name: %q\n", n.Name)
	fmt.Fprintf(&b, "NameLocation: %s\n", n.NameLocation.String())
	writeChild(&b, "Type", n.Type)

	return b.String()
}

func (n AstStatDeclareExternType) String() string {
	var b strings.Builder

	b.WriteString("StatDeclareExternType\n")
	b.WriteString(n.NodeLoc.String())
	fmt.Fprintf(&b, "Name: %q\n", n.Name)

	if n.SuperName != nil {
		fmt.Fprintf(&b, "SuperName: %q\n", *n.SuperName)
	}

	if len(n.Props) > 0 {
		writeChildren(&b, "Props", n.Props)
	}

	if n.Indexer != nil {
		writeChild(&b, "Indexer", n.Indexer)
	}

	return b.String()
}

func (n AstDeclaredExternTypeProperty) String() string {
	var b strings.Builder

	b.WriteString("DeclaredExternTypeProperty\n")
	fmt.Fprintf(&b, "Location: %s\n", n.Location.String())
	fmt.Fprintf(&b, "Name: %q\n", n.Name.Value)
	fmt.Fprintf(&b, "NameLocation: %s\n", n.NameLocation.String())
	writeChild(&b, "Ty", n.Ty)
	fmt.Fprintf(&b, "IsMethod: %t\n", n.IsMethod)

	return b.String()
}

func (n AstStatError) String() string {
	var b strings.Builder

	b.WriteString("StatError\n")
	b.WriteString(n.NodeLoc.String())

	if len(n.Expressions) > 0 {
		writeChildren(&b, "Expressions", n.Expressions)
	}

	if len(n.Statements) > 0 {
		writeChildren(&b, "Statements", n.Statements)
	}

	fmt.Fprintf(&b, "MessageIndex: %d\n", n.MessageIndex)

	return b.String()
}

func (n AstStatExpr) String() string {
	var b strings.Builder

	b.WriteString("StatExpr\n")
	b.WriteString(n.NodeLoc.String())
	writeChild(&b, "Expr", n.Expr)

	return b.String()
}

func (n AstStatFor) String() string {
	var b strings.Builder

	b.WriteString("StatFor\n")
	b.WriteString(n.NodeLoc.String())

	if n.Var != nil {
		writeChild(&b, "Var", n.Var)
	}

	writeChild(&b, "From", n.From)
	writeChild(&b, "To", n.To)

	if n.Step != nil {
		writeChild(&b, "Step", n.Step)
	}

	if n.Body != nil {
		writeChild(&b, "Body", n.Body)
	}

	fmt.Fprintf(&b, "HasDo: %t\n", n.HasDo)
	fmt.Fprintf(&b, "DoLocation: %s\n", n.DoLocation.String())

	return b.String()
}

func (n AstStatForIn) String() string {
	var b strings.Builder

	b.WriteString("StatForIn\n")
	b.WriteString(n.NodeLoc.String())

	if len(n.Vars) > 0 {
		writeChildren(&b, "Vars", n.Vars)
	}

	if len(n.Values) > 0 {
		writeChildren(&b, "Values", n.Values)
	}

	if n.Body != nil {
		writeChild(&b, "Body", n.Body)
	}

	fmt.Fprintf(&b, "HasIn: %t\n", n.HasIn)
	fmt.Fprintf(&b, "InLocation: %s\n", n.InLocation.String())
	fmt.Fprintf(&b, "HasDo: %t\n", n.HasDo)
	fmt.Fprintf(&b, "DoLocation: %s\n", n.DoLocation.String())

	return b.String()
}

func (n AstStatFunction) String() string {
	var b strings.Builder

	b.WriteString("StatFunction\n")
	b.WriteString(n.NodeLoc.String())

	if n.Name != nil {
		b.WriteString("Name:\n")
		b.WriteString(indentStart(n.Name.String(), 2))
	}

	b.WriteByte('\n')
	writeChild(&b, "Func", n.Func)

	return b.String()
}

func (n AstStatIf) String() string {
	var b strings.Builder

	b.WriteString("StatIf\n")
	b.WriteString(n.NodeLoc.String())
	writeChild(&b, "Condition", n.Condition)
	writeChild(&b, "ThenBody", n.ThenBody)

	if n.ElseBody != nil {
		writeChild(&b, "ElseBody", n.ElseBody)
	}

	if n.ThenLocation != nil {
		fmt.Fprintf(&b, "ThenLocation: %s\n", n.ThenLocation.String())
	}

	if n.ElseLocation != nil {
		fmt.Fprintf(&b, "ElseLocation: %s\n", n.ElseLocation.String())
	}

	return b.String()
}

func (n AstStatLocal) String() string {
	var b strings.Builder

	b.WriteString("StatLocal\n")
	b.WriteString(n.NodeLoc.String())
	writeChildren(&b, "Vars", n.Vars)

	if len(n.Values) > 0 {
		writeChildren(&b, "Values", n.Values)
	}

	if n.EqualsSignLocation != nil {
		fmt.Fprintf(&b, "EqualsSignLocation: %s\n", n.EqualsSignLocation.String())
	}

	return b.String()
}

func (n AstStatLocalFunction) String() string {
	var b strings.Builder

	b.WriteString("StatLocalFunction\n")
	b.WriteString(n.NodeLoc.String())
	writeChild(&b, "Name", n.Name)
	writeChild(&b, "Func", n.Func)

	return b.String()
}

func (n AstStatRepeat) String() string {
	var b strings.Builder

	b.WriteString("StatRepeat\n")
	b.WriteString(n.NodeLoc.String())
	writeChild(&b, "Condition", n.Condition)

	if n.Body != nil {
		writeChild(&b, "Body", n.Body)
	}

	fmt.Fprintf(&b, "HasUntil: %t\n", n.HasUntil)

	return b.String()
}

func (n AstStatReturn) String() string {
	var b strings.Builder

	b.WriteString("StatReturn\n")
	b.WriteString(n.NodeLoc.String())

	if len(n.List) > 0 {
		writeChildren(&b, "List", n.List)
	}

	return b.String()
}

func (n AstStatTypeAlias) String() string {
	var b strings.Builder

	b.WriteString("StatTypeAlias\n")
	b.WriteString(n.NodeLoc.String())
	fmt.Fprintf(&b, "Name: %q\n", n.Name)
	fmt.Fprintf(&b, "NameLocation: %s\n", n.NameLocation.String())

	if len(n.Generics) > 0 {
		writeChildren(&b, "Generics", n.Generics)
	}

	if len(n.GenericPacks) > 0 {
		writeChildren(&b, "GenericPacks", n.GenericPacks)
	}

	writeChild(&b, "Type", n.Type)
	fmt.Fprintf(&b, "Exported: %t\n", n.Exported)

	return b.String()
}

func (n AstStatTypeFunction) String() string {
	var b strings.Builder

	b.WriteString("StatTypeFunction\n")
	b.WriteString(n.NodeLoc.String())
	fmt.Fprintf(&b, "Name: %q\n", n.Name)
	fmt.Fprintf(&b, "NameLocation: %s\n", n.NameLocation.String())
	writeChild(&b, "Body", n.Body)
	fmt.Fprintf(&b, "Exported: %t\n", n.Exported)
	fmt.Fprintf(&b, "HasErrors: %t\n", n.HasErrors)

	return b.String()
}

func (n AstStatWhile) String() string {
	var b strings.Builder

	b.WriteString("StatWhile\n")
	b.WriteString(n.NodeLoc.String())
	writeChild(&b, "Condition", n.Condition)

	if n.Body != nil {
		writeChild(&b, "Body", n.Body)
	}

	fmt.Fprintf(&b, "HasDo: %t\n", n.HasDo)
	fmt.Fprintf(&b, "DoLocation: %s\n", n.DoLocation.String())

	return b.String()
}

func (n AstTableIndexer) String() string {
	var b strings.Builder

	b.WriteString("TableIndexer\n")
	fmt.Fprintf(&b, "Location: %s\n", n.Location.String())
	writeChild(&b, "IndexType", n.IndexType)
	writeChild(&b, "ResultType", n.ResultType)
	fmt.Fprintf(&b, "Access: %q\n", n.Access)

	if n.AccessLocation != nil {
		fmt.Fprintf(&b, "AccessLocation: %s\n", n.AccessLocation.String())
	}

	return b.String()
}

func (n AstTableProp) String() string {
	var b strings.Builder

	b.WriteString("TableProp\n")
	b.WriteString(n.NodeLoc.String())
	fmt.Fprintf(&b, "Name: %q\n", n.Name.Value)
	writeChild(&b, "Type", n.Type)
	fmt.Fprintf(&b, "Access: %q\n", n.Access)

	if n.AccessLocation != nil {
		fmt.Fprintf(&b, "AccessLocation: %s\n", n.AccessLocation.String())
	}

	return b.String()
}

func (n AstTypeError) String() string {
	var b strings.Builder

	b.WriteString("TypeError\n")
	b.WriteString(n.NodeLoc.String())

	if len(n.Types) > 0 {
		writeChildren(&b, "Types", n.Types)
	}

	fmt.Fprintf(&b, "IsMissing: %t\n", n.IsMissing)
	fmt.Fprintf(&b, "MessageIndex: %d\n", n.MessageIndex)

	return b.String()
}

func (n AstTypeFunction) String() string {
	var b strings.Builder

	b.WriteString("TypeFunction\n")
	b.WriteString(n.NodeLoc.String())

	if len(n.Attributes) > 0 {
		writeChildren(&b, "Attributes", n.Attributes)
	}

	if len(n.Generics) > 0 {
		writeChildren(&b, "Generics", n.Generics)
	}

	if len(n.GenericPacks) > 0 {
		writeChildren(&b, "GenericPacks", n.GenericPacks)
	}

	writeChild(&b, "ArgTypes", n.ArgTypes)

	if len(n.ArgNames) > 0 {
		b.WriteString("ArgNames:\n")

		for _, name := range n.ArgNames {
			if name != nil {
				b.WriteString(indentStart(name.String(), 2))
				b.WriteByte('\n')
			}
		}
	}

	writeChild(&b, "ReturnTypes", n.ReturnTypes)

	return b.String()
}

func (n AstTypeGroup) String() string {
	var b strings.Builder

	b.WriteString("TypeGroup\n")
	b.WriteString(n.NodeLoc.String())
	writeChild(&b, "Type", n.Type)

	return b.String()
}

func (n AstTypeIntersection) String() string {
	var b strings.Builder

	b.WriteString("TypeIntersection\n")
	b.WriteString(n.NodeLoc.String())
	writeChildren(&b, "Types", n.Types)

	return b.String()
}

func (n AstTypeList) String() string {
	var b strings.Builder

	b.WriteString("TypeList\n")

	if len(n.Types) > 0 {
		writeChildren(&b, "Types", n.Types)
	}

	if n.TailType != nil {
		writeChild(&b, "TailType", *n.TailType)
	}

	return b.String()
}

func (n AstTypeOptional) String() string {
	var b strings.Builder

	b.WriteString("TypeOptional\n")
	b.WriteString(n.NodeLoc.String())

	return b.String()
}

func (n AstTypeOrPack) String() string {
	var b strings.Builder

	b.WriteString("TypeOrPack\n")

	if n.Type != nil {
		writeChild(&b, "Type", *n.Type)
	}

	if n.Pack != nil {
		writeChild(&b, "Pack", *n.Pack)
	}

	return b.String()
}

func (n AstTypePackExplicit) String() string {
	var b strings.Builder

	b.WriteString("TypePackExplicit\n")
	b.WriteString(n.NodeLoc.String())
	writeChild(&b, "Types", n.Types)

	if n.TailType != nil {
		writeChild(&b, "TailType", *n.TailType)
	}

	return b.String()
}

func (n AstTypePackGeneric) String() string {
	var b strings.Builder

	b.WriteString("TypePackGeneric\n")
	b.WriteString(n.NodeLoc.String())
	fmt.Fprintf(&b, "GenericName: %q\n", n.GenericName)

	return b.String()
}

func (n AstTypePackVariadic) String() string {
	var b strings.Builder

	b.WriteString("TypePackVariadic\n")
	b.WriteString(n.NodeLoc.String())
	b.WriteString("VariadicType:\n")
	b.WriteString(indentStart(n.VariadicType.String(), 2))

	return b.String()
}

func (n AstTypeReference) String() string {
	var b strings.Builder

	b.WriteString("TypeReference\n")
	b.WriteString(n.NodeLoc.String())
	fmt.Fprintf(&b, "HasParameterList: %t\n", n.HasParameterList)

	if n.Prefix != nil {
		fmt.Fprintf(&b, "Prefix: %q\n", *n.Prefix)
	}

	if n.PrefixLocation != nil {
		fmt.Fprintf(&b, "PrefixLocation: %s\n", n.PrefixLocation.String())
	}

	fmt.Fprintf(&b, "Name: %q\n", n.Name)
	fmt.Fprintf(&b, "NameLocation: %s\n", n.NameLocation.String())

	if len(n.Parameters) > 0 {
		writeChildren(&b, "Parameters", n.Parameters)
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

func (n AstTypeSingletonString) String() string {
	var b strings.Builder

	b.WriteString("TypeSingletonString\n")
	b.WriteString(n.NodeLoc.String())
	fmt.Fprintf(&b, "Value: %q\n", n.Value)

	return b.String()
}

func (n AstTypeTable) String() string {
	var b strings.Builder

	b.WriteString("TypeTable\n")
	b.WriteString(n.NodeLoc.String())

	if len(n.Props) > 0 {
		writeChildren(&b, "Props", n.Props)
	}

	if n.Indexer != nil {
		writeChild(&b, "Indexer", n.Indexer)
	}

	return b.String()
}

func (n AstTypeTypeof) String() string {
	var b strings.Builder

	b.WriteString("TypeTypeof\n")
	b.WriteString(n.NodeLoc.String())
	b.WriteString("Expr:\n")
	b.WriteString(indentStart(n.Expr.String(), 2))

	return b.String()
}

func (n AstTypeUnion) String() string {
	var b strings.Builder

	b.WriteString("TypeUnion\n")
	b.WriteString(n.NodeLoc.String())
	writeChildren(&b, "Types", n.Types)

	return b.String()
}
