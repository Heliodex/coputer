package main

import (
	"fmt"

	"github.com/Heliodex/coputer/ast/lex"
)

// The core of the code

func (p *Parser) parseBinding(isConst bool) Binding {
	nameOpt := p.parseNameOpt(new("variable name"))

	var bindingName Binding

	if nameOpt != nil {
		bindingName = *nameOpt
	} else {
		bindingName = Binding{
			Name: lex.AstName{
				Value: nameError,
			},
			NodeLoc: &NodeLoc{p.snapshot()},
		}
	}

	colonPos := p.token_location.Begin
	annotation := p.parseOptionalType()

	return Binding{
		NodeLoc: bindingName.NodeLoc,
		Name: bindingName.Name,
		Annotation: annotation,
		ColonPosition: &colonPos,
		IsConst: isConst,
	}
}

// bindinglist ::= (binding | `...') [`,' bindinglist]
func (p *Parser) parseBindingList(result *[]Binding, allowDot3 bool, commaPositions *[]lex.Position, initialComma *lex.Position, varargAnnotColonPos *[]*lex.Position, isConst bool) (bool, *lex.Location, AstTypePack) {
	localCommaPositions := []lex.Position{}

	if commaPositions != nil && initialComma != nil {
		localCommaPositions = append(localCommaPositions, *initialComma)
	}

	for {
		if p.token_type == lex.Dot3 && allowDot3 {
			varargLocation := p.snapshot()

			p.nextLexeme()

			var tailAnnotation AstTypePack

			if p.token_type == ':' {
				if varargAnnotColonPos != nil {
					(*varargAnnotColonPos)[0] = &p.token_location.Begin
				}

				p.nextLexeme()

				tailAnnotation = p.parseVariadicArgumentTypePack()
			}

			if commaPositions != nil {
				*commaPositions = append(*commaPositions, localCommaPositions...)
			}

			return true, &varargLocation, tailAnnotation
		}

		*result = append(*result, p.parseBinding(isConst))

		if p.token_type != ',' {
			break
		}

		if commaPositions != nil {
			localCommaPositions = append(localCommaPositions, p.token_location.Begin)
		}

		p.nextLexeme()
	}

	if commaPositions != nil {
		*commaPositions = append(*commaPositions, localCommaPositions...)
	}

	return false, nil, nil
}

// stat ::=
// varlist `=' explist |
// functioncall |
// do block end |
// while exp do block end |
// repeat block until exp |
// if exp then block {elseif exp then block} [else block] end |
// for binding `=' exp `,' exp [`,' exp] do block end |
// for namelist in explist do block end |
// function funcname funcbody |
// attributes function funcname funcbody |
// local function Name funcbody |
// local attributes function Name funcbody |
// local namelist [`=' explist]
// laststat ::= return [explist] | break
func (p *Parser) parseStat() AstStat {
	switch type_ := p.token_type; type_ {
	case lex.Attribute, lex.AttributeOpen:
		return p.parseAttributeStat()
	case lex.ReservedBreak:
		return p.parseBreak()
	case lex.ReservedDo:
		return p.parseDo()
	case lex.ReservedFor:
		return p.parseFor()
	case lex.ReservedFunction:
		return p.parseFunctionStat(nil)
	case lex.ReservedIf:
		return p.parseIf()
	case lex.ReservedLocal:
		return p.parseLocal(p.snapshot(), p.token_location.Begin, nil, false)
	case lex.ReservedRepeat:
		return p.parseRepeat()
	case lex.ReservedReturn:
		return p.parseReturn()
	case lex.ReservedWhile:
		return p.parseWhile()
	}

	start_column := p.token_location.Begin.Column
	start_line := p.token_location.Begin.Line
	expr := p.parsePrimaryExpr(true)

	if e, ok := expr.(AstExprCall); ok {
		return &AstStatExpr{
			NodeLoc: e.NodeLoc,
			Expr: e,
		}
	}

	if p.token_type == ',' || p.token_type == '=' {
		return p.parseAssignment(expr)
	}

	operator, ok := CompoundLookup[p.token_type]
	if ok {
		return p.parseCompoundAssignment(expr, operator)
	}

	var ident *string

	if e, ok := expr.(AstExprGlobal); ok {
		ident = &e.Name
	} else if e, ok := expr.(AstExprLocal); ok {
		ident = &e.Local.Name
	}

	if ident != nil && *ident == "type" {
		loc := expr.GetLocation()

		return p.parseTypeAlias(loc, false, loc.Begin)
	}

	if ident != nil && *ident == "export" {
		if p.token_type == lex.ReservedLocal || p.token_type == lex.ReservedFunction || p.token_type == lex.Name && p.token_string != nil && *p.token_string == "const" {
			return p.parseExportValue(expr.GetLocation(), expr.GetLocation().Begin, nil)
		}

		if p.token_type == lex.Name && p.token_string != nil && *p.token_string == "type" {
			typeKeywordPos := p.token_location.Begin

			p.nextLexeme()

			return p.parseTypeAlias(expr.GetLocation(), true, typeKeywordPos)
		}
	}

	if ident != nil && *ident == "continue" {
		return p.parseContinue(expr.GetLocation())
	}

	if ident != nil && *ident == "const" {
		// `const` is a contextual keyword; parsePrimaryExpr has already
		// consumed it, so pass its location through to parseLocal.
		return p.parseLocal(expr.GetLocation(), expr.GetLocation().Begin, nil, true)
	}

	if start_line == p.token_location.Begin.Line && start_column == p.token_location.Begin.Column {
		p.nextLexeme()
	}

	return p.reportStatError(expr.GetLocation(), []AstExpr{expr}, nil, "Incomplete statement: expected assignment or a function call")
}

