package main

import "strings"

func (n AstExprBinary) Source() string {
	if op := BinaryOp(n.Op); op == BinaryOp_And || op == BinaryOp_Or {
		if split, ok := sourceLogicalChain(n); ok {
			return split
		}
	}

	return sourceBinaryInline(n)
}

func (n AstExprCall) Source() string {
	if method, ok := asMethodCall(n); ok {
		return method.Source()
	}

	var b strings.Builder

	b.WriteString(sourceExprPostfix(n.Func))

	if n.TypeArguments != nil && len(*n.TypeArguments) > 0 {
		b.WriteString("<<")
		b.WriteString(sourceTypeOrPackList(*n.TypeArguments))
		b.WriteString(">>")
	}

	// a call with a single string or table argument can omit its parentheses
	if len(n.Args) == 1 && sourceCallSugar(n.Args[0]) {
		b.WriteByte(' ')
		b.WriteString(sourceExpr(n.Args[0], 0, true))

		return b.String()
	}

	b.WriteString("(")

	if args := sourceExprList(n.Args); strings.Contains(args, "\n") && !sourceHugsCallArg(n.Args) {
		// one argument per line, so an argument that spans lines doesn't drag its neighbours onto its own lines
		b.WriteString("\n")
		b.WriteString(sourceIndent(sourceExprListLines(n.Args), 1))
		b.WriteString("\n)")
	} else {
		b.WriteString(args)
		b.WriteString(")")
	}

	return b.String()
}

func (n AstExprError) Source() string {
	if len(n.Expressions) > 0 {
		return sourceExprPrec(n.Expressions[0], 0)
	}

	return "nil"
}

func (n AstExprFunction) Source() string {
	var b strings.Builder

	for _, attr := range n.Attributes {
		b.WriteString(attr.Source())
		b.WriteByte(' ')
	}

	b.WriteString("function")
	b.WriteString(n.sourceRest())

	return b.String()
}

// sourceRest renders a function body from the generics onwards, i.e. without the leading `function` keyword. Named function statements use this so the name can be spliced in between `function` and the parameter list.
func (n AstExprFunction) sourceRest() string {
	var b strings.Builder

	if generics := sourceGenerics(n.Generics, n.GenericPacks); generics != "" {
		b.WriteString("<")
		b.WriteString(generics)
		b.WriteString(">")
	}

	b.WriteString("(")

	args := make([]string, 0, len(n.Args)+1)

	for _, arg := range n.Args {
		args = append(args, arg.Source())
	}

	if n.Vararg {
		if n.VarargAnnotation != nil {
			args = append(args, "...: "+sourceVarargAnnotation(*n.VarargAnnotation))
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

	if n.ReturnAnnotation != nil {
		writeAnnotation(&b, (*n.ReturnAnnotation).Source())
	}

	b.WriteString(appendEnd(sourceBlockBody(n.Body)))

	return b.String()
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

func (n AstExprGroup) Source() string {
	return "(" + n.Expr.Source() + ")"
}

func (n AstExprIfElse) Source() string {
	return n.sourceIf("if")
}

// sourceIf renders an if-then-else expression with the given leading keyword, so nested else-if expressions can be rendered as `elseif` chains. Each if/elseif/else section is placed on its own line.
func (n AstExprIfElse) sourceIf(keyword string) string {
	var b strings.Builder

	b.WriteString(keyword)
	b.WriteByte(' ')

	writeConditionLocal(&b, n.ConditionLocal, n.ConditionIsConst)

	b.WriteString(sourceExprPrec(n.Condition, 0))
	b.WriteString(" then")
	writeIfBranch(&b, n.TrueExpr)

	if falseExpr, ok := asIfElseExpr(sourceUnwrapGroup(n.FalseExpr)); ok {
		// `else` + `if ...` renders as an `elseif ...` chain
		b.WriteByte('\n')
		b.WriteString(falseExpr.sourceIf("elseif"))
	} else {
		b.WriteByte('\n')
		b.WriteString("else")
		writeIfBranch(&b, n.FalseExpr)
	}

	return b.String()
}

func (n AstExprIndexExpr) Source() string {
	index := sourceExprPrec(n.Index, 0)
	if strings.Contains(index, "\n") {
		return sourceExprPostfix(n.Expr) + "[\n" + sourceIndent(index, 1) + "\n]"
	}

	return sourceExprPostfix(n.Expr) + "[" + index + "]"
}

func (n AstExprIndexName) Source() string {
	return sourceExprPostfix(n.Expr) + string(n.Op) + n.Index
}

func (n AstExprInterpString) Source() string {
	var b strings.Builder

	b.WriteByte('`')

	for i, str := range n.Strings {
		b.WriteString(sourceInterpStringPart(str))

		if i < len(n.Expressions) {
			if expr := sourceExprPrec(n.Expressions[i], 0); strings.Contains(expr, "\n") {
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

func (n AstExprInstantiate) Source() string {
	return sourceExprPostfix(n.Expr) + "<<" + sourceTypeOrPackList(n.TypeArguments) + ">>"
}

func (n AstExprTable) Source() string {
	// a table is on one line unless it has a comment, a trailing comma, or an item over several lines
	if len(n.Items) > 0 && len(n.Comments) == 0 && n.Items[len(n.Items)-1].Separator != CommaSeparator {
		if inline := sourceTableItemsInline(n.Items); !strings.Contains(inline, "\n") {
			return "{ " + inline + " }"
		}
	}

	body := sourceTableItems(n.Items, n.Comments)
	if body == "" {
		return "{}"
	}

	return "{\n" + sourceIndent(body, 1) + "\n}"
}

func (n AstExprTableItem) Source() string {
	return sourceTableItem(n, false)
}

func (n AstExprTypeAssertion) Source() string {
	return sourceExpr(n.Expr, precPrimary, false) + " :: " + n.Annotation.Source()
}

func (n AstExprUnary) Source() string {
	op := sourceUnaryOp(n.Op)
	expr := sourceExpr(n.Expr, precUnaryOperand, false)

	// avoid producing a `--` comment from `- -x`
	if op == "-" && strings.HasPrefix(expr, "-") {
		return op + " " + expr
	}

	return op + expr
}
