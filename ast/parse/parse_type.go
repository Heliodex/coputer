package main

import (
	"fmt"

	"github.com/Heliodex/coputer/ast/lex"
)

// parseGenericTypeList parses `<' TypeList `>'
func (p *Parser) parseGenericTypeList(withDefaultValues bool, openPosRef *lex.Position, commaPosRef *[]lex.Position, closePosRef *lex.Position) ([]AstGenericType, []AstGenericTypePack) {
	var (
		names []AstGenericType
		namePacks []AstGenericTypePack
		localCommaPositions []lex.Position
	)

	if p.token_type == '<' {
		beginPos := p.token_location.Begin
		beginType := p.token_type

		if openPosRef != nil {
			*openPosRef = beginPos
		}

		p.nextLexeme()

		var seenDefault, seenPack bool

		for {
			nameLoc := p.snapshot()

			nameBinding := p.parseName(nil)

			if name := nameBinding.Name.Value; p.token_type == lex.Dot3 || seenPack {
				seenPack = true
				ellipsisPosition := p.token_location.Begin

				if p.token_type != lex.Dot3 {
					p.report(p.snapshot(), "Generic types come before generic type packs")
				} else {
					p.nextLexeme()
				}

				if withDefaultValues && p.token_type == '=' {
					seenDefault = true
					equalsPosition := p.token_location.Begin

					p.nextLexeme()

					var typePack AstTypePack

					if p.shouldParseTypePack() {
						typePack = p.parseTypePack()
					} else {
						_, pack_ := p.parseSimpleTypeOrPack()
						typePack = pack_
					}

					node := AstGenericTypePack{
						NodeLoc: &NodeLoc{nameLoc},
						Name: name,
						DefaultValue: &typePack,
					}
					namePacks = append(namePacks, node)
					_ = ellipsisPosition
					_ = equalsPosition
				} else {
					if seenDefault {
						p.report(p.snapshot(), "Expected default type pack after type pack name")
					}

					node := AstGenericTypePack{
						NodeLoc: &NodeLoc{nameLoc},
						Name: name,
						DefaultValue: nil,
					}
					namePacks = append(namePacks, node)
					_ = ellipsisPosition
				}
			} else {
				if withDefaultValues && p.token_type == '=' {
					seenDefault = true
					equalsPosition := p.token_location.Begin

					p.nextLexeme()

					defaultType := p.parseType()
					node := AstGenericType{
						NodeLoc: &NodeLoc{nameLoc},
						Name: name,
						DefaultValue: &defaultType,
					}
					names = append(names, node)
					_ = equalsPosition
				} else {
					if seenDefault {
						p.report(p.snapshot(), "Expected default type after type name")
					}

					node := AstGenericType{
						NodeLoc: &NodeLoc{nameLoc},
						Name: name,
						DefaultValue: nil,
					}
					names = append(names, node)
				}
			}

			if p.token_type == ',' {
				localCommaPositions = append(localCommaPositions, p.token_location.Begin)

				p.nextLexeme()

				if p.token_type == '>' {
					p.report(p.snapshot(), "Expected type after ',' but got '>' instead")
					break
				}
			} else {
				break
			}
		}

		if closePosRef != nil {
			*closePosRef = p.token_location.Begin
		}

		p.expectMatchAndConsume('>', beginType, beginPos, nil)
	}

	if commaPosRef != nil {
		*commaPosRef = append(*commaPosRef, localCommaPositions...)
	}

	return names, namePacks
}

// parseOptionalType parses an optional`: Type' annotation
func (p *Parser) parseOptionalType() AstType {
	if p.token_type == ':' {
		p.nextLexeme()
		return p.parseType()
	}

	return nil
}

// parseTypeList parses TypeList in function/tuple types
func (p *Parser) parseTypeList(result *[]AstType, resultNames *[]*AstArgumentName, commaPositions *[]lex.Position, nameColonPositions *[]*lex.Position) AstTypePack {
	for {
		if p.shouldParseTypePack() {
			return p.parseTypePack()
		}

		if p.token_type == lex.Name && p.next_type == ':' {
			// Named argument
			for len(*resultNames) < len(*result) {
				*resultNames = append(*resultNames, nil)

				if nameColonPositions != nil {
					*nameColonPositions = append(*nameColonPositions, nil)
				}
			}

			var nameStr string

			if p.token_string != nil {
				nameStr = *p.token_string
			}

			argName := &AstArgumentName{
				Name: nameStr,
				Location: p.snapshot(),
			}
			*resultNames = append(*resultNames, argName)

			p.nextLexeme()

			if nameColonPositions != nil {
				colonPos := p.token_location.Begin
				*nameColonPositions = append(*nameColonPositions, &colonPos)
			}

			p.expectAndConsume(':', new(""))
		} else if len(*resultNames) > 0 {
			*resultNames = append(*resultNames, nil)

			if nameColonPositions != nil {
				*nameColonPositions = append(*nameColonPositions, nil)
			}
		}

		*result = append(*result, p.parseType())

		if p.token_type != ',' {
			break
		}

		if commaPositions != nil {
			*commaPositions = append(*commaPositions, p.token_location.Begin)
		}

		p.nextLexeme()

		if p.token_type == ')' {
			p.report(p.snapshot(), "Expected type after ',' but got ')' instead")
			break
		}
	}

	return nil
}