func (p *Parser) parseBlockNoScope() *AstStatBlock {
	var body []AstStat

	prevPos := p.prev_location.End

	// fmt.Println("Current token type at start of block:", token_type)
	for !BlockFollow[p.token_type] {
		oldRecursion := p.recursionCounter
		p.recursionCounter++
		stat := p.parseStat()
		p.recursionCounter = oldRecursion

		if p.token_type == ';' {
			p.nextLexeme()
			stat.SetHasSemicolon()

			loc := stat.GetLocation()

			// the fact that a table assignment isn't used here in the Luau implementation makes me suspicious that it's intended to be modified later on after returning
			stat.SetLocation(lex.Location{
				Begin: loc.Begin,
				End: prevPos,
			})
		}

		body = append(body, stat)

		switch stat.(type) {
		case *AstStatBreak, *AstStatContinue, *AstStatReturn:
		default:
			continue
		}

		break // cuz I don't wanna label the loop
	}

	// fmt.Println("Parsed block with body:", body)
	block := &AstStatBlock{
		NodeLoc: &NodeLoc{
			lex.Location{
				Begin: prevPos,
				End: p.token_location.Begin,
			},
		},
		Body: body,
		HasEnd: false,
	}

	// attach the comments contained in this block; nested blocks are finished first, so comments end up on the deepest block containing them
	p.attachBlockComments(block)

	return block
}

// chunk ::= {stat [`;']} [laststat [`;']] block ::= chunk
func (p *Parser) parseBlock() *AstStatBlock {
	localsBegin := len(p.localStack)
	result := p.parseBlockNoScope()

	p.restoreLocals(localsBegin)

	return result
}

// if exp then block {elseif exp then block} [else block] end
func (p *Parser) parseIf() *AstStatIf {
	start := p.snapshot()

	p.nextLexeme()

	if p.token_type == lex.ReservedLocal {
		return p.parseIfLocalCondition(start)
	}

	if p.token_type == lex.Name && p.token_string != nil && *p.token_string == "const" && p.next_type == lex.Name {
		return p.parseIfLocalCondition(start)
	}

	cond := p.parseExpr(0)

	return p.parseIfTail(start, cond, nil, nil, false, nil, nil)
}

// parseIfLocalCondition parses `if local name = exp then ... end` and
// `if const name = exp then ... end` (LuauExperimentalIfLocalSyntax).
func (p *Parser) parseIfLocalCondition(start lex.Location) *AstStatIf {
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

	cond := p.parseExpr(0)
	localsBegin := len(p.localStack)
	condLocal := p.pushLocal(binding)
	node := p.parseIfTail(start, cond, condLocal, &keywordLocation, condIsConst, equalsPosition, func() {
		// The condition local is only visible in the then-block
		p.restoreLocals(localsBegin)
	})

	return node
}

// parseIfTail parses the then-block and optional else/elseif of an if statement.
// afterThen, when non-nil, runs after the then-block is parsed (used by
// `if local`/`if const` to scope the condition local to the then-block only).
func (p *Parser) parseIfTail(start lex.Location, cond AstExpr, condLocal *AstLocal, condKeyword *lex.Location, condIsConst bool, condEquals *lex.Location, afterThen func()) *AstStatIf {
	// Then_location := token_location

	// okay what the package main import ( "fmt" "net/http" "time" ) func greet(w http.ResponseWriter, r *http.Request) { fmt.Fprintf(w, "Hello World! %s", time.Now()) } func main() { http.HandleFunc("/", greet); http.ListenAndServe(":8080", nil) }
	Then_begin := p.token_location.Begin
	Then_end := p.token_location.End

	var thenLocation *lex.Location

	if p.expectAndConsume(lex.ReservedThen, nil) {
		// do we intend to copy it here or smth or what??
		thenLocation = &lex.Location{
			Begin: Then_begin,
			End: Then_end,
		}
	}

	thenBody := p.parseBlock()

	if afterThen != nil {
		afterThen()
	}

	var elsebody AstStat

	end := start

	var elseLocation *lex.Location

	if p.token_type == lex.ReservedElseif {
		thenBody.HasEnd = true
		oldRecursionCount := p.recursionCounter
		p.recursionCounter++
		el := p.snapshot()
		elseLocation = &el
		elsebody = p.parseIf()
		end = elsebody.GetLocation()
		p.recursionCounter = oldRecursionCount
	} else {
		ThenElse_begin := p.token_location.Begin
		ThenElse_type := p.token_type

		if p.token_type == lex.ReservedElse {
			thenBody.HasEnd = true
			el := p.snapshot()
			elseLocation = &el
			ThenElse_type = p.token_type
			ThenElse_begin = p.token_location.Begin
			ThenElse_end := p.token_location.End

			p.nextLexeme()

			body := p.parseBlock()
			body.Location.Begin = ThenElse_end
			elsebody = body
		}

		end = p.snapshot()

		if hasEnd := p.expectMatchEndAndConsume(lex.ReservedEnd, ThenElse_type, ThenElse_begin); elsebody != nil {
			if eb, ok := elsebody.(*AstStatBlock); ok {
				eb.HasEnd = hasEnd
			}
		} else {
			thenBody.HasEnd = hasEnd
		}
	}

	return &AstStatIf{
		NodeLoc: &NodeLoc{
			lex.Location{
				Begin: start.Begin,
				End: end.End,
			},
		},
		Condition: cond, // sorry, it's my cawndishawn
		ThenBody: *thenBody,
		ElseBody: elsebody,
		ThenLocation: thenLocation,
		ElseLocation: elseLocation,
		ConditionLocal: condLocal,
		ConditionIsConst: condIsConst,
		ConditionKeywordLocation: condKeyword,
		ConditionEqualsLocation: condEquals,
	}
}

