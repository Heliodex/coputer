package main

import (
	"fmt"

	"github.com/Heliodex/coputer/ast/lex"
)

// parseExpr parses binary expressions at priority > limit
func (p *Parser) parseExpr(limit int) (expr AstExpr) {
	oldRecursion := p.recursionCounter

	p.incrementRecursionCounter("expression")

	start := p.snapshot()
	uop, hasUop := UnaryOpLookup[p.token_type]

	if !hasUop {
		if confusable := p.checkUnaryConfusables(); confusable != nil {
			uop = *confusable
			hasUop = true
		}
	}

	if hasUop {
		opPosition := p.token_location.Begin

		p.nextLexeme()

		subexpr := p.parseExpr(8)
		node := AstExprUnary{
			NodeLoc: &NodeLoc{
				lex.Location{
					Begin: start.Begin,
					End: subexpr.GetLocation().End,
				},
			},
			Op: uop,
			Expr: subexpr,
		}

		if p.storeCstData {
			p.cstNodes[cstKeyOf(node)] = CstExprOp{
				OpPosition: opPosition,
			}
		}

		expr = node
	} else {
		expr = p.parseAssertionExpr()
	}

	op, hasOp := BinaryOpLookup[p.token_type]
	if !hasOp {
		if confusable := p.checkBinaryConfusables(limit); confusable != nil {
			op = *confusable
			hasOp = true
		}
	}

	for hasOp && BinaryPriority[op][0] > limit {
		opPosition := p.token_location.Begin

		p.nextLexeme()

		nextExpr := p.parseExpr(BinaryPriority[op][1])
		node := AstExprBinary{
			NodeLoc: &NodeLoc{
				lex.Location{
					Begin: start.Begin,
					End: nextExpr.GetLocation().End,
				},
			},
			Op: int(op),
			Left: expr,
			Right: nextExpr,
		}

		if p.storeCstData {
			p.cstNodes[cstKeyOf(node)] = CstExprOp{
				OpPosition: opPosition,
			}
		}

		expr = node
		op, hasOp = BinaryOpLookup[p.token_type]

		if !hasOp {
			if confusable := p.checkBinaryConfusables(limit); confusable != nil {
				op = *confusable
				hasOp = true
			}
		}

		p.incrementRecursionCounter("expression")
	}

	p.recursionCounter = oldRecursion

	return
}

// parsePrefixExpr parses NAME | `(' expr `)'
func (p *Parser) parsePrefixExpr() AstExpr {
	if p.token_type == '(' {
		parenBegin := p.token_location.Begin
		parenType := p.token_type
		start := p.token_location.Begin

		p.nextLexeme()

		expr := p.parseExpr(0)
		end := p.token_location.End

		if p.token_type != ')' {
			var extra string

			if p.token_type == '=' {
				extra = "; did you mean to use '{' when defining a table?"
			}

			p.expectMatchAndConsumeFail(')', parenType, parenBegin, extra)

			end = p.prev_location.End
		} else {
			p.nextLexeme()
		}

		return AstExprGroup{
			NodeLoc: &NodeLoc{
				lex.Location{
					Begin: start,
					End: end,
				},
			},
			Expr: expr,
		}
	}

	return p.parseNameExpr("expression")
}

// parseTypeInstantiationExpr parses `<<' type params `>>'
func (p *Parser) parseTypeInstantiationExpr() ([]AstTypeOrPack, CstTypeInstantiation) {
	beginPos := p.token_location.Begin
	beginType := p.token_type
	leftArrow1 := p.token_location.Begin

	p.nextLexeme()

	var (
		leftArrow2 lex.Position
		commaPositions []lex.Position
		rightArrow1 lex.Position
	)

	typesOrPacks := p.parseTypeParams(&leftArrow2, &commaPositions, &rightArrow1)
	rightArrow2 := p.token_location.Begin

	p.expectMatchAndConsume('>', beginType, beginPos, nil)

	cstData := CstTypeInstantiation{
		LeftArrow1Position: leftArrow1,
		LeftArrow2Position: leftArrow2,
		RightArrow1Position: rightArrow1,
		RightArrow2Position: rightArrow2,
		CommaPositions: commaPositions,
	}

	return typesOrPacks, cstData
}

