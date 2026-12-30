package main

import "strings"

func (b AstStatBlock) Source() string {
	if !b.HasEnd {
		// the root chunk: sort leading game:GetService declarations
		return restoreRawNewlines(sourceStatListSorted(b.Body, b.Comments, true))
	}

	return "do" + appendEnd(sourceBlockBody(b))
}

func (a AstStatCompoundAssign) Source() string {
	var b strings.Builder

	b.WriteString(sourceExprPrec(a.Var, 0))
	b.WriteByte(' ')
	b.WriteString(sourceBinaryOp(a.Op))
	b.WriteString("=")

	value := sourceExprPrec(a.Value, 0)

	if _, ok := asIfElseExpr(sourceUnwrapGroup(a.Value)); ok {
		b.WriteByte('\n')
		b.WriteString(sourceIndent(value, 1))
	} else {
		b.WriteByte(' ')
		b.WriteString(value)
	}

	return b.String()
}

func (e AstStatError) Source() string {
	if len(e.Statements) > 0 {
		return sourceStatList(e.Statements, nil)
	}

	if len(e.Expressions) > 0 {
		return sourceExprList(e.Expressions)
	}

	return "--[[error]]"
}

func (e AstStatExpr) Source() string {
	return sourceExprPrec(e.Expr, 0)
}

func (f AstStatFunction) Source() string {
	var b strings.Builder

	b.WriteString(sourceAttrs(f.Func.Attributes))
	b.WriteString("function ")
	b.WriteString(sourceExprPrec(f.Name, precPrimary))
	b.WriteString(f.Func.sourceRest())

	return b.String()
}

// sourceIf renders an if statement with the given leading keyword, so nested else-if statements can be rendered as `elseif` chains.
func (i AstStatIf) sourceIf(keyword string) string {
	var b strings.Builder

	b.WriteString(keyword)
	b.WriteByte(' ')
	writeConditionLocal(&b, i.ConditionLocal, i.ConditionIsConst)

	// a condition over several lines keeps its then on a line of its own
	condition := sourceExprPrec(i.Condition, 0)

	b.WriteString(condition)

	if strings.Contains(condition, "\n") {
		b.WriteString("\nthen")
	} else {
		b.WriteString(" then")
	}

	switch thenBody := sourceBlockBody(i.ThenBody); {
	case i.ElseBody == nil:
		b.WriteString(appendEnd(thenBody))
	case isIfStat(i.ElseBody):
		b.WriteString(thenBody)

		elseIf, _ := asIfStat(i.ElseBody)

		b.WriteByte('\n')
		b.WriteString(elseIf.sourceIf("elseif"))
	default:
		b.WriteString(thenBody)
		b.WriteString("\nelse")

		var elseBody string

		if elseBlock, ok := asBlock(i.ElseBody); ok {
			elseBody = sourceBlockBody(*elseBlock)
		} else {
			elseBody = "\n" + sourceIndent(sourceStat(i.ElseBody), 1)
		}

		b.WriteString(appendEnd(elseBody))
	}

	return b.String()
}

func (i AstStatIf) Source() string {
	return i.sourceIf("if")
}

func (f AstStatLocalFunction) Source() string {
	var b strings.Builder

	b.WriteString(sourceAttrs(f.Func.Attributes))

	switch {
	case f.Name.IsExported:
		b.WriteString("export function ")
	case f.IsConst:
		b.WriteString("const function ")
	default:
		b.WriteString("local function ")
	}

	b.WriteString(f.Name.Name)
	b.WriteString(f.Func.sourceRest())

	return b.String()
}

func (r AstStatRepeat) Source() string {
	var b strings.Builder

	b.WriteString("repeat")

	if r.Body != nil {
		b.WriteString(sourceBlockBody(*r.Body))
	}

	b.WriteString("\nuntil ")
	b.WriteString(sourceExprPrec(r.Condition, 0))

	return b.String()
}

func (r AstStatReturn) Source() string {
	if len(r.List) == 0 {
		return "return" // a "return" return
	}

	list := sourceExprList(r.List)

	if sourceHasIfExpr(r.List) {
		return "return\n" + sourceIndent(list, 1)
	}

	return "return " + list
}

func (f AstStatTypeFunction) Source() string {
	var prefix string

	if f.Exported {
		prefix = "export "
	}

	return prefix + "type function " + f.Name + f.Body.sourceRest()
}