// parseOptionalReturnType parses optional return type after `:'
func (p *Parser) parseOptionalReturnType(returnSpecifierPosRef *lex.Position) *AstTypePack {
	if p.token_type == ':' || p.token_type == lex.SkinnyArrow {
		if p.token_type == lex.SkinnyArrow {
			p.report(p.snapshot(), "Function return type annotations are written after ':' instead of '->'")
		}

		if returnSpecifierPosRef != nil {
			*returnSpecifierPosRef = p.token_location.Begin
		}

		p.nextLexeme()

		oldRecursion := p.recursionCounter
		res := p.parseReturnType()
		p.recursionCounter = oldRecursion

		if p.token_type == ',' {
			p.report(p.snapshot(), "Expected a statement, got ','; did you forget to wrap the list of return types in parentheses?")
			p.nextLexeme()
		}

		return &res
	}

	return nil
}

// parseReturnType ::= Type | `(' TypeList `)'
func (p *Parser) parseReturnType() AstTypePack {
	p.incrementRecursionCounter("type annotation")

	begin := p.get_lexeme()
	beginPos := p.token_location.Begin
	beginType := p.token_type

	if p.token_type != '(' {
		if p.shouldParseTypePack() {
			return p.parseTypePack()
		}

		type_ := p.parseType()
		typeLoc := type_.GetLocation()

		var openPos, closePos *lex.Position

		node := AstTypePackExplicit{
			NodeLoc: &NodeLoc{typeLoc},
			Types: AstTypeList{
				Types: []AstType{type_},
			},
		}

		if p.storeCstData {
			p.cstNodes[cstKeyOf(node)] = CstTypePackExplicit{
				OpenParenthesesPosition: openPos,
				CloseParenthesesPosition: closePos,
			}
		}

		return node
	}

	p.nextLexeme()

	p.matchRecovery[lex.SkinnyArrow]++

	var (
		result []AstType
		resultNames []*AstArgumentName
		commaPositions []lex.Position
		nameColonPositions []*lex.Position
		varargAnnotation AstTypePack
	)

	if p.token_type != ')' {
		if p.storeCstData {
			varargAnnotation = p.parseTypeList(&result, &resultNames, &commaPositions, &nameColonPositions)
		} else {
			varargAnnotation = p.parseTypeList(&result, &resultNames, nil, nil)
		}
	}

	closeParenPos := p.token_location.Begin
	searchTrue := true

	p.expectMatchAndConsume(')', beginType, beginPos, &searchTrue)

	p.matchRecovery[lex.SkinnyArrow]--

	if p.token_type != lex.SkinnyArrow && len(resultNames) == 0 {
		if len(result) == 1 {
			var inner AstType

			if varargAnnotation == nil {
				inner = AstTypeGroup{
					NodeLoc: &NodeLoc{
						lex.Location{
							Begin: begin.Location.Begin,
							End: closeParenPos,
						},
					},
					Type: result[0],
				}
			} else {
				inner = result[0]
			}

			returnType := p.parseTypeSuffix(inner, begin.Location)
			retLoc := returnType.GetLocation()
			endPos := retLoc.End

			var tailTypePtr *AstTypePack

			if varargAnnotation != nil {
				tailTypePtr = &varargAnnotation
			}

			node := AstTypePackExplicit{
				NodeLoc: &NodeLoc{
					lex.Location{
						Begin: begin.Location.Begin,
						End: endPos,
					},
				},
				Types: AstTypeList{
					Types: []AstType{returnType},
					TailType: tailTypePtr,
				},
			}

			if openPos := begin.Location.Begin; p.storeCstData {
				cp := commaPositions
				p.cstNodes[cstKeyOf(node)] = CstTypePackExplicit{
					OpenParenthesesPosition: &openPos,
					CloseParenthesesPosition: &closeParenPos,
					CommaPositions: &cp,
				}
			}

			return node
		}

		var tailPtr *AstTypePack

		if varargAnnotation != nil {
			tailPtr = &varargAnnotation
		}

		endPos := closeParenPos
		openPos := begin.Location.Begin

		if len(result) > 0 {
			endPos = result[len(result)-1].GetLocation().End
		}

		node := AstTypePackExplicit{
			NodeLoc: &NodeLoc{
				lex.Location{
					Begin: begin.Location.Begin,
					End: endPos,
				},
			},
			Types: AstTypeList{
				Types: result,
				TailType: tailPtr,
			},
		}

		if p.storeCstData {
			cp := commaPositions
			p.cstNodes[cstKeyOf(node)] = CstTypePackExplicit{
				OpenParenthesesPosition: &openPos,
				CloseParenthesesPosition: &closeParenPos,
				CommaPositions: &cp,
			}
		}

		return node
	}

	returnArrowPosition := p.token_location.Begin

	var tailPtr *AstTypePack

	if varargAnnotation != nil {
		tailPtr = &varargAnnotation
	}

	tail := p.parseFunctionTypeTail(begin, nil, nil, result, resultNames, tailPtr)
	tailLoc := tail.GetLocation()
	node := AstTypePackExplicit{
		NodeLoc: &NodeLoc{
			lex.Location{
				Begin: begin.Location.Begin,
				End: tailLoc.End,
			},
		},
		Types: AstTypeList{
			Types: []AstType{tail},
		},
	}
	openPos := begin.Location.Begin

	if p.storeCstData {
		cp := commaPositions
		p.cstNodes[cstKeyOf(node)] = CstTypePackExplicit{
			OpenParenthesesPosition: &openPos,
			CloseParenthesesPosition: &closeParenPos,
			CommaPositions: &cp,
		}

		// Override function type CST with return-type position info
		p.cstNodes[cstKeyOf(tail)] = CstTypeFunction{
			OpenArgsPosition: begin.Location.Begin,
			ArgumentNameColonPositions: nameColonPositions,
			ArgumentsCommaPositions: commaPositions,
			CloseArgsPosition: closeParenPos,
			ReturnArrowPosition: returnArrowPosition,
		}
	}

	return node
}