// while exp do block end
func (p *Parser) parseWhile() *AstStatWhile {
	start := p.snapshot()

	p.nextLexeme()

	cond := p.parseExpr(0)
	Do_begin := p.token_location.Begin
	Do_end := p.token_location.End
	Do_type := p.token_type
	hasDo := p.expectAndConsume(lex.ReservedDo, new("while loop"))
	p.functionStack[len(p.functionStack)-1].LoopDepth++
	body := p.parseBlock()
	p.functionStack[len(p.functionStack)-1].LoopDepth--
	end := p.snapshot()
	hasEnd := p.expectMatchEndAndConsume(lex.ReservedEnd, Do_type, Do_begin)
	body.HasEnd = hasEnd

	return &AstStatWhile{
		NodeLoc: &NodeLoc{
			lex.Location{
				Begin: start.Begin,
				End: end.End,
			},
		},
		Condition: cond,
		Body: body,
		HasDo: hasDo,
		DoLocation: lex.Location{
			Begin: Do_begin,
			End: Do_end,
		},
	}
}

// repeat block until exp
func (p *Parser) parseRepeat() *AstStatRepeat {
	start := p.snapshot()
	Repeat_begin := p.token_location.Begin
	Repeat_type := p.token_type

	p.nextLexeme() // repeat

	localsBegin := len(p.localStack)
	p.functionStack[len(p.functionStack)-1].LoopDepth++
	body := p.parseBlock()
	p.functionStack[len(p.functionStack)-1].LoopDepth--
	untilPosition := p.token_location.Begin
	hasUntil := p.expectMatchAndConsume(lex.ReservedUntil, Repeat_type, Repeat_begin, nil)
	cond := p.parseExpr(0)

	p.restoreLocals(localsBegin)

	node := &AstStatRepeat{
		NodeLoc: &NodeLoc{
			lex.Location{
				Begin: start.Begin,
				End: cond.GetLocation().End,
			},
		},
		Condition: cond,
		Body: body,
		HasUntil: hasUntil,
	}

	if p.storeCstData {
		p.cstNodes[cstKeyOf(node)] = CstStatRepeat{
			UntilPosition: untilPosition,
		}
	}

	return node
}

// do block end
func (p *Parser) parseDo() *AstStatBlock {
	start := p.snapshot()
	Do_begin := p.token_location.Begin
	Do_type := p.token_type

	p.nextLexeme() // do

	body := p.parseBlock()
	body.Location.Begin = start.Begin
	endLocation := p.snapshot()
	body.HasEnd = p.expectMatchEndAndConsume(lex.ReservedEnd, Do_type, Do_begin)

	if body.HasEnd {
		body.Location.End = endLocation.End
	}

	if p.storeCstData {
		p.cstNodes[cstKeyOf(body)] = CstStatDo{
			EndPosition: endLocation.Begin,
		}
	}

	return body
}

// for binding `=' exp `,' exp [`,' exp] do block end |
// for bindinglist in explist do block end |
func (p *Parser) parseFor() AstStatForOrForIn {
	start := p.snapshot()

	p.nextLexeme() // for

	varname := p.parseBinding(false)

	if p.token_type == '=' { // === lel
		equalsPosition := p.token_location.Begin

		p.nextLexeme()

		from := p.parseExpr(0)
		endCommaPosition := p.token_location.Begin

		p.expectAndConsume(',', new("index range"))

		to := p.parseExpr(0)

		var (
			stepCommaPosition *lex.Position
			step AstExpr
		)

		if p.token_type == ',' {
			stepCommaPosition = &p.token_location.Begin

			p.nextLexeme()

			step = p.parseExpr(0)
		}

		Do_begin := p.token_location.Begin
		Do_end := p.token_location.End
		Do_type := p.token_type
		context2 := "for loop"
		hasDo := p.expectAndConsume(lex.ReservedDo, &context2)
		localsBegin := len(p.localStack)
		p.functionStack[len(p.functionStack)-1].LoopDepth++
		var_ := p.pushLocal(varname) // and here I was laughing at the fact I could call variables 'end'...
		body := p.parseBlock()
		p.functionStack[len(p.functionStack)-1].LoopDepth--

		p.restoreLocals(localsBegin)

		end := p.token_location.End
		hasEnd := p.expectMatchEndAndConsume(lex.ReservedEnd, Do_type, Do_begin)
		body.HasEnd = hasEnd
		node := &AstStatFor{
			NodeLoc: &NodeLoc{
				lex.Location{
					Begin: start.Begin,
					End: end,
				},
			},
			Var: var_,
			From: from,
			To: to,
			Step: step,
			Body: body,
			HasDo: hasDo,
			DoLocation: lex.Location{
				Begin: Do_begin,
				End: Do_end,
			},
		}

		if p.storeCstData {
			p.cstNodes[cstKeyOf(node)] = CstStatFor{
				AnnotationColonPosition: varname.ColonPosition,
				EqualsPosition: equalsPosition,
				EndCommaPosition: endCommaPosition,
				StepCommaPosition: stepCommaPosition,
			}
		}

		return node
	}

	names := &[]Binding{varname}
	varsCommaPosition := &[]lex.Position{}

	if p.token_type == ',' {
		initialCommaPos := &p.token_location.Begin

		p.nextLexeme()
		p.parseBindingList(names, false, varsCommaPosition, initialCommaPos, nil, false)
	}

	inLocation := p.snapshot()
	context := "for loop"
	hasIn := p.expectAndConsume(lex.ReservedIn, &context)
	values := []AstExpr{}

	if valuesCommaPositions := []lex.Position{}; p.storeCstData {
		p.parseExprList(&values, &valuesCommaPositions)
	} else {
		p.parseExprList(&values, nil)
	}

	Do_begin := p.token_location.Begin
	Do_end := p.token_location.End
	Do_type := p.token_type
	hasDo := p.expectAndConsume(lex.ReservedDo, &context)
	localsBegin := len(p.localStack)
	p.functionStack[len(p.functionStack)-1].LoopDepth++

	var vars []*AstLocal

	for _, binding := range *names {
		vars = append(vars, p.pushLocal(binding))
	}

	body := p.parseBlock()
	p.functionStack[len(p.functionStack)-1].LoopDepth--

	p.restoreLocals(localsBegin)

	end := p.token_location.End
	hasEnd := p.expectMatchEndAndConsume(lex.ReservedEnd, Do_type, Do_begin)
	body.HasEnd = hasEnd
	node := &AstStatForIn{
		NodeLoc: &NodeLoc{
			lex.Location{
				Begin: start.Begin,
				End: end,
			},
		},
		Vars: vars,
		Values: values,
		Body: body,
		HasIn: hasIn,
		InLocation: inLocation,
		HasDo: hasDo,
		DoLocation: lex.Location{
			Begin: Do_begin,
			End: Do_end,
		},
	}

	if p.storeCstData {
		p.cstNodes[cstKeyOf(node)] = CstStatForIn{
			VarsAnnotationColonPositions: extractAnnotationColonPositions(*names),
			VarsCommaPositions: *varsCommaPosition,
			ValuesCommaPositions: *varsCommaPosition, // TODO: check lel
		}
	}

	return node
}