func (w AstStatWhile) Source() string {
	var b strings.Builder

	b.WriteString("while ")
	b.WriteString(sourceExprPrec(w.Condition, 0))
	b.WriteString(" do")

	var body string

	if w.Body != nil {
		body = sourceBlockBody(*w.Body)
	}

	b.WriteString(appendEnd(body))

	return b.String()
}

// -------------------------------------------------------------------------------- -- STATEMENTS --------------------------------------------------------------------------------
func (a AstStatAssign) Source() string {
	// `target = target op value` can be written as `target op= value` when the target is safe to evaluate once
	if len(a.Vars) == 1 && len(a.Values) == 1 {
		if compound, ok := sourceCompoundAssign(a.Vars[0], a.Values[0]); ok {
			return compound.Source()
		}
	}

	var b strings.Builder

	b.WriteString(sourceExprList(a.Vars))
	writeAssignedValue(&b, a.Values)

	return b.String()
}

func (f AstStatDeclareFunction) Source() string {
	var b strings.Builder

	b.WriteString(sourceAttrs(f.Attributes))
	b.WriteString("declare function ")
	b.WriteString(f.Name)

	if generics := sourceGenerics(f.Generics, f.GenericPacks); generics != "" {
		b.WriteString("<")
		b.WriteString(generics)
		b.WriteString(">")
	}

	b.WriteString("(")
	b.WriteString(sourceDeclareParams(f.Params, f.ParamNames, f.Vararg))
	b.WriteString(")")

	if f.RetTypes != nil {
		writeAnnotation(&b, f.RetTypes.Source())
	}

	return b.String()
}

func (g AstStatDeclareGlobal) Source() string {
	return "declare " + g.Name + ": " + g.Type.Source()
}

func (t AstStatDeclareExternType) Source() string {
	var b strings.Builder

	b.WriteString("declare extern type ")
	b.WriteString(t.Name)

	if t.SuperName != nil {
		b.WriteString(" extends ")
		b.WriteString(*t.SuperName)
	}

	b.WriteString(" with")

	for _, prop := range t.Props {
		b.WriteByte('\n')
		b.WriteString(sourceIndent(prop.Source(), 1))
	}

	if t.Indexer != nil {
		b.WriteByte('\n')
		b.WriteString(sourceIndent(t.Indexer.Source(), 1))
	}

	b.WriteString("\nend")

	return b.String()
}

func (p AstDeclaredExternTypeProperty) Source() string {
	name := p.Name.Value

	if !p.IsMethod {
		return name + ": " + p.Ty.Source()
	}

	if fn, ok := p.Ty.(AstTypeFunction); ok {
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

	return "function " + name + ": " + p.Ty.Source()
}

func (f AstStatFor) Source() string {
	var b strings.Builder

	b.WriteString("for ")

	if f.Var != nil {
		b.WriteString(f.Var.Source())
	}

	b.WriteString(" = ")
	b.WriteString(sourceExprPrec(f.From, 0))
	b.WriteString(", ")
	b.WriteString(sourceExprPrec(f.To, 0))

	if f.Step != nil {
		b.WriteString(", ")
		b.WriteString(sourceExprPrec(f.Step, 0))
	}

	b.WriteString(" do")

	var body string

	if f.Body != nil {
		body = sourceBlockBody(*f.Body)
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

func (l AstStatLocal) Source() string {
	var b strings.Builder

	switch {
	case l.IsExported && l.IsConst:
		b.WriteString("export const ")
	case l.IsExported:
		b.WriteString("export local ")
	case l.IsConst:
		b.WriteString("const ")
	default:
		b.WriteString("local ")
	}

	vars := make([]string, len(l.Vars))

	for i := range l.Vars {
		vars[i] = l.Vars[i].Source()
	}

	b.WriteString(strings.Join(vars, ", "))

	if len(l.Values) > 0 {
		writeAssignedValue(&b, l.Values)
	}

	return b.String()
}

func (a AstStatTypeAlias) Source() string {
	var b strings.Builder

	if a.Exported {
		b.WriteString("export ")
	}

	b.WriteString("type ")
	b.WriteString(a.Name)

	if generics := sourceGenerics(a.Generics, a.GenericPacks); generics != "" {
		b.WriteString("<")
		b.WriteString(generics)
		b.WriteString(">")
	}

	// multi-line types start on their own line, unless they open a block such as a table type
	typeSource := a.Type.Source()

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