// parseTableIndexer parses `[' Type `]' `:' Type
func (p *Parser) parseTableIndexer(access string, accessLoc *lex.Location, begin lex.Lexeme) parseTableIndexerResult {
	index := p.parseType()
	indexerClosePos := p.token_location.Begin

	p.expectMatchAndConsume(']', begin.Type, begin.Location.Begin, nil)

	colonPos := p.token_location.Begin

	p.expectAndConsume(':', new("table field"))

	result := p.parseType()
	resultLoc := result.GetLocation()
	node := AstTableIndexer{
		Location: lex.Location{
			Begin: begin.Location.Begin,
			End: resultLoc.End,
		},
		IndexType: index,
		ResultType: result,
		Access: access,
		AccessLocation: accessLoc,
	}

	return parseTableIndexerResult{
		node: node,
		indexerOpenPosition: begin.Location.Begin,
		indexerClosePosition: indexerClosePos,
		colonPosition: colonPos,
	}
}

func (p *Parser) parseTableType() AstTypeTable {
	p.incrementRecursionCounter("type annotation")

	var (
		props []AstTableProp
		cstItems []CstTypeTableItem
		indexer *AstTableIndexer
	)

	start := p.snapshot()
	matchBrace := p.get_lexeme()

	p.expectAndConsume('{', new("table type"))

	for p.token_type != '}' {
		propsBefore := len(props)
		access := "ReadWrite"
		indexerBefore := indexer != nil

		var accessLoc *lex.Location

		if p.token_type == lex.Name && p.next_type != ':' && p.token_string != nil {
			switch *p.token_string {
			case "read":
				loc := p.snapshot()
				accessLoc = &loc
				access = "Read"

				p.nextLexeme()
			case "write":
				loc := p.snapshot()
				accessLoc = &loc
				access = "Write"

				p.nextLexeme()
			}
		}

		if p.token_type == '[' {
			begin := p.get_lexeme()

			p.nextLexeme()

			if (p.token_type == lex.RawString || p.token_type == lex.QuotedString) && p.next_type == ']' {
				var (
					cstStr *CstExprConstantString
					stringPos *lex.Location
				)

				if p.storeCstData {
					style, depth := p.extractStringDetails()
					sp := p.snapshot()
					stringPos = &sp
					cstStr = &CstExprConstantString{
						SourceString: p.token_string,
						QuoteStyle: int(style),
						BlockDepth: depth,
					}
				}

				chars := p.parseCharArray()
				indexerClosePos := p.token_location.Begin

				p.expectMatchAndConsume(']', begin.Type, begin.Location.Begin, nil)

				colonPos := p.token_location.Begin
				context2 := "table field"

				p.expectAndConsume(':', &context2)

				type_ := p.parseType()

				if typeLoc := type_.GetLocation(); chars != nil {
					props = append(props, AstTableProp{
						Name: lex.AstName{
							Value: *chars,
						},
						NodeLoc: &NodeLoc{begin.Location},
						Type: type_,
						Access: access,
						AccessLocation: accessLoc,
					})

					if p.storeCstData {
						closePos := indexerClosePos
						openPos := begin.Location.Begin
						sepPos := p.token_location.Begin
						cstItems = append(cstItems, CstTypeTableItem{
							Kind: "StringProperty",
							IndexerOpenPosition: &openPos,
							IndexerClosePosition: &closePos,
							ColonPosition: &colonPos,
							Separator: p.tableSeparator(),
							SeparatorPosition: &sepPos,
							StringInfo: cstStr,
							StringPosition: stringPos,
						})
					}

					_ = typeLoc
				} else {
					p.report(begin.Location, "String literal contains malformed escape sequence or \\0")
				}
			} else {
				if indexer != nil {
					badIdxRes := p.parseTableIndexer(access, accessLoc, begin)

					p.report(badIdxRes.node.Location, "Cannot have more than one table indexer")
				} else {
					idxRes := p.parseTableIndexer(access, accessLoc, begin)
					indexer = &idxRes.node

					if p.storeCstData {
						closePos := idxRes.indexerClosePosition
						colonPos := idxRes.colonPosition
						openPos := idxRes.indexerOpenPosition
						sepPos := p.token_location.Begin
						cstItems = append(cstItems, CstTypeTableItem{
							Kind: "Indexer",
							IndexerOpenPosition: &openPos,
							IndexerClosePosition: &closePos,
							ColonPosition: &colonPos,
							Separator: p.tableSeparator(),
							SeparatorPosition: &sepPos,
						})
					}
				}
			}
		} else if len(props) == 0 && indexer == nil && !(p.token_type == lex.Name && p.next_type == ':') {
			// Array-style table type
			type_ := p.parseType()
			typeLoc := type_.GetLocation()
			indexLocation := typeLoc

			if DesugaredArrayTypeReferenceIsEmpty {
				indexLocation = lex.Location{
					Begin: start.Begin,
					End: start.Begin,
				}
			}

			index := AstTypeReference{
				NodeLoc: &NodeLoc{indexLocation},
				HasParameterList: false,
				Name: nameNumber,
				NameLocation: indexLocation,
			}
			idxVal := AstTableIndexer{
				Location: typeLoc,
				IndexType: index,
				ResultType: type_,
				Access: access,
				AccessLocation: accessLoc,
			}
			indexer = &idxVal

			break
		} else {
			ctx := "table field"
			nameOpt := p.parseNameOpt(&ctx)

			if nameOpt == nil {
				break
			}

			colonPos := p.token_location.Begin
			ctx2 := "table field"

			p.expectAndConsume(':', &ctx2)

			type_ := p.parseType()
			typeLoc := type_.GetLocation()
			_ = typeLoc

			props = append(props, AstTableProp{
				Name: nameOpt.Name,
				NodeLoc: nameOpt.NodeLoc,
				Type: type_,
				Access: access,
				AccessLocation: accessLoc,
			})

			if p.storeCstData {
				sepPos := p.token_location.Begin
				cstItems = append(cstItems, CstTypeTableItem{
					Kind: "Property",
					ColonPosition: &colonPos,
					Separator: p.tableSeparator(),
					SeparatorPosition: &sepPos,
				})
			}
		}

		if p.token_type == ',' || p.token_type == ';' {
			sep := CommaSeparator

			if p.token_type == ';' {
				sep = SemicolonSeparator
			}

			if len(props) > propsBefore {
				props[len(props)-1].Separator = sep
			} else if indexer != nil && !indexerBefore {
				indexer.Separator = sep
			}

			p.nextLexeme()
		} else if p.token_type != '}' {
			break
		}
	}

	endLoc := p.snapshot()
	searchTrue := true

	p.expectMatchAndConsume('}', matchBrace.Type, matchBrace.Location.Begin, &searchTrue)

	if p.semicolonsOnOneLine && start.Begin.Line == endLoc.End.Line {
		semicolonTypeEntries(indexer, props)
	}

	node := AstTypeTable{
		NodeLoc: &NodeLoc{
			lex.Location{
				Begin: start.Begin,
				End: endLoc.End,
			},
		},
		Props: props,
		Indexer: indexer,
	}

	p.attachTypeTableComments(&node)

	if p.storeCstData {
		p.cstNodes[cstKeyOf(node)] = CstTypeTable{
			Items: cstItems,
			IsArray: indexer != nil && len(props) == 0,
		}
	}

	return node
}

