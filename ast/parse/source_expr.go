package main

import "strings"

func (b AstExprBinary) Source() string {
	if op := BinaryOp(b.Op); op == BinaryOp_And || op == BinaryOp_Or {
		if split, ok := sourceLogicalChain(b); ok {
			return split
		}
	}

	return sourceBinaryInline(b)
}

func (e AstExprError) Source() string {
	if len(e.Expressions) > 0 {
		return sourceExprPrec(e.Expressions[0], 0)
	}

	return "nil"
}

func (e AstExprIndexExpr) Source() string {
	index := sourceExprPrec(e.Index, 0)
	if strings.Contains(index, "\n") {
		return sourceExprPostfix(e.Expr) + "[\n" + sourceIndent(index, 1) + "\n]"
	}

	return sourceExprPostfix(e.Expr) + "[" + index + "]"
}

func (n AstExprIndexName) Source() string {
	return sourceExprPostfix(n.Expr) + string(n.Op) + n.Index
}

func (i AstExprInstantiate) Source() string {
	return sourceExprPostfix(i.Expr) + "<<" + sourceTypeOrPackList(i.TypeArguments) + ">>"
}

func (s AstExprInterpString) Source() string {
	var b strings.Builder

	b.WriteByte('`')

	for i, str := range s.Strings {
		b.WriteString(sourceInterpStringPart(str))

		if i < len(s.Expressions) {
			if expr := sourceExprPrec(s.Expressions[i], 0); strings.Contains(expr, "\n") {
				b.WriteString("{\n")
				b.WriteString(sourceIndent(expr, 1))
				b.WriteString("\n}")
			} else {
				b.WriteByte('{')
				// Luau rejects {{ in an interpolated string
				if expr[0] == '{' {
					b.WriteByte(' ')
				}

				b.WriteString(expr)
				b.WriteByte('}')
			}
		}
	}

	b.WriteByte('`')

	return b.String()
}

func (t AstExprTable) Source() string {
	// a table is on one line unless it has a comment, a trailing comma, or an item over several lines
	if len(t.Items) > 0 && len(t.Comments) == 0 && t.Items[len(t.Items)-1].Separator != CommaSeparator {
		if inline := sourceTableItemsInline(t.Items); !strings.Contains(inline, "\n") {
			return "{ " + inline + " }"
		}
	}

	body := sourceTableItems(t.Items, t.Comments)
	if body == "" {
		return "{}"
	}

	return "{\n" + sourceIndent(body, 1) + "\n}"
}

func (i AstExprTableItem) Source() string {
	return sourceTableItem(i, false)
}

func (u AstExprUnary) Source() string {
	op := sourceUnaryOp(u.Op)
	expr := sourceExpr(u.Expr, precUnaryOperand, false)
	// avoid producing a `--` comment from `- -x`
	if op == "-" && strings.HasPrefix(expr, "-") {
		return op + " " + expr
	}

	return op + expr
}

func writeConditionLocal(b *strings.Builder, local *AstLocal, isConst bool) {
	if local == nil {
		return
	}

	if isConst {
		b.WriteString("const ")
	} else {
		b.WriteString("local ")
	}

	b.WriteString(local.Name)
	b.WriteString(" = ")
}

// sourceIf renders an if-then-else expression with the given leading keyword, so nested else-if expressions can be rendered as `elseif` chains. Each if/elseif/else section is placed on its own line.
func (e AstExprIfElse) sourceIf(keyword string) string {
	var b strings.Builder

	b.WriteString(keyword)
	b.WriteByte(' ')
	writeConditionLocal(&b, e.ConditionLocal, e.ConditionIsConst)
	b.WriteString(sourceExprPrec(e.Condition, 0))
	b.WriteString(" then")
	writeIfBranch(&b, e.TrueExpr)

	if falseExpr, ok := asIfElseExpr(sourceUnwrapGroup(e.FalseExpr)); ok {
		// `else` + `if ...` renders as an `elseif ...` chain
		b.WriteByte('\n')
		b.WriteString(falseExpr.sourceIf("elseif"))
	} else {
		b.WriteByte('\n')
		b.WriteString("else")
		writeIfBranch(&b, e.FalseExpr)
	}

	return b.String()
}

func (e AstExprIfElse) Source() string {
	return e.sourceIf("if")
}

func (c AstExprCall) Source() string {
	if method, ok := asMethodCall(c); ok {
		return method.Source()
	}

	var b strings.Builder

	b.WriteString(sourceExprPostfix(c.Func))

	if c.TypeArguments != nil && len(*c.TypeArguments) > 0 {
		b.WriteString("<<")
		b.WriteString(sourceTypeOrPackList(*c.TypeArguments))
		b.WriteString(">>")
	}

	// a call with a single string or table argument can omit its parentheses
	if len(c.Args) == 1 && sourceCallSugar(c.Args[0]) {
		b.WriteByte(' ')
		b.WriteString(sourceExpr(c.Args[0], 0, true))

		return b.String()
	}

	b.WriteString("(")

	if args := sourceExprList(c.Args); strings.Contains(args, "\n") && !sourceHugsCallArg(c.Args) {
		// one argument per line, so an argument that spans lines doesn't drag its neighbours onto its own lines
		b.WriteString("\n")
		b.WriteString(sourceIndent(sourceExprListLines(c.Args), 1))
		b.WriteString("\n)")
	} else {
		b.WriteString(args)
		b.WriteString(")")
	}

	return b.String()
}

func (f AstExprFunction) Source() string {
	var b strings.Builder

	for _, attr := range f.Attributes {
		b.WriteString(attr.Source())
		b.WriteByte(' ')
	}

	b.WriteString("function")
	b.WriteString(f.sourceRest())

	return b.String()
}

// sourceRest renders a function body from the generics onwards, i.e. without the leading `function` keyword. Named function statements use this so the name can be spliced in between `function` and the parameter list.
func (f AstExprFunction) sourceRest() string {
	var b strings.Builder

	if generics := sourceGenerics(f.Generics, f.GenericPacks); generics != "" {
		b.WriteString("<")
		b.WriteString(generics)
		b.WriteString(">")
	}

	b.WriteString("(")

	args := make([]string, 0, len(f.Args)+1)

	for _, arg := range f.Args {
		args = append(args, arg.Source())
	}

	if f.Vararg {
		if f.VarargAnnotation != nil {
			args = append(args, "...: "+sourceVarargAnnotation(*f.VarargAnnotation))
		} else {
			args = append(args, "...")
		}
	}

	// parameters share a line unless one of them has a type that itself spans lines, in which case the whole list breaks so the split type stays readable
	if list := strings.Join(args, ", "); strings.Contains(list, "\n") {
		b.WriteString("\n")
		b.WriteString(sourceIndent(strings.Join(args, ",\n"), 1))
		b.WriteString("\n)")
	} else {
		b.WriteString(list)
		b.WriteString(")")
	}

	if f.ReturnAnnotation != nil {
		writeAnnotation(&b, (*f.ReturnAnnotation).Source())
	}

	b.WriteString(appendEnd(sourceBlockBody(f.Body)))

	return b.String()
}

func (g AstExprGroup) Source() string {
	return "(" + g.Expr.Source() + ")"
}

func (a AstExprTypeAssertion) Source() string {
	return sourceExpr(a.Expr, precPrimary, false) + " :: " + a.Annotation.Source()
}
