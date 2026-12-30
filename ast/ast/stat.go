package ast

import (
	"encoding/json"
	"fmt"
	"strings"
)

type (
	AstStatAssign struct {
		NodeLoc

		Vars []Child `json:"vars"`
		Values []Child `json:"values"`
	}

	AstStatBlock struct {
		NodeLoc

		HasEnd bool `json:"hasEnd"`
		Body []Child `json:"body"`
		comments *[]*Comment // not in json, shared by every copy of the block
	}

	AstStatBreak struct {
		NodeLoc
	}

	AstStatCompoundAssign struct {
		NodeLoc

		Op string `json:"op"`
		Var Child `json:"var"`
		Value Child `json:"value"`
	}

	AstStatContinue struct {
		NodeLoc
	}

	AstStatDeclareClass struct {
		NodeLoc

		Name string `json:"name"`
		SuperName *string `json:"superName"`
		Props []AstDeclaredClassProp `json:"props"`
		Indexer *AstTableIndexer `json:"indexer"`
	}

	AstDeclaredClassProp struct {
		NodeLoc

		Name string `json:"name"`
		NameLocation Location `json:"nameLocation"`
		LuauType Child `json:"luauType"`
	}

	AstStatExpr struct {
		NodeLoc

		Expr Child `json:"expr"`
	}

	AstStatFor struct {
		NodeLoc

		Var AstLocal `json:"var"`
		From Child `json:"from"`
		To Child `json:"to"`
		Step Child `json:"step"`
		Body AstStatBlock `json:"body"`
		HasDo bool `json:"hasDo"`
	}

	AstStatForIn struct {
		NodeLoc

		Vars []AstLocal `json:"vars"`
		Values []Child `json:"values"`
		Body AstStatBlock `json:"body"`
		HasIn bool `json:"hasIn"`
		HasDo bool `json:"hasDo"`
	}

	AstStatFunction struct {
		NodeLoc

		Name Child `json:"name"`
		Func AstExprFunction `json:"func"`
	}

	AstStatIf struct {
		NodeLoc

		Condition Child `json:"condition"`
		ThenBody AstStatBlock `json:"thenbody"`
		ElseBody Child `json:"elsebody"` // StatBlock | StatIf
		HasThen bool `json:"hasThen"`
		ConditionLocal *AstLocal `json:"conditionLocal"`
	}

	AstStatLocal struct {
		NodeLoc

		Vars []AstLocal `json:"vars"`
		Values []Child `json:"values"`
	}

	AstStatLocalFunction struct {
		NodeLoc

		Name AstLocal `json:"name"`
		Func AstExprFunction `json:"func"`
	}

	AstStatRepeat struct {
		NodeLoc

		Condition Child `json:"condition"`
		Body AstStatBlock `json:"body"`
	}

	AstStatReturn struct {
		NodeLoc

		List []Child `json:"list"`
	}

	AstStatTypeAlias struct {
		NodeLoc

		Name string `json:"name"`
		Generics []GenericType `json:"generics"`
		GenericPacks []GenericTypePack `json:"genericPacks"` // genericPacks always come after the generics
		Value Child `json:"value"`
		Exported bool `json:"exported"`
	}

	AstStatWhile struct {
		NodeLoc

		Condition Child `json:"condition"`
		Body AstStatBlock `json:"body"`
		HasDo bool `json:"hasDo"`
	}
)

func (a AstStatAssign) String() string {
	return a.describe(describeNodes("Vars", a.Vars...), describeNodes("Values", a.Values...))
}

// UnmarshalJSON decodes a block, giving it somewhere to put its comments.
func (b *AstStatBlock) UnmarshalJSON(data []byte) error {
	type plain AstStatBlock

	b.comments = {}

	return json.Unmarshal(data, (*plain)(b))
}

func (b AstStatBreak) String() string {
	return b.describe()
}

func (a AstStatCompoundAssign) String() string {
	return a.describe(describeField("Op", a.Op), describeNodes("Var", a.Var), describeNodes("Value", a.Value))
}

func (c AstStatContinue) String() string {
	return c.describe()
}

func (e AstStatExpr) String() string {
	return e.describe(describeNodes("Expr", e.Expr))
}