// parseExplicitTypeInstantiationExpr parses expr `<<' TypeParams `>>'
func (p *Parser) parseExplicitTypeInstantiationExpr(start lex.Position, basedOnExpr AstExpr) AstExprInstantiate {
	typesOrPacks, cstInstantiation := p.parseTypeInstantiationExpr()
	expr := AstExprInstantiate{
		NodeLoc: &NodeLoc{
			lex.Location{
				Begin: start,
				End: p.prev_location.End,
			},
		},
		Expr: basedOnExpr,
		TypeArguments: typesOrPacks,
	}

	if p.storeCstData {
		p.cstNodes[cstKeyOf(expr)] = CstExprExplicitTypeInstantiation{
			Instantiation: cstInstantiation,
		}
	}

	return expr
}

// parsePrimaryExpr parses primary expression (field access, indexing, calls)
func (p *Parser) parsePrimaryExpr(asStatement bool) AstExpr {
	start := p.token_location.Begin
	expr := AstExpr(p.parsePrefixExpr())
	oldRecursion := p.recursionCounter

	for {
		if p.token_type == '.' {
			opPosition := p.token_location.Begin

			p.nextLexeme()

			ctx := "field name"
			index := p.parseIndexName(&ctx, opPosition)
			expr = AstExprIndexName{
				NodeLoc: &NodeLoc{
					lex.Location{
						Begin: start,
						End: index.Location.End,
					},
				},
				Expr: expr,
				Index: index.Name.Value,
				IndexLocation: index.Location,
				OpPosition: opPosition,
				Op: '.',
			}
		} else if p.token_type == '[' {
			bracketBegin := p.token_location.Begin
			bracketType := p.token_type
			openBracket := p.token_location.Begin

			p.nextLexeme()

			index := p.parseExpr(0)
			closeBracket := p.token_location.Begin

			p.expectMatchAndConsume(']', bracketType, bracketBegin, nil)

			e := AstExprIndexExpr{
				NodeLoc: &NodeLoc{
					lex.Location{
						Begin: start,
						End: p.prev_location.End,
					},
				},
				Expr: expr,
				Index: index,
			}

			if p.storeCstData {
				p.cstNodes[cstKeyOf(e)] = CstExprIndexExpr{
					OpenBracketPosition: openBracket,
					CloseBracketPosition: closeBracket,
				}
			}

			expr = e
		} else if p.token_type == ':' {
			opPosition := p.token_location.Begin

			p.nextLexeme()

			ctx := "method name"
			index := p.parseIndexName(&ctx, opPosition)
			funcExpr := AstExprIndexName{
				NodeLoc: &NodeLoc{
					lex.Location{
						Begin: start,
						End: index.Location.End,
					},
				},
				Expr: expr,
				Index: index.Name.Value,
				IndexLocation: index.Location,
				OpPosition: opPosition,
				Op: ':',
			}

			if LuauExplicitTypeInstantiationSyntax {
				var (
					typeArgs []AstTypeOrPack
					cstInstantiation *CstTypeInstantiation
				)

				if p.token_type == '<' && p.next_type == '<' {
					args, cst := p.parseTypeInstantiationExpr()
					typeArgs = args
					cstInstantiation = &cst
				}

				callExpr := p.parseFunctionArgs(AstExpr(funcExpr), true)

				if len(typeArgs) > 0 {
					if ce, ok := callExpr.(AstExprCall); ok {
						ce.TypeArguments = &typeArgs
						callExpr = ce
					}
				}

				if p.storeCstData && cstInstantiation != nil {
					if ce, ok := callExpr.(AstExprCall); ok {
						if cstCall, ok2 := p.cstNodes[cstKeyOf(ce)].(CstExprCall); ok2 {
							cstCall.ExplicitTypes = cstInstantiation
							p.cstNodes[cstKeyOf(ce)] = cstCall
						}
					}
				}

				expr = callExpr
			} else {
				expr = p.parseFunctionArgs(AstExpr(funcExpr), true)
			}
		} else if p.token_type == '(' {
			if !asStatement && expr.GetLocation().End.Line != p.token_location.Begin.Line {
				p.reportAmbiguousCallError()
				break
			}

			expr = p.parseFunctionArgs(expr, false)
		} else if p.token_type == '{' || p.token_type == lex.RawString || p.token_type == lex.QuotedString {
			expr = p.parseFunctionArgs(expr, false)
		} else if LuauExplicitTypeInstantiationSyntax && p.token_type == '<' && p.next_type == '<' {
			expr = p.parseExplicitTypeInstantiationExpr(start, expr)
		} else {
			break
		}

		p.incrementRecursionCounter("expression")
	}

	p.recursionCounter = oldRecursion

	return expr
}