// parseFunctionType parses function types
func (p *Parser) parseFunctionType(allowPack bool) (AstType, AstTypePack) {
	p.incrementRecursionCounter("type annotation")

	forceFunctionType := p.token_type == '<'
	begin := p.get_lexeme()

	var (
		openGenPos lex.Position
		genCommaPos []lex.Position
		closeGenPos lex.Position
		openGenPosRef, closeGenPosRef *lex.Position
	)

	if p.storeCstData {
		openGenPosRef = &openGenPos
		closeGenPosRef = &closeGenPos
	}

	generics, genericPacks := p.parseGenericTypeList(false, openGenPosRef, &genCommaPos, closeGenPosRef)
	paramStart := p.get_lexeme()

	p.expectAndConsume('(', new("function parameters"))

	p.matchRecovery[lex.SkinnyArrow]++

	var (
		params []AstType
		names []*AstArgumentName
		argCommaPos []lex.Position
		nameColonPos []*lex.Position
		varargAnnotation AstTypePack
	)

	if p.token_type != ')' {
		if p.storeCstData {
			varargAnnotation = p.parseTypeList(&params, &names, &argCommaPos, &nameColonPos)
		} else {
			varargAnnotation = p.parseTypeList(&params, &names, nil, nil)
		}
	}

	closeArgsPos := p.token_location.Begin
	searchTrue := true

	p.expectMatchAndConsume(')', paramStart.Type, paramStart.Location.Begin, &searchTrue)

	p.matchRecovery[lex.SkinnyArrow]--

	if len(names) > 0 {
		forceFunctionType = true
	}

	returnTypeIntroducer := p.token_type == lex.SkinnyArrow || p.token_type == ':'
	if len(params) == 1 && varargAnnotation == nil && !forceFunctionType && !returnTypeIntroducer {
		if allowPack {
			cp := argCommaPos
			node := AstTypePackExplicit{
				NodeLoc: &NodeLoc{
					lex.Location{
						Begin: paramStart.Location.Begin,
						End: closeArgsPos,
					},
				},
				Types: AstTypeList{
					Types: params,
				},
			}

			if openPos := paramStart.Location.Begin; p.storeCstData {
				p.cstNodes[cstKeyOf(node)] = CstTypePackExplicit{
					OpenParenthesesPosition: &openPos,
					CloseParenthesesPosition: &closeArgsPos,
					CommaPositions: &cp,
				}
			}

			return nil, node
		}

		return AstTypeGroup{
			NodeLoc: &NodeLoc{
				lex.Location{
					Begin: paramStart.Location.Begin,
					End: closeArgsPos,
				},
			},
			Type: params[0],
		}, nil
	}

	if !forceFunctionType && !returnTypeIntroducer && allowPack {
		var tailPtr *AstTypePack

		if varargAnnotation != nil {
			tailPtr = &varargAnnotation
		}

		cp := argCommaPos
		node := AstTypePackExplicit{
			NodeLoc: &NodeLoc{
				lex.Location{
					Begin: paramStart.Location.Begin,
					End: closeArgsPos,
				},
			},
			Types: AstTypeList{
				Types: params,
				TailType: tailPtr,
			},
		}

		if openPos := paramStart.Location.Begin; p.storeCstData {
			p.cstNodes[cstKeyOf(node)] = CstTypePackExplicit{
				OpenParenthesesPosition: &openPos,
				CloseParenthesesPosition: &closeArgsPos,
				CommaPositions: &cp,
			}
		}

		return nil, node
	}

	returnArrowPosition := p.token_location.Begin

	var tailPtr *AstTypePack

	if varargAnnotation != nil {
		tailPtr = &varargAnnotation
	}

	node := p.parseFunctionTypeTail(begin, generics, genericPacks, params, names, tailPtr)

	if p.storeCstData {
		p.cstNodes[cstKeyOf(node)] = CstTypeFunction{
			OpenGenericsPosition: openGenPosRef,
			GenericsCommaPositions: genCommaPos,
			CloseGenericsPosition: closeGenPosRef,
			OpenArgsPosition: paramStart.Location.Begin,
			ArgumentNameColonPositions: nameColonPos,
			ArgumentsCommaPositions: argCommaPos,
			CloseArgsPosition: closeArgsPos,
			ReturnArrowPosition: returnArrowPosition,
		}
	}

	return node, nil
}