func (f AstStatFor) String() string {
	return f.describe(describeNodes("Var", f.Var), describeNodes("From", f.From), describeNodes("To", f.To), describeOptional("Step", f.Step), describeNodes("Body", f.Body), describeField("HasDo", f.HasDo))
}

func (i AstStatForIn) String() string {
	return i.describe(describeNodes("Vars", i.Vars...), describeNodes("Values", i.Values...), describeNodes("Body", i.Body), describeField("HasIn", i.HasIn), describeField("HasDo", i.HasDo))
}

func (f AstStatFunction) String() string {
	return f.describe(describeNodes("Name", f.Name), describeNodes("Func", f.Func))
}

func (i AstStatIf) String() string {
	return i.describe(describeNodes("Condition", i.Condition), describeNodes("ThenBody", i.ThenBody), describeOptional("ElseBody", i.ElseBody), describeField("HasThen", i.HasThen))
}

func (l AstStatLocal) String() string {
	return l.describe(describeNodes("Vars", l.Vars...), describeNodes("Values", l.Values...))
}

func (f AstStatLocalFunction) Source(indent int) string {
	return f.Func.sourceStat(f.Name.keyword()+"function ", f.Name.Name, indent)
}

func (f AstStatLocalFunction) String() string {
	return f.describe(describeNodes("Name", f.Name), describeNodes("Func", f.Func))
}

func (r AstStatRepeat) String() string {
	return r.describe(describeNodes("Condition", r.Condition), describeNodes("Body", r.Body))
}

func (r AstStatReturn) String() string {
	return r.describe(describeNodes("List", r.List...))
}

func (a AstStatTypeAlias) String() string {
	return a.describe(describeField("Name", a.Name), describeNodes("Generics", a.Generics...), describeNodes("GenericPacks", a.GenericPacks...), describeNodes("Value", a.Value), describeField("Exported", a.Exported))
}

func (w AstStatWhile) String() string {
	return w.describe(describeNodes("Condition", w.Condition), describeNodes("Body", w.Body), describeField("HasDo", w.HasDo))
}

func (n AstStatBlock) String() string {
	var b strings.Builder

	for _, node := range n.Body {
		b.WriteString(indentStart(node.String()))
		b.WriteString("\n\n")
	}

	return n.describe(describeField("HasEnd", n.HasEnd), "\nBody:\n", b.String())
}

func (c AstStatDeclareClass) String() string {
	var superName, indexer string

	if c.SuperName != nil {
		superName = describeField("SuperName", *c.SuperName)
	}

	if c.Indexer != nil {
		indexer = "\n" + indentStart(c.Indexer.String())
	}

	return c.describe(describeField("Name", c.Name), superName, describeNodes("Props", c.Props...), "\nIndexer:", indexer)
}

func (p AstDeclaredClassProp) String() string {
	return p.ASTNode.String() + describeField("Name", p.Name) + describeField("NameLocation", p.NameLocation) + describeField("Location", p.Location) + describeNodes("LuauType", p.LuauType)
}

func IndentSize(indent int) string {
	return strings.Repeat("\t", indent)
}

func (a AstStatAssign) Source(indent int) string {
	return IndentSize(indent) + sourceList(a.Vars, indent) + " = " + sourceList(a.Values, indent)
}

func (AstStatBreak) Source(indent int) string {
	return IndentSize(indent) + "break"
}

func (AstStatContinue) Source(indent int) string {
	return IndentSize(indent) + "continue"
}

func (l AstStatLocal) Source(indent int) string {
	start := IndentSize(indent) + l.Vars[0].keyword() + sourceList(l.Vars, indent)

	if len(l.Values) == 0 {
		return start
	}

	return start + " = " + sourceList(l.Values, indent)
}

func (r AstStatReturn) Source(indent int) string {
	if len(r.List) == 0 {
		return IndentSize(indent) + "return"
	}

	return IndentSize(indent) + "return " + sourceList(r.List, indent)
}