// parseAssertionExpr parses expr [`::' Type]
func (p *Parser) parseAssertionExpr() AstExpr {
	start := p.snapshot()
	expr := p.parseSimpleExpr()

	if p.token_type == lex.DoubleColon {
		opPos := p.token_location.Begin

		p.nextLexeme()

		annotation := p.parseType(false)
		annotLoc := annotation.GetLocation()
		node := AstExprTypeAssertion{
			NodeLoc: &NodeLoc{
				lex.Location{
					Begin: start.Begin,
					End: annotLoc.End,
				},
			},
			Expr: expr,
			Annotation: annotation,
		}

		if p.storeCstData {
			p.cstNodes[cstKeyOf(node)] = CstExprTypeAssertion{
				OpPosition: opPos,
			}
		}

		return node
	}

	return expr
}

// parseSimpleExpr parses atoms: literals, `...', constructor, function, primary
func (p *Parser) parseSimpleExpr() AstExpr {
	start := p.snapshot()

	var attributes Attrs

	if p.token_type == lex.Attribute || p.token_type == lex.AttributeOpen {
		attributes = p.parseAttributes()

		if p.token_type != lex.ReservedFunction {
			currLex := lex.Lexeme{
				Type: p.token_type,
				Codepoint: p.token_codepoint,
			}

			if p.token_string != nil {
				currLex.Data = []byte(*p.token_string)
			}

			return p.reportExprError(start, nil, fmt.Sprintf("Expected 'function' declaration after attribute, but got %s instead", currLex.String()))
		}
	}

	switch p.token_type {
	case lex.ReservedNil:
		p.nextLexeme()

		return AstExprConstantNil{
			NodeLoc: &NodeLoc{start},
		}
	case lex.ReservedTrue:
		p.nextLexeme()

		return AstExprConstantBool{
			NodeLoc: &NodeLoc{start},
			Value: true,
		}
	case lex.ReservedFalse:
		p.nextLexeme()

		return AstExprConstantBool{
			NodeLoc: &NodeLoc{start},
			Value: false,
		}
	case lex.ReservedFunction:
		matchFunction := p.get_lexeme()

		p.nextLexeme()

		node, _ := p.parseFunctionBody(false, matchFunction, nil, nil, attributes, false)

		return node
	case lex.Number:
		return p.parseNumber()
	case lex.RawString, lex.QuotedString, lex.InterpStringSimple:
		return p.parseString()
	case lex.InterpStringBegin:
		return p.parseInterpString()
	case lex.BrokenString:
		p.nextLexeme()
		return p.reportExprError(start, nil, "Malformed string; did you forget to finish it?")
	case lex.BrokenInterpDoubleBrace:
		p.nextLexeme()
		return p.reportExprError(start, nil, "Double braces are not permitted within interpolated strings; did you mean '\\{'?")
	case lex.Dot3:
		if len(p.functionStack) > 0 && p.functionStack[len(p.functionStack)-1].Vararg {
			p.nextLexeme()

			return AstExprVarargs{
				NodeLoc: &NodeLoc{start},
			}
		}

		p.nextLexeme()

		return p.reportExprError(start, nil, "Cannot use '...' outside of a vararg function")
	case '{':
		return p.parseTableConstructor()
	case lex.ReservedIf:
		return p.parseIfElseExpr()
	}

	return p.parsePrimaryExpr(false)
}