// parseFunctionTypeTail completes a function type after params are parsed
func (p *Parser) parseFunctionTypeTail(begin lex.Lexeme, generics []AstGenericType, genericPacks []AstGenericTypePack, params []AstType, paramNames []*AstArgumentName, varargAnnotation *AstTypePack) AstType {
	p.incrementRecursionCounter("type annotation")

	if p.token_type == ':' {
		p.report(p.snapshot(), "Return types in function type annotations are written after '->' instead of ':'")
		p.nextLexeme()
	} else if p.token_type != lex.SkinnyArrow && len(generics) == 0 && len(genericPacks) == 0 && len(params) == 0 {
		p.report(lex.Location{
			Begin: begin.Location.Begin,
			End: p.prev_location.End,
		}, "Expected '->' after '()' when parsing function type; did you mean 'nil'?")

		return AstTypeReference{
			NodeLoc: &NodeLoc{begin.Location},
			HasParameterList: false,
			Name: nameNil,
			NameLocation: begin.Location,
		}
	} else {
		p.expectAndConsume(lex.SkinnyArrow, new("function type"))
	}

	returnType := p.parseReturnType()
	retTypeLoc := returnType.GetLocation()

	return AstTypeFunction{
		NodeLoc: &NodeLoc{
			lex.Location{
				Begin: begin.Location.Begin,
				End: retTypeLoc.End,
			},
		},
		Generics: generics,
		GenericPacks: genericPacks,
		ArgTypes: AstTypeList{
			Types: params,
			TailType: varargAnnotation,
		},
		ArgNames: paramNames,
		ReturnTypes: returnType,
	}
}

