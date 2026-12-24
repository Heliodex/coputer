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

func IndentSize(indent int) string {
	return strings.Repeat("\t", indent)
}

func (n AstStatAssign) String() string {
	return n.describe(describeNodes("Vars", n.Vars...), describeNodes("Values", n.Values...))
}

func (n AstStatAssign) Source(indent int) string {
	return IndentSize(indent) + sourceList(n.Vars, indent) + " = " + sourceList(n.Values, indent)
}

// UnmarshalJSON decodes a block, giving it somewhere to put its comments.
func (n *AstStatBlock) UnmarshalJSON(data []byte) error {
	type plain AstStatBlock

	n.comments = &[]*Comment{}

	return json.Unmarshal(data, (*plain)(n))
}

func (n AstStatBlock) String() string {
	var b strings.Builder

	for _, node := range n.Body {
		b.WriteString(indentStart(node.String()))
		b.WriteString("\n\n")
	}

	return n.describe(describeField("HasEnd", n.HasEnd), "\nBody:\n", b.String())
}

// Source renders the statements of a block, without the do and end around one that is a statement itself.
func (n AstStatBlock) Source(indent int) string {
	comments := *n.comments
	lines := make([]string, 0, len(n.Body)+len(comments))

	for i, stat := range n.Body {
		end := stat.GetLocation().End

		for len(comments) > 0 && !comments[0].Location.Begin.After(end) {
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

func (n AstStatBreak) String() string {
	return n.describe()
}

func (n AstStatBreak) Source(indent int) string {
	return IndentSize(indent) + "break"
}

func (n AstStatCompoundAssign) String() string {
	return n.describe(describeField("Op", n.Op), describeNodes("Var", n.Var), describeNodes("Value", n.Value))
}

func (n AstStatCompoundAssign) Source(indent int) string {
	return fmt.Sprintf("%s%s %s= %s", IndentSize(indent), n.Var.Source(indent), BinopToSource(n.Op), n.Value.Source(indent))
}

func (n AstStatContinue) String() string {
	return n.describe()
}

func (n AstStatContinue) Source(indent int) string {
	return IndentSize(indent) + "continue"
}

func (n AstStatDeclareClass) String() string {
	var superName, indexer string

	if n.SuperName != nil {
		superName = describeField("SuperName", *n.SuperName)
	}

	if n.Indexer != nil {
		indexer = "\n" + indentStart(n.Indexer.String())
	}

	return n.describe(describeField("Name", n.Name), superName, describeNodes("Props", n.Props...), "\nIndexer:", indexer)
}

func (n AstStatDeclareClass) Source(indent int) string {
	var b strings.Builder

	b.WriteString("declare class ")
	b.WriteString(n.Name)

	if n.SuperName != nil {
		b.WriteString(" extends ")
		b.WriteString(*n.SuperName)
	}

	b.WriteByte('\n')

	for _, prop := range n.Props {
		b.WriteString(prop.Source(indent + 1))
		b.WriteByte('\n')
	}

	b.WriteString("end")

	return b.String()
}

func (d AstDeclaredClassProp) String() string {
	return d.ASTNode.String() + describeField("Name", d.Name) + describeField("NameLocation", d.NameLocation) + describeField("Location", d.Location) + describeNodes("LuauType", d.LuauType)
}

func (d AstDeclaredClassProp) Source(indent int) string {
	// TODO: we have no way of knowing whether the method has a self parameter {;-;}
	return IndentSize(indent) + d.Name + ": " + d.LuauType.Source(indent)
}

func (n AstStatExpr) String() string {
	return n.describe(describeNodes("Expr", n.Expr))
}

func (n AstStatExpr) Source(indent int) string {
	return IndentSize(indent) + n.Expr.Source(indent)
}

func (n AstStatFor) String() string {
	return n.describe(
		describeNodes("Var", n.Var),
		describeNodes("From", n.From),
		describeNodes("To", n.To),
		describeOptional("Step", n.Step),
		describeNodes("Body", n.Body),
		describeField("HasDo", n.HasDo),
	)
}

func (n AstStatFor) Source(indent int) string {
	var step string

	if n.Step.Node != nil {
		step = ", " + n.Step.Source(indent)
	}

	return fmt.Sprintf("%sfor %s = %s, %s%s do\n%s\n%[1]send", IndentSize(indent), n.Var.Source(indent), n.From.Source(indent), n.To.Source(indent), step, n.Body.Source(indent+1))
}

func (n AstStatForIn) String() string {
	return n.describe(
		describeNodes("Vars", n.Vars...),
		describeNodes("Values", n.Values...),
		describeNodes("Body", n.Body),
		describeField("HasIn", n.HasIn),
		describeField("HasDo", n.HasDo),
	)
}

func (n AstStatForIn) Source(indent int) string {
	return fmt.Sprintf("%sfor %s in %s do\n%s\n%[1]send", IndentSize(indent), sourceList(n.Vars, indent), sourceList(n.Values, indent), n.Body.Source(indent+1))
}

func (n AstStatFunction) String() string {
	return n.describe(describeNodes("Name", n.Name), describeNodes("Func", n.Func))
}

func (n AstStatFunction) Source(indent int) string {
	return n.Func.sourceStat("function ", n.Name.Source(indent), indent)
}

func (n AstStatIf) String() string {
	return n.describe(
		describeNodes("Condition", n.Condition),
		describeNodes("ThenBody", n.ThenBody),
		describeOptional("ElseBody", n.ElseBody),
		describeField("HasThen", n.HasThen),
	)
}

func (n AstStatIf) Source(indent int) string {
	start := fmt.Sprintf("%sif %s then\n%s\n%[1]s", IndentSize(indent), sourceCondition(n.ConditionLocal, n.Condition, indent), n.ThenBody.Source(indent+1))

	if n.ElseBody.Node == nil {
		return start + "end"
	}

	elseIf := n.ElseBody

	// the only statement of an else can become an elseif, as long as the block has no comments to go with it
	if block, ok := elseIf.Node.(AstStatBlock); ok && len(block.Body) == 1 && len(*block.comments) == 0 {
		elseIf = block.Body[0]
	}

	if _, ok := elseIf.Node.(AstStatIf); ok {
		return start + "else" + elseIf.Source(indent)[indent:]
	}

	return start + "else\n" + n.ElseBody.Source(indent+1) + "\n" + IndentSize(indent) + "end"
}

func (n AstStatLocal) String() string {
	return n.describe(describeNodes("Vars", n.Vars...), describeNodes("Values", n.Values...))
}

func (n AstStatLocal) Source(indent int) string {
	start := IndentSize(indent) + n.Vars[0].keyword() + sourceList(n.Vars, indent)

	if len(n.Values) == 0 {
		return start
	}

	return start + " = " + sourceList(n.Values, indent)
}

func (n AstStatLocalFunction) String() string {
	return n.describe(describeNodes("Name", n.Name), describeNodes("Func", n.Func))
}

func (n AstStatLocalFunction) Source(indent int) string {
	return n.Func.sourceStat(n.Name.keyword()+"function ", n.Name.Name, indent)
}

func (n AstStatRepeat) String() string {
	return n.describe(describeNodes("Condition", n.Condition), describeNodes("Body", n.Body))
}

func (n AstStatRepeat) Source(indent int) string {
	return fmt.Sprintf("%srepeat\n%s\n%[1]suntil %[3]s", IndentSize(indent), n.Body.Source(indent+1), n.Condition.Source(indent))
}

func (n AstStatReturn) String() string {
	return n.describe(describeNodes("List", n.List...))
}

func (n AstStatReturn) Source(indent int) string {
	if len(n.List) == 0 {
		return IndentSize(indent) + "return"
	}

	return IndentSize(indent) + "return " + sourceList(n.List, indent)
}

func (n AstStatTypeAlias) String() string {
	return n.describe(
		describeField("Name", n.Name),
		describeNodes("Generics", n.Generics...),
		describeNodes("GenericPacks", n.GenericPacks...),
		describeNodes("Value", n.Value),
		describeField("Exported", n.Exported),
	)
}

func (n AstStatTypeAlias) Source(indent int) string {
	keyword := "type "

	if n.Exported {
		keyword = "export type "
	}

	return IndentSize(indent) + keyword + n.Name + sourceGenerics(n.Generics, n.GenericPacks) + " = " + n.Value.Source(indent)
}

func (n AstStatWhile) String() string {
	return n.describe(describeNodes("Condition", n.Condition), describeNodes("Body", n.Body), describeField("HasDo", n.HasDo))
}

func (n AstStatWhile) Source(indent int) string {
	return fmt.Sprintf("%swhile %s do\n%s\n%[1]send", IndentSize(indent), n.Condition.Source(indent), n.Body.Source(indent+1))
}