// function funcname funcbody
func (p *Parser) parseFunctionStat(attributes Attrs) *AstStatFunction {
	start := p.snapshot()

	if len(attributes) > 0 {
		start = attributes[0].Location
	}

	matchFunction := p.get_lexeme()

	p.nextLexeme()

	debugnameRef := []*string{nil} // todo length check bruh
	hasRef := []bool{false}
	expr := p.parseFunctionName(hasRef, &debugnameRef)
	p.matchRecovery[lex.ReservedEnd]++
	body, _ := p.parseFunctionBody(hasRef[0], matchFunction, debugnameRef[0], nil, attributes, false)
	p.matchRecovery[lex.ReservedEnd]--
	node := &AstStatFunction{
		NodeLoc: &NodeLoc{
			lex.Location{
				Begin: start.Begin,
				End: body.GetLocation().End,
			},
		},
		Name: expr,
		Func: body,
	}

	if p.storeCstData {
		p.cstNodes[cstKeyOf(node)] = CstStatFunction{
			FunctionKeywordPosition: matchFunction.Location.Begin,
		}
	}

	return node
}

// attribute ::= '@' NAME
func (p *Parser) parseAttribute(attributes *Attrs) {
	if p.token_type == lex.Attribute {
		loc := p.snapshot()

		var name string

		if p.token_string != nil {
			name = *p.token_string
		}

		type_ := p.validateAttribute(loc, name, *attributes, nil)

		p.nextLexeme()

		var typ string

		if type_ != nil {
			typ = *type_
		}

		nameCopy := name
		*attributes = append(*attributes, AstAttr{
			NodeLoc: &NodeLoc{loc},
			Type: typ,
			Args: nil,
			Name: &nameCopy,
		})
	} else {
		open_begin := p.token_location.Begin
		open_end := p.token_location.End
		// AttributeOpen case
		open_type := p.token_type

		p.nextLexeme()

		if p.token_type != ']' {
			for {
				ctx := "attribute name"
				name_ := p.parseName(&ctx)
				attrName := name_.Name.Value
				nameLoc := name_.NodeLoc.Location

				var (
					args []AstExpr
					argsLocation lex.Location
				)

				if p.token_type == lex.RawString || p.token_type == lex.QuotedString || p.token_type == '{' || p.token_type == '(' {
					var argsOpenLoc lex.Location

					args, argsLocation, argsOpenLoc = p.parseCallList(nil)
					_ = argsOpenLoc

					for _, arg := range args {
						if !ConstantLiteral(arg) && !isLiteralTable(arg) {
							p.report(argsLocation, "Only literals can be passed as arguments for attributes")
						}
					}
				}

				p.validateAttribute(nameLoc, attrName, *attributes, args)

				attrNameCopy := attrName
				*attributes = append(*attributes, AstAttr{
					NodeLoc: &NodeLoc{nameLoc},
					Type: "Unknown",
					Args: args,
					Name: &attrNameCopy,
				})

				if p.token_type == ',' {
					p.nextLexeme()
				} else {
					break
				}
			}
		} else {
			p.report(lex.Location{
				Begin: open_begin,
				End: open_end,
			}, "Attribute list cannot be empty")
		}

		p.expectMatchAndConsume(']', open_type, open_begin, nil)
	}
}

// attributes ::= {attribute}
func (p *Parser) parseAttributes() (attributes Attrs) {
	for p.token_type == lex.Attribute || p.token_type == lex.AttributeOpen {
		p.parseAttribute(&attributes)
	}

	return
}