// parseFunctionArgs parses `(' [explist] `)' | tableconstructor | String
func (p *Parser) parseFunctionArgs(funcExpr AstExpr, selfCall bool) AstExpr {
	switch p.token_type {
	case '(':
		if funcExpr.GetLocation().End.Line != p.token_location.Begin.Line {
			p.reportAmbiguousCallError()
		}

		argStart := p.token_location.End
		parenBegin := p.token_location.Begin
		parenType := p.token_type

		p.nextLexeme()

		var (
			args []AstExpr
			commaPositions []lex.Position
		)

		if p.token_type != ')' {
			p.parseExprList(&args, &commaPositions)
		}

		closeParen := p.token_location.Begin
		end := p.snapshot()

		p.expectMatchAndConsume(')', parenType, parenBegin, nil)

		result := AstExprCall{
			NodeLoc: &NodeLoc{
				lex.Location{
					Begin: funcExpr.GetLocation().Begin,
					End: end.End,
				},
			},
			Func: funcExpr,
			Args: args,
			Self: selfCall,
			ArgLocation: lex.Location{
				Begin: argStart,
				End: end.End,
			},
		}

		if p.storeCstData {
			p.cstNodes[cstKeyOf(result)] = CstExprCall{
				OpenParens: &parenBegin,
				CloseParens: &closeParen,
				CommaPositions: commaPositions,
			}
		}

		return result
	case '{':
		argStart := p.token_location.End
		tableExpr := p.parseTableConstructor()
		argEnd := p.prev_location.End
		result := AstExprCall{
			NodeLoc: &NodeLoc{
				lex.Location{
					Begin: funcExpr.GetLocation().Begin,
					End: tableExpr.GetLocation().End,
				},
			},
			Func: funcExpr,
			Args: []AstExpr{tableExpr},
			Self: selfCall,
			ArgLocation: lex.Location{
				Begin: argStart,
				End: argEnd,
			},
		}

		if p.storeCstData {
			p.cstNodes[cstKeyOf(result)] = CstExprCall{
				CommaPositions: []lex.Position{},
			}
		}

		return result
	case lex.RawString, lex.QuotedString:
		argLocation := p.snapshot()
		strExpr := p.parseString()
		result := AstExprCall{
			NodeLoc: &NodeLoc{
				lex.Location{
					Begin: funcExpr.GetLocation().Begin,
					End: strExpr.GetLocation().End,
				},
			},
			Func: funcExpr,
			Args: []AstExpr{strExpr},
			Self: selfCall,
			ArgLocation: argLocation,
		}

		if p.storeCstData {
			p.cstNodes[cstKeyOf(result)] = CstExprCall{
				CommaPositions: []lex.Position{},
			}
		}

		return result
	}

	return p.reportFunctionArgsError(funcExpr, selfCall)
}

// parseCallList parses function call arguments (used by intepstring etc.)
func (p *Parser) parseCallList(commaPositions *[]lex.Position) ([]AstExpr, lex.Location, lex.Location) {
	switch p.token_type {
	case '(':
		argStart := p.token_location.End
		parenBegin := p.token_location.Begin
		parenType := p.token_type

		p.nextLexeme()

		var args []AstExpr

		if p.token_type != ')' {
			p.parseExprList(&args, commaPositions)
		}

		end := p.snapshot()

		p.expectMatchAndConsume(')', parenType, parenBegin, nil)

		return args, lex.Location{
			Begin: argStart,
			End: end.End,
		}, lex.Location{
			Begin: parenBegin,
			End: p.prev_location.End,
		}
	case '{':
		argStart := p.token_location.End
		expr := p.parseTableConstructor()

		return []AstExpr{expr}, lex.Location{
			Begin: argStart,
			End: p.prev_location.End,
		}, expr.GetLocation()
	}

	argLoc := p.snapshot()
	expr := p.parseString()

	return []AstExpr{expr}, argLoc, expr.GetLocation()
}

