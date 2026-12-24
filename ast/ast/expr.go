package ast

import (
	"fmt"
	"strings"
)

type (
	AstExprBinary struct {
		NodeLoc

		Op string `json:"op"`
		Left Child `json:"left"`
		Right Child `json:"right"`
	}

	AstExprCall struct {
		NodeLoc

		Func Child `json:"func"`
		Args []Child `json:"args"`
		Self bool `json:"self"`
		ArgLocation Location `json:"argLocation"`
	}

	AstExprConstantBool struct {
		NodeLoc

		Value bool `json:"value"`
	}

	AstExprConstantInteger struct {
		NodeLoc

		Value int64 `json:"value"`
	}

	AstExprConstantNil struct {
		NodeLoc
	}

	AstExprConstantNumber struct {
		NodeLoc

		Value Number `json:"value"`
	}

	AstExprConstantString struct {
		NodeLoc

		Value String `json:"value"`
	}

	AstExprFunction struct {
		NodeLoc

		Attributes []AstAttr `json:"attributes"`
		Generics []GenericType `json:"generics"`
		GenericPacks []GenericTypePack `json:"genericPacks"`
		Args []AstLocal `json:"args"`
		ReturnAnnotation Child `json:"returnAnnotation"`
		Vararg bool `json:"vararg"`
		VarargLocation Location `json:"varargLocation"`
		VarargAnnotation Child `json:"varargAnnotation"`
		Body AstStatBlock `json:"body"`
		FunctionDepth int `json:"functionDepth"`
		Debugname string `json:"debugname"`
	}

	AstExprGlobal struct {
		NodeLoc

		Global string `json:"global"`
	}

	AstExprGroup struct {
		NodeLoc

		Expr Child `json:"expr"` // only contains one expression right? strange when you first think about it
	}

	AstExprIfElse struct {
		NodeLoc

		Condition Child `json:"condition"`
		HasThen bool `json:"hasThen"`
		TrueExpr Child `json:"trueExpr"`
		HasElse bool `json:"hasElse"`
		FalseExpr Child `json:"falseExpr"`
		ConditionLocal *AstLocal `json:"conditionLocal"`
	}

	AstExprIndexExpr struct {
		NodeLoc

		Expr Child `json:"expr"`
		Index Child `json:"index"`
	}

	AstExprIndexName struct {
		NodeLoc

		Expr Child `json:"expr"`
		Index string `json:"index"`
		IndexLocation Location `json:"indexLocation"`
		Op string `json:"op"`
	}

	AstExprInterpString struct {
		NodeLoc

		Strings []String `json:"strings"`
		Expressions []Child `json:"expressions"`
	}

	AstExprLocal struct {
		NodeLoc

		Local AstLocal `json:"local"`
	}

	AstExprTable struct {
		NodeLoc

		Items []AstExprTableItem `json:"items"`
	}

	AstExprTableItem struct {
		ASTNode

		Kind string `json:"kind"`
		Key Child `json:"key"`
		Value Child `json:"value"`
	}

	AstExprTypeAssertion struct {
		NodeLoc

		Expr Child `json:"expr"`
		Annotation Child `json:"annotation"`
	}

	AstExprUnary struct {
		NodeLoc

		Op string `json:"op"`
		Expr Child `json:"expr"`
	}

	AstExprVarargs struct {
		NodeLoc
	}

	AstAttr struct {
		NodeLoc

		Name string `json:"name"`
	}

	AstLocal struct {
		NodeLoc

		LuauType Child `json:"luauType"`
		Name string `json:"name"`
		IsConst bool `json:"isConst"`
	}
)

// sourceList renders comma-separated nodes.
func sourceList[T interface{ Source(int) string }](nodes []T, indent int) string {
	parts := make([]string, len(nodes))

	for i, node := range nodes {
		parts[i] = node.Source(indent)
	}

	return strings.Join(parts, ", ")
}

func (n AstExprBinary) String() string {
	return n.describe(describeField("Op", n.Op), describeNodes("Left", n.Left), describeNodes("Right", n.Right))
}

func (n AstExprBinary) Source(indent int) string {
	return fmt.Sprintf("%s %s %s", n.Left.Source(indent), BinopToSource(n.Op), n.Right.Source(indent))
}

func (n AstExprCall) String() string {
	return n.describe(describeNodes("Func", n.Func), describeNodes("Args", n.Args...), describeField("Self", n.Self), describeField("ArgLocation", n.ArgLocation))
}