// attributes local function Name funcbody
// attributes function funcname funcbody
// attributes `declare function' Name`(' [parlist] `)' [`:` Type]
// declare Name '{' Name ':' attributes `(' [parlist] `)' [`:` Type] '}'
func (p *Parser) parseAttributeStat() AstStat {
	attributes := p.parseAttributes()
	type_ := p.token_type

	switch type_ {
	case lex.Name:
		if p.token_string != nil && *p.token_string == "export" {
			keywordPosition := p.token_location.Begin

			p.nextLexeme() // consume 'export'

			return p.parseExportValue(p.snapshot(), keywordPosition, attributes)
		}

		if p.token_string != nil && *p.token_string == "const" {
			keywordPosition := p.token_location.Begin

			p.nextLexeme() // consume 'const'

			return p.parseLocal(p.snapshot(), keywordPosition, attributes, true)
		}
	case lex.ReservedFunction:
		return p.parseFunctionStat(attributes)
	case lex.ReservedLocal:
		return p.parseLocal(p.snapshot(), p.token_location.Begin, attributes, false)
	}

	currLex := lex.Lexeme{
		Type: p.token_type,
		Codepoint: p.token_codepoint,
	}

	if p.token_string != nil {
		currLex.Data = []byte(*p.token_string)
	}

	return p.reportStatError(p.snapshot(), nil, nil, fmt.Sprintf("Expected 'function', 'local function', 'const function', 'declare function' or a function type declaration after attribute, but got %s instead", currLex.String()))
}

// parseExportValue parses `export local ...`, `export function ...` and `export const ...`
func (p *Parser) parseExportValue(start lex.Location, keywordPosition lex.Position, attributes Attrs) AstStat {
	if len(p.functionStack) != 1 || p.recursionCounter != 1 {
		p.report(start, "'export' may only be applied to top-level statements")
	}

	if p.hasModuleReturn {
		p.report(start, "Exporting values is not compatible with top-level return (export/return conflict)")
	}

	checkDuplicateExport := func(name string, location lex.Location) bool {
		if _, ok := p.declaredExportBindings[name]; ok {
			return false
		}

		p.declaredExportBindings[name] = location

		return true
	}
	exportLocalStat := func(stat AstStat, keywordLocation lex.Location) AstStat {
		localStat, ok := stat.(*AstStatLocal)
		if !ok {
			panic("Expected export local/const to parse as AstStatLocal")
		}

		localStat.IsExported = true
		localStat.KeywordLocation = &keywordLocation

		for i := range localStat.Vars {
			local := &localStat.Vars[i]
			if !checkDuplicateExport(local.Name, local.GetLocation()) {
				p.report(local.GetLocation(), fmt.Sprintf("Duplicate exported identifier '%s'", local.Name))
				continue
			}

			local.IsExported = true
		}

		return stat
	}

	if len(attributes) != 0 && p.token_type != lex.ReservedFunction {
		currLex := lex.Lexeme{
			Type: p.token_type,
			Codepoint: p.token_codepoint,
		}

		if p.token_string != nil {
			currLex.Data = []byte(*p.token_string)
		}

		p.report(p.token_location, fmt.Sprintf("Expected 'function' after export declaration with attribute, but got %s instead", currLex.String()))
	}

	switch {
	case p.token_type == lex.ReservedLocal:
		localKeywordLocation := p.token_location

		if p.next_type == lex.ReservedFunction {
			p.report(start, "'export' must be followed by an identifier or 'function'; try removing 'local'")
			// still parse the function for error recovery
			return p.parseLocal(start, localKeywordLocation.Begin, nil, true)
		}

		return exportLocalStat(p.parseLocal(start, keywordPosition, nil, false), localKeywordLocation)
	case p.token_type == lex.ReservedFunction:
		funcStat := p.parseLocal(start, keywordPosition, attributes, true)
		localFunc, ok := funcStat.(*AstStatLocalFunction)

		if !ok {
			// parseLocal returned a parse error
			return funcStat
		}

		if !checkDuplicateExport(localFunc.Name.Name, localFunc.Name.GetLocation()) {
			p.report(localFunc.Name.GetLocation(), fmt.Sprintf("Duplicate exported identifier '%s'", localFunc.Name.Name))
		}

		localFunc.Name.IsExported = true
		localFunc.Name.IsConst = true

		return localFunc
	case p.token_type == lex.Name && p.token_string != nil && *p.token_string == "const":
		constKeywordLocation := p.token_location

		p.nextLexeme() // consume 'const'

		if p.token_type == lex.ReservedFunction {
			p.report(start, "'export' must be followed by an identifier or 'function'")
			// still parse the function for error recovery
			return p.parseLocal(start, constKeywordLocation.Begin, nil, true)
		}

		return exportLocalStat(p.parseLocal(start, constKeywordLocation.Begin, nil, true), constKeywordLocation)
	}

	return p.reportStatError(start, nil, nil, "'export' must be followed by an identifier or 'function'")
}