func (p *Parser) parseTableConstructor() AstExprTable {
	var (
		items []AstExprTableItem
		cstItems []CstExprTableItem
	)

	start := p.snapshot()
	braceBegin := p.token_location.Begin
	braceType := p.token_type

	p.expectAndConsume('{', new("table literal"))

	for lastElementIndent := uint32(0); p.token_type != '}'; {
		lastElementIndent = p.token_location.Begin.Column

		if p.token_type == '[' {
			bracketBegin := p.token_location.Begin
			bracketType := p.token_type
			indexerOpenPos := p.token_location.Begin

			p.nextLexeme()

			key := p.parseExpr(0)
			indexerClosePos := p.token_location.Begin

			p.expectMatchAndConsume(']', bracketType, bracketBegin, nil)

			ctx := "table field"
			equalsPos := p.token_location.Begin

			p.expectAndConsume('=', &ctx)

			value := p.parseExpr(0)
			items = append(items, AstExprTableItem{
				NodeLoc: &NodeLoc{lex.Location{}},
				Kind: General,
				Key: &key,
				Value: value,
			})

			if p.storeCstData {
				sepPos := p.token_location.Begin
				cstItems = append(cstItems, CstExprTableItem{
					Kind: General,
					IndexerOpenPosition: &indexerOpenPos,
					IndexerClosePosition: &indexerClosePos,
					EqualsPosition: &equalsPos,
					Separator: p.tableSeparator(),
					SeparatorPosition: sepPos,
				})
			}
		} else if p.token_type == lex.Name && p.next_type == '=' {
			ctx := "table field"
			name := p.parseName(&ctx)
			ctx2 := "table field"
			equalsPos := p.token_location.Begin

			p.expectAndConsume('=', &ctx2)

			keyExpr := AstExpr(AstExprConstantString{
				NodeLoc: &NodeLoc{name.Location},
				Value: name.Name.Value,
			})
			value := p.parseExpr(0)

			if fe, ok := value.(AstExprFunction); ok {
				fe.Debugname = name.Name.Value
				value = fe
			}

			items = append(items, AstExprTableItem{
				NodeLoc: &NodeLoc{lex.Location{}},
				Kind: Record,
				Key: &keyExpr,
				Value: value,
			})

			if p.storeCstData {
				sepPos := p.token_location.Begin
				cstItems = append(cstItems, CstExprTableItem{
					Kind: Record,
					EqualsPosition: &equalsPos,
					Separator: p.tableSeparator(),
					SeparatorPosition: sepPos,
				})
			}
		} else {
			expr := p.parseExpr(0)
			items = append(items, AstExprTableItem{
				NodeLoc: &NodeLoc{lex.Location{}},
				Kind: List,
				Value: expr,
			})

			if p.storeCstData {
				sepPos := p.token_location.Begin
				cstItems = append(cstItems, CstExprTableItem{
					Kind: List,
					Separator: p.tableSeparator(),
					SeparatorPosition: sepPos,
				})
			}
		}

		if p.token_type == ',' || p.token_type == ';' {
			if len(items) > 0 {
				items[len(items)-1].Separator = CommaSeparator

				if p.token_type == ';' {
					items[len(items)-1].Separator = SemicolonSeparator
				}
			}

			p.nextLexeme()
		} else if (p.token_type == '[' || p.token_type == lex.Name) && p.token_location.Begin.Column == lastElementIndent {
			p.report(p.snapshot(), "Expected ',' after table constructor element")
		} else if p.token_type != '}' {
			break
		}
	}

	end := p.snapshot()

	if !p.expectMatchAndConsume('}', braceType, braceBegin, nil) {
		end = p.getprev()
	}

	if p.semicolonsOnOneLine && start.Begin.Line == end.End.Line {
		semicolonTableItems(items)
	}

	node := AstExprTable{
		NodeLoc: &NodeLoc{
			lex.Location{
				Begin: start.Begin,
				End: end.End,
			},
		},
		Items: items,
	}

	p.attachTableComments(&node)

	if p.storeCstData {
		p.cstNodes[cstKeyOf(node)] = CstExprTable{
			Items: cstItems,
		}
	}

	return node
}