// parseTypeSuffix parses union (`|'), intersection (`&') and optional (`?') suffixes
func (p *Parser) parseTypeSuffix(type_ AstType, begin lex.Location) AstType {
	var parts []AstType

	if type_ != nil {
		parts = append(parts, type_)
	}

	p.incrementRecursionCounter("type annotation")

	var (
		isIntersection, isUnion bool
		optionalCount int
		separatorPositions []lex.Position
		leadingPosition *lex.Position
	)

loop:
	for {
		separatorPosition := p.token_location.Begin

		switch t := p.token_type; t {
		case '|':
			p.nextLexeme()

			oldRecursion := p.recursionCounter
			typePart, _ := p.parseSimpleType(false)
			p.recursionCounter = oldRecursion

			if typePart != nil {
				parts = append(parts, typePart)
			}

			isUnion = true

			// a separator with no type before it is a leading one, which is recorded whether or not CST data is stored
			if type_ == nil && leadingPosition == nil {
				leadingPosition = &separatorPosition
			} else if p.storeCstData {
				separatorPositions = append(separatorPositions, separatorPosition)
			}
		case '?':
			loc := p.snapshot()

			p.nextLexeme()

			parts = append(parts, AstTypeOptional{
				NodeLoc: &NodeLoc{loc},
			})
			optionalCount++
			isUnion = true
		case '&':
			p.nextLexeme()

			oldRecursion := p.recursionCounter
			typePart, _ := p.parseSimpleType(false)
			p.recursionCounter = oldRecursion

			if typePart != nil {
				parts = append(parts, typePart)
			}

			isIntersection = true

			// a separator with no type before it is a leading one, which is recorded whether or not CST data is stored
			if type_ == nil && leadingPosition == nil {
				leadingPosition = &separatorPosition
			} else if p.storeCstData {
				separatorPositions = append(separatorPositions, separatorPosition)
			}
		case lex.Dot3:
			p.report(p.snapshot(), "Unexpected '...' after type annotation")
			p.nextLexeme()
		default:
			break loop
		}

		if len(parts) > TypeLengthLimit+optionalCount {
			p.raise(parts[len(parts)-1].GetLocation(), "Exceeded allowed type length; simplify your type annotation to make the code compile")
		}
	}

	if len(parts) == 1 && !isUnion && !isIntersection {
		return parts[0]
	}

	if isUnion && isIntersection {
		p.reportTypeError(lex.Location{
			Begin: begin.Begin,
			End: parts[len(parts)-1].GetLocation().End,
		}, parts, "Mixing union and intersection types is not allowed; consider wrapping in parentheses.")
	}

	if len(parts) == 0 {
		return AstTypeError{
			NodeLoc: &NodeLoc{begin},
			IsMissing: true,
			MessageIndex: len(p.parseErrors),
		}
	}

	loc := lex.Location{
		Begin: begin.Begin,
		End: parts[len(parts)-1].GetLocation().End,
	}

	if isUnion {
		node := AstTypeUnion{
			NodeLoc: &NodeLoc{loc},
			Types: parts,
			LeadingSymbol: leadingPosition != nil,
		}

		if p.storeCstData {
			p.cstNodes[cstKeyOf(node)] = CstTypeUnion{
				LeadingPosition: leadingPosition,
				SeparatorPositions: separatorPositions,
			}
		}

		return node
	}

	node := AstTypeIntersection{
		NodeLoc: &NodeLoc{loc},
		Types: parts,
		LeadingSymbol: leadingPosition != nil,
	}

	if p.storeCstData {
		p.cstNodes[cstKeyOf(node)] = CstTypeIntersection{
			LeadingPosition: leadingPosition,
			SeparatorPositions: separatorPositions,
		}
	}

	return node
}

// parseSimpleTypeOrPack parses a single type (possibly pack if followed by `...')
func (p *Parser) parseSimpleTypeOrPack() (AstType, AstTypePack) {
	oldRecursion := p.recursionCounter
	begin := p.snapshot()
	type_, typePack := p.parseSimpleType(true)

	if typePack != nil {
		return nil, typePack
	}

	p.recursionCounter = oldRecursion
	type_ = p.parseTypeSuffix(type_, begin)
	p.recursionCounter = oldRecursion

	return type_, nil
}

// parseType parses a full type expression
func (p *Parser) parseType() AstType {
	oldRecursion := p.recursionCounter
	begin := p.snapshot()

	var type_ AstType

	if p.token_type != '|' && p.token_type != '&' {
		type_, _ = p.parseSimpleType(false)
		p.recursionCounter = oldRecursion
	}

	type_ = p.parseTypeSuffix(type_, begin)
	p.recursionCounter = oldRecursion

	return type_
}