// Source renders the statements of a block, without the do and end around one that is a statement itself.
func (b AstStatBlock) Source(indent int) string {
	comments := *b.comments
	lines := make([]string, 0, len(b.Body)+len(comments))

	for i, stat := range b.Body {
		for end := stat.GetLocation().End; len(comments) > 0 && !comments[0].Location.Begin.After(end); {
			lines = append(lines, IndentSize(indent)+comments[0].source)
			comments = comments[1:]
		}

		if block, ok := stat.Node.(AstStatBlock); ok {
			lines = append(lines, IndentSize(indent)+"do\n"+block.Source(indent+1)+"\n"+IndentSize(indent)+"end")
		} else {
			source := stat.Source(indent)
			// a statement starting with ( would be parsed as calling the end of the one before it
			if i > 0 && strings.HasPrefix(strings.TrimLeft(source, "\t"), "(") {
				lines = append(lines, IndentSize(indent)+";"+source[indent:])
			} else {
				lines = append(lines, source)
			}
		}
	}

	for _, c := range comments {
		lines = append(lines, IndentSize(indent)+c.source)
	}

	return strings.Join(lines, "\n")
}

func (a AstStatCompoundAssign) Source(indent int) string {
	return fmt.Sprintf("%s%s %s= %s", IndentSize(indent), a.Var.Source(indent), BinopToSource(a.Op), a.Value.Source(indent))
}

func (c AstStatDeclareClass) Source(indent int) string {
	var b strings.Builder

	b.WriteString("declare class ")
	b.WriteString(c.Name)

	if c.SuperName != nil {
		b.WriteString(" extends ")
		b.WriteString(*c.SuperName)
	}

	b.WriteByte('\n')

	for _, prop := range c.Props {
		b.WriteString(prop.Source(indent + 1))
		b.WriteByte('\n')
	}

	b.WriteString("end")

	return b.String()
}

func (p AstDeclaredClassProp) Source(indent int) string {
	// TODO: we have no way of knowing whether the method has a self parameter {;-;}
	return IndentSize(indent) + p.Name + ": " + p.LuauType.Source(indent)
}

func (e AstStatExpr) Source(indent int) string {
	return IndentSize(indent) + e.Expr.Source(indent)
}

func (f AstStatFor) Source(indent int) string {
	var step string

	if f.Step.Node != nil {
		step = ", " + f.Step.Source(indent)
	}

	return fmt.Sprintf("%sfor %s = %s, %s%s do\n%s\n%[1]send", IndentSize(indent), f.Var.Source(indent), f.From.Source(indent), f.To.Source(indent), step, f.Body.Source(indent+1))
}

func (i AstStatForIn) Source(indent int) string {
	return fmt.Sprintf("%sfor %s in %s do\n%s\n%[1]send", IndentSize(indent), sourceList(i.Vars, indent), sourceList(i.Values, indent), i.Body.Source(indent+1))
}

func (f AstStatFunction) Source(indent int) string {
	return f.Func.sourceStat("function ", f.Name.Source(indent), indent)
}

func (i AstStatIf) Source(indent int) string {
	start := fmt.Sprintf("%sif %s then\n%s\n%[1]s", IndentSize(indent), sourceCondition(i.ConditionLocal, i.Condition, indent), i.ThenBody.Source(indent+1))

	if i.ElseBody.Node == nil {
		return start + "end"
	}

	elseIf := i.ElseBody

	// the only statement of an else can become an elseif, as long as the block has no comments to go with it
	if block, ok := elseIf.Node.(AstStatBlock); ok && len(block.Body) == 1 && len(*block.comments) == 0 {
		elseIf = block.Body[0]
	}

	if _, ok := elseIf.Node.(AstStatIf); ok {
		return start + "else" + elseIf.Source(indent)[indent:]
	}

	return start + "else\n" + i.ElseBody.Source(indent+1) + "\n" + IndentSize(indent) + "end"
}

func (r AstStatRepeat) Source(indent int) string {
	return fmt.Sprintf("%srepeat\n%s\n%[1]suntil %[3]s", IndentSize(indent), r.Body.Source(indent+1), r.Condition.Source(indent))
}

func (a AstStatTypeAlias) Source(indent int) string {
	keyword := "type "

	if a.Exported {
		keyword = "export type "
	}

	return IndentSize(indent) + keyword + a.Name + sourceGenerics(a.Generics, a.GenericPacks) + " = " + a.Value.Source(indent)
}

func (w AstStatWhile) Source(indent int) string {
	return fmt.Sprintf("%swhile %s do\n%s\n%[1]send", IndentSize(indent), w.Condition.Source(indent), w.Body.Source(indent+1))
}
