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

func (a AstAttr) Source(int) string {
	return "@" + a.Name // they're called @ributes for a reason
}

func (a AstAttr) String() string {
	return a.describe(describeField("Name", a.Name))
}

func (b AstExprBinary) String() string {
	return b.describe(describeField("Op", b.Op), describeNodes("Left", b.Left), describeNodes("Right", b.Right))
}

func (c AstExprCall) String() string {
	return c.describe(describeNodes("Func", c.Func), describeNodes("Args", c.Args...), describeField("Self", c.Self), describeField("ArgLocation", c.ArgLocation))
}

func (b AstExprConstantBool) Source(int) string {
	return fmt.Sprint(b.Value)
}

func (b AstExprConstantBool) String() string {
	return b.describe(describeField("Value", b.Value))
}

func (AstExprConstantNil) Source(int) string {
	return "nil" // nil
}

func (n AstExprConstantNil) String() string {
	return n.describe()
}

func (n AstExprConstantNumber) Source(int) string {
	return NumberToSource(n.Value)
}

func (n AstExprConstantNumber) String() string {
	return n.describe(describeField("Value", fmt.Sprintf("%f", n.Value)))
}

func (s AstExprConstantString) Source(int) string {
	return StringToSource(string(s.Value))
}

func (s AstExprConstantString) String() string {
	return s.describe(describeField("Value", s.Value))
}

func (f AstExprFunction) String() string {
	return f.describe(describeNodes("Attributes", f.Attributes...), describeNodes("Generics", f.Generics...), describeNodes("GenericPacks", f.GenericPacks...), describeNodes("Args", f.Args...), describeOptional("ReturnAnnotation", f.ReturnAnnotation), describeField("Vararg", f.Vararg), describeField("VarargLocation", f.VarargLocation), describeNodes("Body", f.Body), describeField("FunctionDepth", f.FunctionDepth), describeField("Debugname", f.Debugname))
}

func (g AstExprGlobal) Source(int) string {
	return g.Global
}

func (g AstExprGlobal) String() string {
	return g.describe(describeField("Global", g.Global))
}

func (g AstExprGroup) String() string {
	return g.describe(describeNodes("Expr", g.Expr))
}

func (e AstExprIfElse) String() string {
	return e.describe(describeNodes("Condition", e.Condition), describeField("HasThen", e.HasThen), describeNodes("TrueExpr", e.TrueExpr), describeField("HasElse", e.HasElse), describeNodes("FalseExpr", e.FalseExpr))
}

func (e AstExprIndexExpr) String() string {
	return e.describe(describeNodes("Expr", e.Expr), describeNodes("Index", e.Index))
}

func (n AstExprIndexName) String() string {
	return n.describe(describeNodes("Expr", n.Expr), describeField("Index", n.Index))
}

func (l AstExprLocal) Source(int) string {
	return l.Local.Name
}

func (l AstExprLocal) String() string {
	return l.describe(describeNodes("Local", l.Local))
}

func (t AstExprTable) String() string {
	return t.describe(describeNodes("Items", t.Items...))
}

func (a AstExprTypeAssertion) String() string {
	return a.describe(describeNodes("Expr", a.Expr), describeNodes("Annotation", a.Annotation))
}

func (u AstExprUnary) String() string {
	return u.describe(describeField("Op", u.Op), describeNodes("Expr", u.Expr))
}

func (AstExprVarargs) Source(int) string {
	return "..."
}

func (v AstExprVarargs) String() string {
	return v.describe()
}

func (l AstLocal) String() string {
	return strings.TrimPrefix(describeOptional("LuauType", l.LuauType), "\n") + describeField("Name", l.Name) + "\n" + l.describe()
}

func (s AstExprInterpString) String() string {
	var b strings.Builder

	for _, str := range s.Strings {
		b.WriteByte('\n')
		b.WriteString(indentStart(string(str)))
	}

	return s.describe("\nStrings:", b.String(), describeNodes("Expressions", s.Expressions...))
}

func (i AstExprTableItem) String() string {
	return i.ASTNode.String() + describeField("Kind", i.Kind) + describeOptional("Key", i.Key) + describeNodes("Value", i.Value)
}

// keyword gives the keyword that declares a local.
func (l AstLocal) keyword() string {
	if l.IsConst {
		return "const "
	}

	return "local "
}

// sourceList renders comma-separated nodes.
func sourceList[T interface {
	Source(int) string
}](nodes []T, indent int) string {
	parts := make([]string, len(nodes))

	for i, node := range nodes {
		parts[i] = node.Source(indent)
	}

	return strings.Join(parts, ", ")
}