// parseSimpleType parses an atomic type, possibly returning a type pack
func (p *Parser) parseSimpleType(allowPack bool) (AstType, AstTypePack) {
	p.incrementRecursionCounter("type annotation")

	start := p.snapshot()

	switch p.token_type {
	case lex.Attribute, lex.AttributeOpen:
		// only declarations, which aren't parsed, can have them
		return p.reportTypeError(start, nil, "attributes are not allowed in declaration context"), nil
	case lex.ReservedNil:
		p.nextLexeme()

		return AstTypeReference{
			NodeLoc: &NodeLoc{start},
			HasParameterList: false,
			Name: nameNil,
			NameLocation: start,
		}, nil
	case lex.ReservedTrue:
		p.nextLexeme()

		return AstTypeSingletonBool{
			NodeLoc: &NodeLoc{start},
			Value: true,
		}, nil
	case lex.ReservedFalse:
		p.nextLexeme()

		return AstTypeSingletonBool{
			NodeLoc: &NodeLoc{start},
			Value: false,
		}, nil
	case lex.RawString, lex.QuotedString:
		if chars := p.parseCharArray(); chars != nil {
			return AstTypeSingletonString{
				NodeLoc: &NodeLoc{start},
				Value: *chars,
			}, nil
		}

		return p.reportTypeError(start, nil, "String literal contains malformed escape sequence"), nil
	case lex.InterpStringBegin, lex.InterpStringSimple:
		p.parseInterpString()
		return p.reportTypeError(start, nil, "Interpolated string literals cannot be used as types"), nil
	case lex.BrokenString:
		p.nextLexeme()
		return p.reportTypeError(start, nil, "Malformed string; did you forget to finish it?"), nil
	case lex.Name:
		ctx := "type name"
		name := p.parseName(&ctx)

		var (
			prefix *string
			prefixLoc *lex.Location
			prefixPointPos *lex.Position
		)

		if p.token_type == '.' {
			pos := p.token_location.Begin
			prefixPointPos = &pos

			p.nextLexeme()

			ctx2 := "field name"
			nameCopy := name.Name.Value
			prefix = &nameCopy
			loc := name.Location
			prefixLoc = &loc
			name = p.parseIndexName(&ctx2, pos)
		} else if p.token_type == lex.Dot3 {
			p.report(p.snapshot(), "Unexpected '...' after type name; type pack is not allowed in this context")
			p.nextLexeme()
		} else if name.Name.Value == "typeof" {
			typeofBegin := p.get_lexeme()
			ctx3 := "typeof type"

			p.expectAndConsume('(', &ctx3)

			expr := p.parseExpr(0)
			endLoc := p.token_location

			p.expectMatchAndConsume(')', typeofBegin.Type, typeofBegin.Location.Begin, nil)

			node := AstTypeTypeof{
				NodeLoc: &NodeLoc{
					lex.Location{
						Begin: start.Begin,
						End: endLoc.End,
					},
				},
				Expr: expr,
			}

			if p.storeCstData {
				p.cstNodes[cstKeyOf(node)] = CstTypeTypeof{
					OpenPosition: typeofBegin.Location.Begin,
					ClosePosition: endLoc.Begin,
				}
			}

			return node, nil
		}

		var (
			hasParams bool
			params []AstTypeOrPack
			openPos lex.Position
			commaPos []lex.Position
			closePos lex.Position
			openPosRef, closePosRef *lex.Position
		)

		if p.storeCstData {
			openPosRef = &openPos
			closePosRef = &closePos
		}

		if p.token_type == '<' {
			hasParams = true
			params = p.parseTypeParams(openPosRef, &commaPos, closePosRef)
		}

		node := AstTypeReference{
			NodeLoc: &NodeLoc{
				lex.Location{
					Begin: start.Begin,
					End: p.prev_location.End,
				},
			},
			HasParameterList: hasParams,
			Prefix: prefix,
			PrefixLocation: prefixLoc,
			Name: name.Name.Value,
			NameLocation: name.Location,
			Parameters: params,
		}

		if p.storeCstData {
			p.cstNodes[cstKeyOf(node)] = CstTypeReference{
				PrefixPointPosition: prefixPointPos,
				OpenParametersPosition: openPosRef,
				ParametersCommaPositions: commaPos,
				CloseParametersPosition: closePosRef,
			}
		}

		return node, nil
	case '{':
		return p.parseTableType(), nil
	case '(', '<':
		return p.parseFunctionType(allowPack)
	case lex.ReservedFunction:
		p.nextLexeme()
		return p.reportTypeError(start, nil, "Using 'function' as a type annotation is not supported, consider replacing with a function type annotation e.g. '(...any) -> ...any'"), nil
	}

	// the error covers the gap since the previous token, where the type was expected, and the token found instead. The node only covers the gap.
	p.report(lex.Location{
		Begin: p.prev_location.End,
		End: start.End,
	}, fmt.Sprintf("Expected type, got %s", p.get_lexeme().String()))

	return AstTypeError{
		NodeLoc: &NodeLoc{
			lex.Location{
				Begin: p.prev_location.End,
				End: start.Begin,
			},
		},
		Types: nil,
		IsMissing: true,
		MessageIndex: len(p.parseErrors),
	}, nil
}

