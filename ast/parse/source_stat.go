package main

import "strings"

func (n AstStatBlock) Source() string {
	if !n.HasEnd {
		// the root chunk: sort leading game:GetService declarations
		return restoreRawNewlines(sourceStatListSorted(n.Body, n.Comments, true))
	}

	return "do" + appendEnd(sourceBlockBody(n))
}

func (n AstStatCompoundAssign) Source() string {
	var b strings.Builder

	b.WriteString(sourceExprPrec(n.Var, 0))
	b.WriteByte(' ')
	b.WriteString(sourceBinaryOp(n.Op))
	b.WriteString("=")

	value := sourceExprPrec(n.Value, 0)

	if _, ok := asIfElseExpr(sourceUnwrapGroup(n.Value)); ok {
		b.WriteByte('\n')
		b.WriteString(sourceIndent(value, 1))
	} else {
		b.WriteByte(' ')
		b.WriteString(value)
	}

	return b.String()
}

func (n AstStatError) Source() string {
	if len(n.Statements) > 0 {
		return sourceStatList(n.Statements, nil)
	}

	if len(n.Expressions) > 0 {
		return sourceExprList(n.Expressions)
	}

	return "--[[error]]"
}

func (n AstStatExpr) Source() string {
	return sourceExprPrec(n.Expr, 0)
}

func (n AstStatFunction) Source() string {
	var b strings.Builder

	b.WriteString(sourceAttrs(n.Func.Attributes))
	b.WriteString("function ")
	b.WriteString(sourceExprPrec(n.Name, precPrimary))
	b.WriteString(n.Func.sourceRest())

	return b.String()
}

// sourceIf renders an if statement with the given leading keyword, so nested else-if statements can be rendered as `elseif` chains.
func (n AstStatIf) sourceIf(keyword string) string {
	var b strings.Builder

	b.WriteString(keyword)
	b.WriteByte(' ')
	writeConditionLocal(&b, n.ConditionLocal, n.ConditionIsConst)

	// a condition over several lines keeps its then on a line of its own
	condition := sourceExprPrec(n.Condition, 0)

	b.WriteString(condition)

	if strings.Contains(condition, "\n") {
		b.WriteString("\nthen")
	} else {
		b.WriteString(" then")
	}

	switch thenBody := sourceBlockBody(n.ThenBody); {
	case n.ElseBody == nil:
		b.WriteString(appendEnd(thenBody))
	case isIfStat(n.ElseBody):
		b.WriteString(thenBody)

		elseIf, _ := asIfStat(n.ElseBody)

		b.WriteByte('\n')
		b.WriteString(elseIf.sourceIf("elseif"))
	default:
		b.WriteString(thenBody)
		b.WriteString("\nelse")

		var elseBody string

		if elseBlock, ok := asBlock(n.ElseBody); ok {
			elseBody = sourceBlockBody(*elseBlock)
		} else {
			elseBody = "\n" + sourceIndent(sourceStat(n.ElseBody), 1)
		}

		b.WriteString(appendEnd(elseBody))
	}

	return b.String()
}

func (n AstStatIf) Source() string {
	return n.sourceIf("if")
}

func (n AstStatLocalFunction) Source() string {
	var b strings.Builder

	b.WriteString(sourceAttrs(n.Func.Attributes))

	switch {
	case n.Name.IsExported:
		b.WriteString("export function ")
	case n.IsConst:
		b.WriteString("const function ")
	default:
		b.WriteString("local function ")
	}

	b.WriteString(n.Name.Name)
	b.WriteString(n.Func.sourceRest())

	return b.String()
}

func (n AstStatRepeat) Source() string {
	var b strings.Builder

	b.WriteString("repeat")

	if n.Body != nil {
		b.WriteString(sourceBlockBody(*n.Body))
	}

	b.WriteString("\nuntil ")
	b.WriteString(sourceExprPrec(n.Condition, 0))

	return b.String()
}

func (n AstStatReturn) Source() string {
	if len(n.List) == 0 {
		return "return" // a "return" return
	}

	list := sourceExprList(n.List)

	if sourceHasIfExpr(n.List) {
		return "return\n" + sourceIndent(list, 1)
	}

	return "return " + list
}

func (n AstStatTypeFunction) Source() string {
	var prefix string

	if n.Exported {
		prefix = "export "
	}

	return prefix + "type function " + n.Name + n.Body.sourceRest()
}

func (n AstStatWhile) Source() string {
	var b strings.Builder

	b.WriteString("while ")
	b.WriteString(sourceExprPrec(n.Condition, 0))
	b.WriteString(" do")

	var body string

	if n.Body != nil {
		body = sourceBlockBody(*n.Body)
	}

	b.WriteString(appendEnd(body))

	return b.String()
}

// -------------------------------------------------------------------------------- -- STATEMENTS --------------------------------------------------------------------------------

func (n AstStatAssign) Source() string {
	// `target = target op value` can be written as `target op= value` when the target is safe to evaluate once
	if len(n.Vars) == 1 && len(n.Values) == 1 {
		if compound, ok := sourceCompoundAssign(n.Vars[0], n.Values[0]); ok {
			return compound.Source()
		}
	}

	var b strings.Builder

	b.WriteString(sourceExprList(n.Vars))
	writeAssignedValue(&b, n.Values)

	return b.String()
}