// parseLocal handles `local function Name funcbody | local namelist [`=' explist] | const namelist `=' explist
func (p *Parser) parseLocal(start lex.Location, keywordPosition lex.Position, attributes Attrs, isConst bool) AstStat {
	if len(attributes) > 0 {
		start = attributes[0].Location
	}

	localKeywordPosition := keywordPosition

	if !isConst {
		p.nextLexeme() // consume 'local'
	}

	if p.token_type == lex.ReservedFunction {
		matchFunction := p.get_lexeme()
		functionKeywordPosition := matchFunction.Location.Begin

		p.nextLexeme()

		// Adjust start position
		if len(attributes) > 0 {
			matchFunction.Location.Begin = start.Begin
		}

		ctx := "variable name"
		name := p.parseName(&ctx)
		p.matchRecovery[lex.ReservedEnd]++
		debugname := name.Name.Value
		body, funLocal := p.parseFunctionBody(false, matchFunction, &debugname, &debugname, attributes, isConst)
		p.matchRecovery[lex.ReservedEnd]--

		var varLocal AstLocal

		if funLocal != nil {
			varLocal = *funLocal
		}

		node := &AstStatLocalFunction{
			NodeLoc: &NodeLoc{
				lex.Location{
					Begin: start.Begin,
					End: body.GetLocation().End,
				},
			},
			Name: varLocal,
			Func: body,
			IsConst: isConst,
		}

		if p.storeCstData {
			p.cstNodes[cstKeyOf(node)] = CstStatLocalFunction{
				LocalKeywordPosition: localKeywordPosition,
				FunctionKeywordPosition: functionKeywordPosition,
			}
		}

		return node
	}

	if len(attributes) != 0 {
		currLex := lex.Lexeme{
			Type: p.token_type,
			Codepoint: p.token_codepoint,
		}

		if p.token_string != nil {
			currLex.Data = []byte(*p.token_string)
		}

		return p.reportStatError(p.snapshot(), nil, nil, fmt.Sprintf("Expected 'function' after local declaration with attribute, but got %s instead", currLex.String()))
	}

	p.matchRecovery['=']++

	var (
		names []Binding
		varsCommaPositions []lex.Position
	)

	if p.storeCstData {
		p.parseBindingList(&names, false, &varsCommaPositions, nil, nil, isConst)
	} else {
		p.parseBindingList(&names, false, nil, nil, nil, isConst)
	}

	p.matchRecovery['=']--

	var (
		values []AstExpr
		valuesCommaPositions []lex.Position
		equalsSignLocation *lex.Location
	)

	if p.token_type == '=' {
		loc := p.snapshot()
		equalsSignLocation = &loc

		p.nextLexeme()

		if p.storeCstData {
			p.parseExprList(&values, &valuesCommaPositions)
		} else {
			p.parseExprList(&values, nil)
		}
	}

	// Push all locals after parsing values (correct scoping)
	var vars []AstLocal

	for _, binding := range names {
		vars = append(vars, *p.pushLocal(binding))
	}

	end := p.prev_location.End

	if len(values) > 0 {
		end = values[len(values)-1].GetLocation().End
	}

	node := &AstStatLocal{
		NodeLoc: &NodeLoc{
			lex.Location{
				Begin: start.Begin,
				End: end,
			},
		},
		Vars: vars,
		Values: values,
		EqualsSignLocation: equalsSignLocation,
		IsConst: isConst,
	}

	if p.storeCstData {
		p.cstNodes[cstKeyOf(node)] = CstStatLocal{
			VarsAnnotationColonPositions: extractAnnotationColonPositions(names),
			VarsCommaPositions: varsCommaPositions,
			ValuesCommaPositions: valuesCommaPositions,
		}
	}

	// It is a syntax error when a const declaration *definitely* does
	// not have enough values, for example:
	//
	//  const foo
	//  const bar, baz = 42
	//
	// Both error as there's probably user error (`foo` and `baz` can
	// only ever be `nil`). We report an error but return the
	// declaration as-is, as it's still reasonable syntactically.
	if isConst && !isEnoughValues(values, len(vars)) {
		p.report(node.GetLocation(), "Missing initializer in const declaration")
	}

	return node
}

// parseReturn parses `return [explist]'
func (p *Parser) parseReturn() *AstStatReturn {
	start := p.snapshot()

	p.nextLexeme()

	var (
		list []AstExpr
		commaPositions []lex.Position
	)

	if !BlockFollow[p.token_type] && p.token_type != ';' {
		if p.storeCstData {
			p.parseExprList(&list, &commaPositions)
		} else {
			p.parseExprList(&list, nil)
		}
	}

	end := start.End

	if len(list) > 0 {
		end = list[len(list)-1].GetLocation().End
	}

	node := &AstStatReturn{
		NodeLoc: &NodeLoc{
			lex.Location{
				Begin: start.Begin,
				End: end,
			},
		},
		List: list,
	}

	if p.storeCstData {
		p.cstNodes[cstKeyOf(node)] = CstStatReturn{
			CommaPositions: commaPositions,
		}
	}

	if len(p.functionStack) == 1 {
		if len(p.declaredExportBindings) > 0 {
			p.report(node.GetLocation(), "Exporting values is not compatible with top-level return (export/return conflict)")
		}

		p.hasModuleReturn = true
	}

	return node
}

// parseTypeAlias parses `type Name [<...>] = Type' or `type function ...'
func (p *Parser) parseTypeAlias(start lex.Location, exported bool, typeKeywordPosition lex.Position) AstStatTypeAliasOrTypeFunction {
	if p.token_type == lex.ReservedFunction {
		return p.parseTypeFunction(start, exported, typeKeywordPosition)
	}

	ctx := "type name"
	nameOpt := p.parseNameOpt(&ctx)

	var name Binding

	if nameOpt != nil {
		name = *nameOpt
	} else {
		name = Binding{
			Name: lex.AstName{
				Value: nameError,
			},
			NodeLoc: &NodeLoc{p.snapshot()},
		}
	}

	var (
		genericsOpenPos lex.Position
		genericsCommaPos []lex.Position
		genericsClosePos lex.Position
		genericsOpenPosRef, genericsClosePosRef *lex.Position
	)

	if p.storeCstData {
		genericsOpenPosRef = &genericsOpenPos
		genericsClosePosRef = &genericsClosePos
	}

	generics, genericPacks := p.parseGenericTypeList(true, genericsOpenPosRef, &genericsCommaPos, genericsClosePosRef)
	ctx2 := "type alias"
	equalsPosition := p.token_location.Begin

	p.expectAndConsume('=', &ctx2)

	type_ := p.parseType(false)
	typeLoc := type_.GetLocation()
	node := &AstStatTypeAlias{
		NodeLoc: &NodeLoc{
			lex.Location{
				Begin: start.Begin,
				End: typeLoc.End,
			},
		},
		Name: name.Name.Value,
		NameLocation: name.Location,
		Generics: generics,
		GenericPacks: genericPacks,
		Type: type_,
		Exported: exported,
	}

	if p.storeCstData {
		p.cstNodes[cstKeyOf(node)] = CstStatTypeAlias{
			TypeKeywordPosition: typeKeywordPosition,
			GenericsOpenPosition: genericsOpenPosRef,
			GenericsCommaPositions: genericsCommaPos,
			GenericsClosePosition: genericsClosePosRef,
			EqualsPosition: equalsPosition,
		}
	}

	return node
}