// parseVariadicArgumentTypePack parses T... or Name...
func (p *Parser) parseVariadicArgumentTypePack() AstTypePackVariadicOrGeneric {
	if p.token_type == lex.Name && p.next_type == lex.Dot3 {
		ctx := "generic name"
		name := p.parseName(&ctx)
		ellipsisPos := p.token_location.Begin

		p.nextLexeme() // consume ...

		node := AstTypePackGeneric{
			NodeLoc: &NodeLoc{
				lex.Location{
					Begin: name.Location.Begin,
					End: p.prev_location.End,
				},
			},
			GenericName: name.Name.Value,
		}

		if p.storeCstData {
			p.cstNodes[cstKeyOf(node)] = CstTypePackGeneric{
				EllipsisPosition: ellipsisPos,
			}
		}

		return node
	}

	varTy := p.parseType()
	varLoc := varTy.GetLocation()

	return AstTypePackVariadic{
		NodeLoc: &NodeLoc{varLoc},
		VariadicType: varTy,
	}
}

// parseTypePack parses `...' Type or Name `...'
func (p *Parser) parseTypePack() AstTypePackVariadicOrGeneric {
	if p.token_type == lex.Dot3 {
		start := p.snapshot()

		p.nextLexeme()

		varTy := p.parseType()
		varLoc := varTy.GetLocation()

		return AstTypePackVariadic{
			NodeLoc: &NodeLoc{
				lex.Location{
					Begin: start.Begin,
					End: varLoc.End,
				},
			},
			VariadicType: varTy,
		}
	} else if p.token_type == lex.Name && p.next_type == lex.Dot3 {
		ctx := "generic name"
		name := p.parseName(&ctx)
		ellipsisPos := p.token_location.Begin

		p.nextLexeme() // consume ...

		node := AstTypePackGeneric{
			NodeLoc: &NodeLoc{
				lex.Location{
					Begin: name.Location.Begin,
					End: p.prev_location.End,
				},
			},
			GenericName: name.Name.Value,
		}

		if p.storeCstData {
			p.cstNodes[cstKeyOf(node)] = CstTypePackGeneric{
				EllipsisPosition: ellipsisPos,
			}
		}

		return node
	}

	panic("parseTypePack called when shouldParseTypePack() is false")
}

// parseTypeParams parses `<' TypeOrPack `>'
func (p *Parser) parseTypeParams(openingPosRef *lex.Position, commaPosRef *[]lex.Position, closingPosRef *lex.Position) (params []AstTypeOrPack) {
	if p.token_type == '<' {
		begin := p.get_lexeme()

		if openingPosRef != nil {
			*openingPosRef = begin.Location.Begin
		}

		p.nextLexeme()

		for {
			if p.shouldParseTypePack() {
				pack := p.parseTypePack()
				typePack := AstTypePack(pack)
				params = append(params, AstTypeOrPack{
					Pack: &typePack,
				})
			} else if p.token_type == '(' {
				beginParen := p.snapshot()

				if type_, typePack := p.parseSimpleType(true); typePack != nil {
					if explicit, ok := typePack.(AstTypePackExplicit); ok && len(explicit.Types.Types) == 1 && explicit.Types.TailType == nil && (p.token_type == '|' || p.token_type == '?' || p.token_type == '&') {
						parenTy := explicit.Types.Types[0]
						inner := AstTypeGroup{
							NodeLoc: &NodeLoc{parenTy.GetLocation()},
							Type: parenTy,
						}
						t2 := p.parseTypeSuffix(inner, beginParen)
						params = append(params, AstTypeOrPack{
							Type: &t2,
						})
					} else {
						params = append(params, AstTypeOrPack{
							Pack: &typePack,
						})
					}
				} else {
					t2 := p.parseTypeSuffix(type_, beginParen)
					params = append(params, AstTypeOrPack{
						Type: &t2,
					})
				}
			} else if p.token_type == '>' && len(params) == 0 {
				break
			} else {
				t := p.parseType()
				params = append(params, AstTypeOrPack{
					Type: &t,
				})
			}

			if p.token_type == ',' {
				if commaPosRef != nil {
					*commaPosRef = append(*commaPosRef, p.token_location.Begin)
				}

				p.nextLexeme()
			} else {
				break
			}
		}

		if closingPosRef != nil {
			*closingPosRef = p.token_location.Begin
		}

		p.expectMatchAndConsume('>', begin.Type, begin.Location.Begin, nil)
	}

	return
}