func (n AstStatDeclareFunction) Source() string {
	var b strings.Builder

	b.WriteString(sourceAttrs(n.Attributes))
	b.WriteString("declare function ")
	b.WriteString(n.Name)

	if generics := sourceGenerics(n.Generics, n.GenericPacks); generics != "" {
		b.WriteString("<")
		b.WriteString(generics)
		b.WriteString(">")
	}

	b.WriteString("(")
	b.WriteString(sourceDeclareParams(n.Params, n.ParamNames, n.Vararg))
	b.WriteString(")")

	if n.RetTypes != nil {
		writeAnnotation(&b, n.RetTypes.Source())
	}

	return b.String()
}

func (n AstStatDeclareGlobal) Source() string {
	return "declare " + n.Name + ": " + n.Type.Source()
}

func (n AstStatDeclareExternType) Source() string {
	var b strings.Builder

	b.WriteString("declare extern type ")
	b.WriteString(n.Name)

	if n.SuperName != nil {
		b.WriteString(" extends ")
		b.WriteString(*n.SuperName)
	}

	b.WriteString(" with")

	for _, prop := range n.Props {
		b.WriteByte('\n')
		b.WriteString(sourceIndent(prop.Source(), 1))
	}

	if n.Indexer != nil {
		b.WriteByte('\n')
		b.WriteString(sourceIndent(n.Indexer.Source(), 1))
	}

	b.WriteString("\nend")

	return b.String()
}

func (n AstDeclaredExternTypeProperty) Source() string {
	name := n.Name.Value

	if !n.IsMethod {
		return name + ": " + n.Ty.Source()
	}

	if fn, ok := n.Ty.(AstTypeFunction); ok {
		params, ret := fn.sourceParamsAndReturn()
		// declared methods require `self` as the unannotated first parameter
		if params == "" {
			params = "self"
		} else {
			params = "self, " + params
		}

		var b strings.Builder

		b.WriteString("function ")
		b.WriteString(name)
		b.WriteString("(")
		b.WriteString(params)
		b.WriteString(")")
		writeAnnotation(&b, ret)

		return b.String()
	}

	return "function " + name + ": " + n.Ty.Source()
}

func (n AstStatFor) Source() string {
	var b strings.Builder

	b.WriteString("for ")

	if n.Var != nil {
		b.WriteString(n.Var.Source())
	}

	b.WriteString(" = ")
	b.WriteString(sourceExprPrec(n.From, 0))
	b.WriteString(", ")
	b.WriteString(sourceExprPrec(n.To, 0))

	if n.Step != nil {
		b.WriteString(", ")
		b.WriteString(sourceExprPrec(n.Step, 0))
	}

	b.WriteString(" do")

	var body string

	if n.Body != nil {
		body = sourceBlockBody(*n.Body)
	}

	b.WriteString(appendEnd(body))

	return b.String()
}

func (n AstStatForIn) Source() string {
	var b strings.Builder

	b.WriteString("for ")

	vars := make([]string, len(n.Vars))

	for i, v := range n.Vars {
		if v != nil {
			vars[i] = v.Source()
		}
	}

	b.WriteString(strings.Join(vars, ", "))
	b.WriteString(" in ")
	b.WriteString(sourceExprList(n.Values))
	b.WriteString(" do")

	var body string

	if n.Body != nil {
		body = sourceBlockBody(*n.Body)
	}

	b.WriteString(appendEnd(body))

	return b.String()
}

func (n AstStatLocal) Source() string {
	var b strings.Builder

	switch {
	case n.IsExported && n.IsConst:
		b.WriteString("export const ")
	case n.IsExported:
		b.WriteString("export local ")
	case n.IsConst:
		b.WriteString("const ")
	default:
		b.WriteString("local ")
	}

	vars := make([]string, len(n.Vars))

	for i := range n.Vars {
		vars[i] = n.Vars[i].Source()
	}

	b.WriteString(strings.Join(vars, ", "))

	if len(n.Values) > 0 {
		writeAssignedValue(&b, n.Values)
	}

	return b.String()
}

func (n AstStatTypeAlias) Source() string {
	var b strings.Builder

	if n.Exported {
		b.WriteString("export ")
	}

	b.WriteString("type ")
	b.WriteString(n.Name)

	if generics := sourceGenerics(n.Generics, n.GenericPacks); generics != "" {
		b.WriteString("<")
		b.WriteString(generics)
		b.WriteString(">")
	}

	// multi-line types start on their own line, unless they open a block such as a table type
	typeSource := n.Type.Source()

	b.WriteString(" =")

	if strings.Contains(typeSource, "\n") && !sourceTypeStartsInline(typeSource) {
		b.WriteByte('\n')
		b.WriteString(sourceIndent(typeSource, 1))
	} else {
		b.WriteByte(' ')
		b.WriteString(typeSource)
	}

	return b.String()
}