func (n AstExprCall) Source(indent int) string {
	return n.Func.Source(indent) + "(" + sourceList(n.Args, indent) + ")"
}

func (n AstExprConstantBool) String() string {
	return n.describe(describeField("Value", n.Value))
}

func (n AstExprConstantBool) Source(int) string {
	return fmt.Sprint(n.Value)
}

func (n AstExprConstantInteger) String() string {
	return n.describe(describeField("Value", n.Value))
}

func (n AstExprConstantInteger) Source(int) string {
	return fmt.Sprintf("%di", n.Value)
}

func (n AstExprConstantNil) String() string {
	return n.describe()
}

func (n AstExprConstantNil) Source(int) string {
	return "nil" // nil
}

func (n AstExprConstantNumber) String() string {
	return n.describe(describeField("Value", fmt.Sprintf("%f", n.Value)))
}

func (n AstExprConstantNumber) Source(int) string {
	return NumberToSource(n.Value)
}

func (n AstExprConstantString) String() string {
	return n.describe(describeField("Value", n.Value))
}

func (n AstExprConstantString) Source(int) string {
	return StringToSource(string(n.Value))
}

func (n AstExprFunction) String() string {
	return n.describe(
		describeNodes("Attributes", n.Attributes...),
		describeNodes("Generics", n.Generics...),
		describeNodes("GenericPacks", n.GenericPacks...),
		describeNodes("Args", n.Args...),
		describeOptional("ReturnAnnotation", n.ReturnAnnotation),
		describeField("Vararg", n.Vararg),
		describeField("VarargLocation", n.VarargLocation),
		describeNodes("Body", n.Body),
		describeField("FunctionDepth", n.FunctionDepth),
		describeField("Debugname", n.Debugname),
	)
}

// sourceRest renders a function from its generics onwards, without the function keyword or attributes.
func (n AstExprFunction) sourceRest(indent int) string {
	args := make([]string, 0, len(n.Args)+1)

	for _, arg := range n.Args {
		args = append(args, arg.Source(indent))
	}

	if n.Vararg {
		vararg := "..."

		// a variadic type starts with ... too, but it isn't written twice
		if n.VarargAnnotation.Node != nil {
			vararg += ": " + strings.TrimPrefix(n.VarargAnnotation.Source(indent), "...")
		}

		args = append(args, vararg)
	}

	var ret string

	if n.ReturnAnnotation.Node != nil {
		ret = ": " + n.ReturnAnnotation.Source(indent)
	}

	return fmt.Sprintf("%s(%s)%s\n%s\n%send", sourceGenerics(n.Generics, n.GenericPacks), strings.Join(args, ", "), ret, n.Body.Source(indent+1), IndentSize(indent))
}

func (n AstExprFunction) Source(indent int) string {
	var b strings.Builder

	for _, attr := range n.Attributes {
		b.WriteString(attr.Source(indent))
		b.WriteByte(' ')
	}

	b.WriteString("function")
	b.WriteString(n.sourceRest(indent))

	return b.String()
}

// sourceStat renders a function statement, with its attributes on the lines above it. The keyword is everything written before the name.
func (n AstExprFunction) sourceStat(keyword, name string, indent int) string {
	var b strings.Builder

	for _, attr := range n.Attributes {
		b.WriteString(IndentSize(indent))
		b.WriteString(attr.Source(indent))
		b.WriteByte('\n')
	}

	b.WriteString(IndentSize(indent))
	b.WriteString(keyword)
	b.WriteString(name)
	b.WriteString(n.sourceRest(indent))

	return b.String()
}

func (n AstExprGlobal) String() string {
	return n.describe(describeField("Global", n.Global))
}

func (n AstExprGlobal) Source(int) string {
	return n.Global
}

func (n AstExprGroup) String() string {
	return n.describe(describeNodes("Expr", n.Expr))
}

func (n AstExprGroup) Source(indent int) string {
	return "(" + n.Expr.Source(indent) + ")"
}

func (n AstExprIfElse) String() string {
	return n.describe(
		describeNodes("Condition", n.Condition),
		describeField("HasThen", n.HasThen),
		describeNodes("TrueExpr", n.TrueExpr),
		describeField("HasElse", n.HasElse),
		describeNodes("FalseExpr", n.FalseExpr),
	)
}

// sourceCondition renders the condition of an if, which can declare a local.
func sourceCondition(local *AstLocal, condition Child, indent int) string {
	if local == nil {
		return condition.Source(indent)
	}

	return local.keyword() + local.Source(indent) + " = " + condition.Source(indent)
}