// parseIfElseExpr parses if-then-else expression
func (p *Parser) parseIfElseExpr() AstExprIfElse {
	start := p.snapshot()

	p.nextLexeme() // consume 'if' or 'elseif'

	if p.token_type == lex.ReservedLocal {
		return p.parseIfElseExprLocalCondition(start)
	}

	if p.token_type == lex.Name && p.token_string != nil && *p.token_string == "const" && p.next_type == lex.Name {
		return p.parseIfElseExprLocalCondition(start)
	}

	condition := p.parseExpr(0)
	thenPosition := p.token_location.Begin
	hasThen := p.expectAndConsume(lex.ReservedThen, nil)
	trueExpr := p.parseExpr(0)
	elsePosition := p.token_location.Begin
	falseExpr, hasElse, isElseIf := p.parseIfElseExprTail()

	var falseEnd lex.Position

	if falseExpr != nil {
		falseEnd = falseExpr.GetLocation().End
	}

	node := AstExprIfElse{
		NodeLoc: &NodeLoc{
			lex.Location{
				Begin: start.Begin,
				End: falseEnd,
			},
		},
		Condition: condition,
		HasThen: hasThen,
		TrueExpr: trueExpr,
		HasElse: hasElse,
		FalseExpr: falseExpr,
	}

	if p.storeCstData {
		p.cstNodes[cstKeyOf(node)] = CstExprIfElse{
			ThenPosition: thenPosition,
			ElsePosition: elsePosition,
			IsElseIf: isElseIf,
		}
	}

	return node
}

// parseIfElseExprLocalCondition parses the `if local x = e then a else b` (and
// `const`) expression form (LuauExperimentalIfLocalSyntax).
func (p *Parser) parseIfElseExprLocalCondition(start lex.Location) AstExprIfElse {
	condIsConst := p.token_type == lex.Name && p.token_string != nil && *p.token_string == "const"
	keywordLocation := p.snapshot()

	p.nextLexeme() // consume 'local' or 'const'

	binding := p.parseBinding(condIsConst)

	if p.token_type == ',' {
		p.report(p.token_location, "Expected '=' after variable name in 'if local', got ','; only a single binding is allowed")
	}

	var equalsPosition *lex.Location

	if p.token_type == '=' {
		loc := p.snapshot()
		equalsPosition = &loc
	}

	p.expectAndConsume('=', new("if local declaration"))

	condition := p.parseExpr(0)
	thenPosition := p.token_location.Begin
	hasThen := p.expectAndConsume(lex.ReservedThen, new("if then else expression"))

	// Push the binding after the condition so the condition cannot reference it,
	// and restore after the true expression so it isn't visible in else/elseif.
	localsBegin := len(p.localStack)
	condLocal := p.pushLocal(binding)
	trueExpr := p.parseExpr(0)

	p.restoreLocals(localsBegin)

	elsePosition := p.token_location.Begin
	falseExpr, hasElse, isElseIf := p.parseIfElseExprTail()

	var falseEnd lex.Position

	if falseExpr != nil {
		falseEnd = falseExpr.GetLocation().End
	}

	node := AstExprIfElse{
		NodeLoc: &NodeLoc{
			lex.Location{
				Begin: start.Begin,
				End: falseEnd,
			},
		},
		Condition: condition,
		HasThen: hasThen,
		TrueExpr: trueExpr,
		HasElse: hasElse,
		FalseExpr: falseExpr,
		ConditionLocal: condLocal,
		ConditionIsConst: condIsConst,
		ConditionKeywordLocation: &keywordLocation,
		ConditionEqualsLocation: equalsPosition,
	}

	if p.storeCstData {
		p.cstNodes[cstKeyOf(node)] = CstExprIfElse{
			ThenPosition: thenPosition,
			ElsePosition: elsePosition,
			IsElseIf: isElseIf,
		}
	}

	return node
}