// parseTypeFunction parses `type function Name funcbody end'
func (p *Parser) parseTypeFunction(start lex.Location, exported bool, typeKeywordPosition lex.Position) *AstStatTypeFunction {
	matchFn := p.get_lexeme()

	p.nextLexeme()

	errorsAtStart := len(p.parseErrors)
	ctx := "type function name"
	fnNameOpt := p.parseNameOpt(&ctx)

	var fnName Binding

	if fnNameOpt != nil {
		fnName = *fnNameOpt
	} else {
		fnName = Binding{
			Name: lex.AstName{
				Value: nameError,
			},
			NodeLoc: &NodeLoc{p.snapshot()},
		}
	}

	p.matchRecovery[lex.ReservedEnd]++
	oldTypeFunctionDepth := p.typeFunctionDepth
	p.typeFunctionDepth = len(p.functionStack)
	fnNameStr := fnName.Name.Value
	body, _ := p.parseFunctionBody(false, matchFn, &fnNameStr, nil, Attrs{}, false)
	p.typeFunctionDepth = oldTypeFunctionDepth
	p.matchRecovery[lex.ReservedEnd]--
	hasErrors := len(p.parseErrors) > errorsAtStart
	node := &AstStatTypeFunction{
		NodeLoc: &NodeLoc{
			lex.Location{
				Begin: start.Begin,
				End: body.GetLocation().End,
			},
		},
		Name: fnName.Name.Value,
		NameLocation: fnName.Location,
		Body: body,
		Exported: exported,
		HasErrors: hasErrors,
	}

	if p.storeCstData {
		p.cstNodes[cstKeyOf(node)] = CstStatTypeFunction{
			TypeKeywordPosition: typeKeywordPosition,
			FunctionKeywordPosition: matchFn.Location.Begin,
		}
	}

	return node
}

// explist ::= {exp `,'} exp
func (p *Parser) parseExprList(result *[]AstExpr, commaPositions *[]lex.Position) {
	*result = append(*result, p.parseExpr(0))

	for p.token_type == ',' {
		if commaPositions != nil {
			*commaPositions = append(*commaPositions, p.token_location.Begin)
		}

		p.nextLexeme()

		if p.token_type == ')' {
			p.report(p.snapshot(), "Expected expression after ',' but got ')' instead")
			break
		}

		*result = append(*result, p.parseExpr(0))
	}
}

// parseAssignment handles varlist `=' explist
func (p *Parser) parseAssignment(initial AstExpr) *AstStatAssign {
	if !ExprLValues(initial) {
		initial = p.reportLValueError(initial)
	}

	vars := []AstExpr{initial}

	var varsCommaPositions []lex.Position

	for p.token_type == ',' {
		if p.storeCstData {
			varsCommaPositions = append(varsCommaPositions, p.token_location.Begin)
		}

		p.nextLexeme()

		expr := p.parsePrimaryExpr(true)
		if !ExprLValues(expr) {
			expr = p.reportLValueError(expr)
		}

		vars = append(vars, expr)
	}

	equalsPosition := p.token_location.Begin

	p.expectAndConsume('=', new("assignment"))

	var (
		values []AstExpr
		valuesCommaPositions []lex.Position
	)

	if p.storeCstData {
		p.parseExprList(&values, &valuesCommaPositions)
	} else {
		p.parseExprList(&values, nil)
	}

	endLoc := initial.GetLocation()

	if len(values) > 0 {
		endLoc = values[len(values)-1].GetLocation()
	}

	node := &AstStatAssign{
		NodeLoc: &NodeLoc{
			lex.Location{
				Begin: initial.GetLocation().Begin,
				End: endLoc.End,
			},
		},
		Vars: vars,
		Values: values,
	}

	if p.storeCstData {
		p.cstNodes[cstKeyOf(node)] = CstStatAssign{
			VarsCommaPositions: varsCommaPositions,
			EqualsPosition: equalsPosition,
			ValuesCommaPositions: valuesCommaPositions,
		}
	}

	return node
}

// parseCompoundAssignment handles compound assignment operators
func (p *Parser) parseCompoundAssignment(initial AstExpr, op BinaryOp) *AstStatCompoundAssign {
	if !ExprLValues(initial) {
		initial = p.reportLValueError(initial)
	}

	opPosition := p.token_location.Begin

	p.nextLexeme()

	value := p.parseExpr(0)
	node := &AstStatCompoundAssign{
		NodeLoc: &NodeLoc{
			lex.Location{
				Begin: initial.GetLocation().Begin,
				End: value.GetLocation().End,
			},
		},
		Op: op,
		Var: initial,
		Value: value,
	}

	if p.storeCstData {
		p.cstNodes[cstKeyOf(node)] = CstStatCompoundAssign{
			OpPosition: opPosition,
		}
	}

	return node
}