func (b AstExprBinary) Source(indent int) string {
	return fmt.Sprintf("%s %s %s", b.Left.Source(indent), BinopToSource(b.Op), b.Right.Source(indent))
}

func (c AstExprCall) Source(indent int) string {
	return c.Func.Source(indent) + "(" + sourceList(c.Args, indent) + ")"
}

// sourceRest renders a function from its generics onwards, without the function keyword or attributes.
func (f AstExprFunction) sourceRest(indent int) string {
	args := make([]string, 0, len(f.Args)+1)

	for _, arg := range f.Args {
		args = append(args, arg.Source(indent))
	}

	if f.Vararg {
		vararg := "..."

		// a variadic type starts with ... too, but it isn't written twice
		if f.VarargAnnotation.Node != nil {
			vararg += ": " + strings.TrimPrefix(f.VarargAnnotation.Source(indent), "...")
		}

		args = append(args, vararg)
	}

	var ret string

	if f.ReturnAnnotation.Node != nil {
		ret = ": " + f.ReturnAnnotation.Source(indent)
	}

	return fmt.Sprintf("%s(%s)%s\n%s\n%send", sourceGenerics(f.Generics, f.GenericPacks), strings.Join(args, ", "), ret, f.Body.Source(indent+1), IndentSize(indent))
}

func (f AstExprFunction) Source(indent int) string {
	var b strings.Builder

	for _, attr := range f.Attributes {
		b.WriteString(attr.Source(indent))
		b.WriteByte(' ')
	}

	b.WriteString("function")
	b.WriteString(f.sourceRest(indent))

	return b.String()
}

func (g AstExprGroup) Source(indent int) string {
	return "(" + g.Expr.Source(indent) + ")"
}

// sourceCondition renders the condition of an if, which can declare a local.
func sourceCondition(local *AstLocal, condition Child, indent int) string {
	if local == nil {
		return condition.Source(indent)
	}

	return local.keyword() + local.Source(indent) + " = " + condition.Source(indent)
}

func (e AstExprIfElse) Source(indent int) string {
	elseKeyword := "else "

	if _, ok := e.FalseExpr.Node.(AstExprIfElse); ok {
		elseKeyword = "else"
	}

	return fmt.Sprintf("if %s then %s %s%s", sourceCondition(e.ConditionLocal, e.Condition, indent), e.TrueExpr.Source(indent), elseKeyword, e.FalseExpr.Source(indent))
}

func (e AstExprIndexExpr) Source(indent int) string {
	return e.Expr.Source(indent) + "[" + e.Index.Source(indent) + "]"
}

func (n AstExprIndexName) Source(indent int) string {
	return n.Expr.Source(indent) + n.Op + n.Index
}

func (s AstExprInterpString) Source(indent int) string {
	var b strings.Builder

	b.WriteByte('`')

	for i, part := range s.Strings {
		b.WriteString(escapeString(string(part), "`{"))

		if i < len(s.Expressions) {
			expr := s.Expressions[i].Source(indent)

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

func (t AstExprTable) Source(indent int) string {
	if len(t.Items) == 0 {
		return "{}"
	}

	return "{ " + sourceList(t.Items, indent) + " }"
}

func (i AstExprTableItem) Source(indent int) string {
	value := i.Value.Source(indent)

	if i.Key.Node == nil {
		return value
	}

	if key, ok := i.Key.Node.(AstExprConstantString); ok && i.Kind == "record" {
		return string(key.Value) + " = " + value
	}

	return "[" + i.Key.Source(indent) + "] = " + value
}

func (a AstExprTypeAssertion) Source(indent int) string {
	return a.Expr.Source(indent) + " :: " + a.Annotation.Source(indent)
}

func (u AstExprUnary) Source(indent int) string {
	return UnopToSource(u.Op) + u.Expr.Source(indent)
}

// Source renders the declaration of a local, with its type when it has one.
func (l AstLocal) Source(indent int) string {
	if l.LuauType.Node == nil {
		return l.Name
	}

	return l.Name + ": " + l.LuauType.Source(indent)
}

// sourceStat renders a function statement, with its attributes on the lines above it. The keyword is everything written before the name.
func (f AstExprFunction) sourceStat(keyword, name string, indent int) string {
	var b strings.Builder

	for _, attr := range f.Attributes {
		b.WriteString(IndentSize(indent))
		b.WriteString(attr.Source(indent))
		b.WriteByte('\n')
	}

	b.WriteString(IndentSize(indent))
	b.WriteString(keyword)
	b.WriteString(name)
	b.WriteString(f.sourceRest(indent))

	return b.String()
}