func (n AstExprIfElse) Source(indent int) string {
	elseKeyword := "else "

	if _, ok := n.FalseExpr.Node.(AstExprIfElse); ok {
		elseKeyword = "else"
	}

	return fmt.Sprintf("if %s then %s %s%s", sourceCondition(n.ConditionLocal, n.Condition, indent), n.TrueExpr.Source(indent), elseKeyword, n.FalseExpr.Source(indent))
}

func (n AstExprIndexExpr) String() string {
	return n.describe(describeNodes("Expr", n.Expr), describeNodes("Index", n.Index))
}

func (n AstExprIndexExpr) Source(indent int) string {
	return n.Expr.Source(indent) + "[" + n.Index.Source(indent) + "]"
}

func (n AstExprIndexName) String() string {
	return n.describe(describeNodes("Expr", n.Expr), describeField("Index", n.Index))
}

func (n AstExprIndexName) Source(indent int) string {
	return n.Expr.Source(indent) + n.Op + n.Index
}

func (n AstExprInterpString) String() string {
	var b strings.Builder

	for _, str := range n.Strings {
		b.WriteByte('\n')
		b.WriteString(indentStart(string(str)))
	}

	return n.describe("\nStrings:", b.String(), describeNodes("Expressions", n.Expressions...))
}

func (n AstExprInterpString) Source(indent int) string {
	var b strings.Builder

	b.WriteByte('`')

	for i, part := range n.Strings {
		b.WriteString(escapeString(string(part), "`{"))

		if i < len(n.Expressions) {
			expr := n.Expressions[i].Source(indent)

			b.WriteByte('{')

			// Luau rejects {{ in an interpolated string
			if expr[0] == '{' {
				b.WriteByte(' ')
			}

			b.WriteString(expr)
			b.WriteByte('}')
		}
	}

	b.WriteByte('`')

	return b.String()
}

func (n AstExprLocal) String() string {
	return n.describe(describeNodes("Local", n.Local))
}

func (n AstExprLocal) Source(int) string {
	return n.Local.Name
}

func (n AstExprTable) String() string {
	return n.describe(describeNodes("Items", n.Items...))
}

func (n AstExprTable) Source(indent int) string {
	if len(n.Items) == 0 {
		return "{}"
	}

	return "{ " + sourceList(n.Items, indent) + " }"
}

func (n AstExprTableItem) String() string {
	return n.ASTNode.String() + describeField("Kind", n.Kind) + describeOptional("Key", n.Key) + describeNodes("Value", n.Value)
}

func (n AstExprTableItem) Source(indent int) string {
	value := n.Value.Source(indent)

	if n.Key.Node == nil {
		return value
	}

	if key, ok := n.Key.Node.(AstExprConstantString); ok && n.Kind == "record" {
		return string(key.Value) + " = " + value
	}

	return "[" + n.Key.Source(indent) + "] = " + value
}

func (n AstExprTypeAssertion) String() string {
	return n.describe(describeNodes("Expr", n.Expr), describeNodes("Annotation", n.Annotation))
}

func (n AstExprTypeAssertion) Source(indent int) string {
	return n.Expr.Source(indent) + " :: " + n.Annotation.Source(indent)
}

func (n AstExprUnary) String() string {
	return n.describe(describeField("Op", n.Op), describeNodes("Expr", n.Expr))
}

func (n AstExprUnary) Source(indent int) string {
	return UnopToSource(n.Op) + n.Expr.Source(indent)
}

func (n AstExprVarargs) String() string {
	return n.describe()
}

func (n AstExprVarargs) Source(int) string {
	return "..."
}

func (a AstAttr) String() string {
	return a.describe(describeField("Name", a.Name))
}

func (a AstAttr) Source(int) string {
	return "@" + a.Name // they're called @ributes for a reason
}

func (n AstLocal) String() string {
	return strings.TrimPrefix(describeOptional("LuauType", n.LuauType), "\n") + describeField("Name", n.Name) + "\n" + n.describe()
}

// keyword gives the keyword that declares a local.
func (n AstLocal) keyword() string {
	if n.IsConst {
		return "const "
	}

	return "local "
}

// Source renders the declaration of a local, with its type when it has one.
func (n AstLocal) Source(indent int) string {
	if n.LuauType.Node == nil {
		return n.Name
	}

	return n.Name + ": " + n.LuauType.Source(indent)
}