// parseIfElseExprTail parses the `elseif ...`/`else ...` part of an if-expression.
func (p *Parser) parseIfElseExprTail() (falseExpr AstExpr, hasElse, isElseIf bool) {
	if p.token_type == lex.ReservedElseif {
		oldRecursion := p.recursionCounter

		p.incrementRecursionCounter("expression")

		hasElse = true
		result := p.parseIfElseExpr()
		falseExpr = result
		p.recursionCounter = oldRecursion
		isElseIf = true
	} else {
		hasElse = p.expectAndConsume(lex.ReservedElse, nil)
		falseExpr = p.parseExpr(0)
	}

	return falseExpr, hasElse, isElseIf
}

// parseInterpString parses an interpolated string expression
func (p *Parser) parseInterpString() AstExprInterpStringOrError {
	var (
		strs, sourceStrings []string
		stringPositions []lex.Position
		expressions []AstExpr
	)

	startLocation := p.snapshot()

	var endLocation lex.Location

	for {
		currentLexeme := p.get_lexeme()
		endLocation = currentLexeme.Location

		var data string

		if p.token_string != nil {
			data = *p.token_string
		}

		if p.storeCstData {
			sourceStrings = append(sourceStrings, data)
			stringPositions = append(stringPositions, currentLexeme.Location.Begin)
		}

		ok, fixedData := p.lexer.FixupQuotedString([]byte(data))
		if !ok {
			p.nextLexeme()

			return p.reportExprError(lex.Location{
				Begin: startLocation.Begin,
				End: endLocation.End,
			}, nil, "Interpolated string literal contains malformed escape sequence")
		}

		p.nextLexeme()

		strs = append(strs, string(fixedData))

		if currentLexeme.Type == lex.InterpStringEnd || currentLexeme.Type == lex.InterpStringSimple {
			break
		}

		t := p.token_type
		if t == lex.InterpStringMid || t == lex.InterpStringEnd {
			p.nextLexeme()

			expressions = append(expressions, p.reportExprError(endLocation, nil, "Malformed interpolated string, expected expression inside '{}'"))

			break
		} else if t == lex.BrokenString {
			p.nextLexeme()

			expressions = append(expressions, p.reportExprError(endLocation, nil, "Malformed interpolated string; did you forget to add a '`'?"))

			break
		} else {
			expressions = append(expressions, p.parseExpr(0))
		}

		switch t = p.token_type; t {
		case lex.InterpStringBegin, lex.InterpStringMid, lex.InterpStringEnd:
			// continue reading
		case lex.BrokenInterpDoubleBrace:
			p.nextLexeme()
			return p.reportExprError(endLocation, nil, "Double braces are not permitted within interpolated strings; did you mean '\\{'?")
		case lex.BrokenString, lex.Eof:
			if t == lex.BrokenString {
				p.nextLexeme()
			}

			node := AstExprInterpString{
				NodeLoc: &NodeLoc{
					lex.Location{
						Begin: startLocation.Begin,
						End: p.prev_location.End,
					},
				},
				Strings: strs,
				Expressions: expressions,
			}

			if p.storeCstData {
				p.cstNodes[cstKeyOf(node)] = CstExprInterpString{
					SourceStrings: sourceStrings,
					StringPositions: stringPositions,
				}
			}

			if len(p.braceStack) > 0 && p.braceStack[len(p.braceStack)-1] == lex.InterpolatedString {
				p.report(p.getprev(), "Malformed interpolated string; did you forget to add a '}'?")
			} else {
				p.report(p.getprev(), "Malformed interpolated string; did you forget to add a '`'?")
			}

			return node
		default:
			currLex := lex.Lexeme{
				Type: p.token_type,
				Codepoint: p.token_codepoint,
			}

			if p.token_string != nil {
				currLex.Data = []byte(*p.token_string)
			}

			return p.reportExprError(endLocation, nil, fmt.Sprintf("Malformed interpolated string, got %s", currLex.String()))
		}
	}

	node := AstExprInterpString{
		NodeLoc: &NodeLoc{
			lex.Location{
				Begin: startLocation.Begin,
				End: endLocation.End,
			},
		},
		Strings: strs,
		Expressions: expressions,
	}

	if p.storeCstData {
		p.cstNodes[cstKeyOf(node)] = CstExprInterpString{
			SourceStrings: sourceStrings,
			StringPositions: stringPositions,
		}
	}

	return node
}