// parseFunctionBody parses funcbody ::= `(' [parlist] `)' [`:' ReturnType] block end
func (p *Parser) parseFunctionBody(hasself bool, matchFunction lex.Lexeme, debugname, localName *string, attributes Attrs, isConst bool) (AstExprFunction, *AstLocal) {
	start := matchFunction.Location

	if len(attributes) > 0 {
		start = attributes[0].Location
	}

	var cstExprFunc *CstExprFunction

	if p.storeCstData {
		cstExprFunc = &CstExprFunction{
			FunctionKeywordPosition: matchFunction.Location.Begin,
		}
	}

	var (
		// Parse generic type list
		openGenPos lex.Position
		closeGenPos lex.Position
		genCommaPos []lex.Position
		openGenPosRef *lex.Position
		closeGenPosRef *lex.Position
	)

	if cstExprFunc != nil {
		openGenPosRef = &openGenPos
		closeGenPosRef = &closeGenPos
	}

	generics, genericPacks := p.parseGenericTypeList(false, openGenPosRef, &genCommaPos, closeGenPosRef)

	if cstExprFunc != nil {
		if openGenPosRef != nil {
			cstExprFunc.OpenGenericsPosition = openGenPosRef
		}

		if closeGenPosRef != nil {
			cstExprFunc.CloseGenericsPosition = closeGenPosRef
		}

		cstExprFunc.GenericsCommaPositions = genCommaPos
	}

	parenBegin := p.token_location.Begin
	parenType := p.token_type

	p.expectAndConsume('(', new("function"))

	p.matchRecovery[')']++

	var (
		args []Binding
		vararg bool
		varargLocation *lex.Location
		varargAnnotation AstTypePack
	)

	if p.token_type != ')' {
		var commaPositions *[]lex.Position

		if cstExprFunc != nil {
			commaPositions = &cstExprFunc.ArgsCommaPositions
		}

		var (
			vaAnnotPosSlice []*lex.Position
			vaAnnotPosSliceRef *[]*lex.Position
		)

		if cstExprFunc != nil {
			vaAnnotPosSlice = []*lex.Position{nil}
			vaAnnotPosSliceRef = &vaAnnotPosSlice
		}

		vararg, varargLocation, varargAnnotation = p.parseBindingList(&args, true, commaPositions, nil, vaAnnotPosSliceRef, false)

		if cstExprFunc != nil && len(vaAnnotPosSlice) > 0 {
			cstExprFunc.VarargAnnotationColonPosition = vaAnnotPosSlice[0]
		}
	}

	var argLocation *lex.Location

	if parenType == '(' && p.token_type == ')' {
		loc := lex.Location{
			Begin: parenBegin,
			End: p.token_location.End,
		}
		argLocation = &loc
	}

	searchTrue := true

	p.expectMatchAndConsume(')', parenType, parenBegin, &searchTrue)

	p.matchRecovery[')']--

	var (
		// Return type
		retSpecPos lex.Position
		retSpecPosRef *lex.Position
	)

	if cstExprFunc != nil {
		retSpecPosRef = &retSpecPos
	}

	typelist := p.parseOptionalReturnType(retSpecPosRef)

	if cstExprFunc != nil {
		cstExprFunc.ReturnSpecifierPosition = retSpecPosRef
	}

	// Push the named function local (localName != nil means local function)
	var funLocal *AstLocal

	if localName != nil {
		funLocal = p.pushLocal(Binding{
			NodeLoc: &NodeLoc{start},
			Name: lex.AstName{
				Value: *localName,
			},
			IsConst: isConst,
		})
	}

	localsBegin := len(p.localStack)
	p.functionStack = append(p.functionStack, FunctionState{
		Vararg: vararg,
		LoopDepth: 0,
	})
	selfLocal, vars := p.prepareFunctionArguments(start, hasself, args)
	body := p.parseBlock()
	p.functionStack = p.functionStack[:len(p.functionStack)-1]

	p.restoreLocals(localsBegin)

	hasEnd := p.expectMatchEndAndConsume(lex.ReservedEnd, matchFunction.Type, matchFunction.Location.Begin)
	body.HasEnd = hasEnd

	// Convert []*AstLocal to []AstLocal
	argLocals := make([]AstLocal, len(vars))

	for i, v := range vars {
		if v != nil {
			argLocals[i] = *v
		}
	}

	var varargAnn *AstTypePack

	if varargAnnotation != nil {
		varargAnn = &varargAnnotation
	}

	var varargLoc lex.Location

	if varargLocation != nil {
		varargLoc = *varargLocation
	}

	node := AstExprFunction{
		NodeLoc: &NodeLoc{
			lex.Location{
				Begin: start.Begin,
				End: p.prev_location.End,
			},
		},
		Attributes: []AstAttr(attributes),
		Generics: generics,
		GenericPacks: genericPacks,
		Self: selfLocal,
		Args: argLocals,
		Vararg: vararg,
		VarargLocation: varargLoc,
		Body: *body,
		FunctionDepth: len(p.functionStack),
		ReturnAnnotation: typelist,
		VarargAnnotation: varargAnn,
		ArgLocation: argLocation,
	}

	if debugname != nil {
		node.Debugname = *debugname
	}

	if p.storeCstData && cstExprFunc != nil {
		cstExprFunc.ArgsAnnotationColonPositions = extractAnnotationColonPositions(args)
		p.cstNodes[cstKeyOf(node)] = *cstExprFunc
	}

	return node, funLocal
}
