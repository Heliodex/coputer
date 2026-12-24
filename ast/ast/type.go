package ast

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/Heliodex/coputer/ast/lex"
)

type (
	GenericType struct {
		ASTNode

		Name string `json:"name"`
	}

	GenericTypePack struct {
		ASTNode

		Name string `json:"name"`
	}

	AstArgumentName struct {
		NodeLoc

		Name string `json:"name"`
	}

	AstTableIndexer struct {
		Location Location `json:"location"`
		IndexType Child `json:"indexType"`
		ResultType Child `json:"resultType"`
	}

	AstTableProp struct {
		NodeLoc

		Name string `json:"name"`
		PropType Child `json:"propType"`
	}

	AstTypeFunction struct {
		NodeLoc

		Attributes []AstAttr `json:"attributes"`
		Generics []GenericType `json:"generics"`
		GenericPacks []GenericTypePack `json:"genericPacks"`
		ArgTypes AstTypeList `json:"argTypes"`
		ArgNames []*AstArgumentName `json:"argNames"`
		ReturnTypes Child `json:"returnTypes"`
	}

	AstTypeGroup struct {
		NodeLoc

		Inner Child `json:"inner"`
	}

	AstTypeIntersection struct {
		NodeLoc

		Types []Child `json:"types"`
	}

	AstTypeList struct {
		ASTNode

		Types []Child `json:"types"`
		TailType Child `json:"tailType"`
	}

	AstTypeOptional struct {
		NodeLoc
	}

	AstTypePackExplicit struct {
		NodeLoc

		TypeList AstTypeList `json:"typeList"`
	}

	AstTypePackGeneric struct {
		NodeLoc

		GenericName string `json:"genericName"`
	}

	AstTypePackVariadic struct {
		NodeLoc

		VariadicType Child `json:"variadicType"`
	}

	AstTypeReference struct {
		NodeLoc

		Prefix string `json:"prefix"`
		Name string `json:"name"`
		NameLocation Location `json:"nameLocation"`
		Parameters []Child `json:"parameters"`
	}

	AstTypeSingletonBool struct {
		NodeLoc

		Value bool `json:"value"`
	}

	AstTypeSingletonString struct {
		NodeLoc

		Value String `json:"value"`
	}

	AstTypeTable struct {
		NodeLoc

		Props []AstTableProp `json:"props"`
		Indexer *AstTableIndexer `json:"indexer"`
	}

	// lol
	AstTypeTypeof struct {
		NodeLoc

		Expr Child `json:"expr"`
	}

	AstTypeUnion struct {
		NodeLoc

		Types []Child `json:"types"`
	}
)

func (g GenericType) String() string {
	return g.ASTNode.String() + describeField("Name", g.Name)
}

func (g GenericTypePack) String() string {
	return g.ASTNode.String() + describeField("Name", g.Name)
}

// sourceGenerics renders a list of generics in angle brackets, or nothing when there are none.
func sourceGenerics(generics []GenericType, packs []GenericTypePack) string {
	names := make([]string, 0, len(generics)+len(packs))

	for _, g := range generics {
		names = append(names, g.Name)
	}

	for _, p := range packs {
		names = append(names, p.Name+"...")
	}

	if len(names) == 0 {
		return ""
	}

	return "<" + strings.Join(names, ", ") + ">"
}

func (a AstArgumentName) String() string {
	return a.ASTNode.String() + describeField("Name", a.Name) + describeField("Location", a.Location)
}

func (n AstTableIndexer) String() string {
	return strings.TrimPrefix(describeField("Location", n.Location), "\n") + describeNodes("IndexType", n.IndexType) + describeNodes("ResultType", n.ResultType)
}

func (n AstTableIndexer) Source(indent int) string {
	return "[" + n.IndexType.Source(indent) + "]: " + n.ResultType.Source(indent)
}

var identifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func (n AstTableProp) String() string {
	return n.describe(describeField("Name", n.Name), describeNodes("PropType", n.PropType))
}

func (n AstTableProp) Source(indent int) string {
	if !identifier.MatchString(n.Name) || lex.IsReserved(n.Name) {
		return "[" + StringToSource(n.Name) + "]: " + n.PropType.Source(indent)
	}

	return n.Name + ": " + n.PropType.Source(indent)
}

func (n AstTypeFunction) String() string {
	var argNames strings.Builder

	for _, name := range n.ArgNames {
		argNames.WriteByte('\n')

		if name == nil {
			argNames.WriteString(indentStart("<nil>"))
			continue
		}

		argNames.WriteString(indentStart(name.String()))
	}

	return n.describe(
		describeNodes("Attributes", n.Attributes...),
		describeNodes("Generics", n.Generics...),
		describeNodes("GenericPacks", n.GenericPacks...),
		describeNodes("ArgTypes", n.ArgTypes),
		"\nArgNames:", argNames.String(),
		describeNodes("ReturnTypes", n.ReturnTypes),
	)
}

func (n AstTypeFunction) Source(indent int) string {
	args := n.ArgTypes.sources(indent)

	for i, name := range n.ArgNames {
		if name != nil {
			args[i] = name.Name + ": " + args[i]
		}
	}

	return fmt.Sprintf("%s(%s) -> %s", sourceGenerics(n.Generics, n.GenericPacks), strings.Join(args, ", "), n.ReturnTypes.Source(indent))
}

func (n AstTypeGroup) String() string {
	return n.describe(describeNodes("Inner", n.Inner))
}

func (n AstTypeGroup) Source(indent int) string {
	// now you can parse your way out of hell, only 40 000 ast nodes
	return "(" + n.Inner.Source(indent) + ")"
}

func (n AstTypeList) String() string {
	return n.ASTNode.String() + describeNodes("Types", n.Types...) + describeOptional("TailType", n.TailType)
}

// sources renders each type in a list, and the type pack at its end.
func (n AstTypeList) sources(indent int) []string {
	parts := make([]string, 0, len(n.Types)+1)

	for _, typ := range n.Types {
		parts = append(parts, typ.Source(indent))
	}

	if n.TailType.Node != nil {
		parts = append(parts, n.TailType.Source(indent))
	}

	return parts
}

func (n AstTypeIntersection) String() string {
	return n.describe(describeNodes("Types", n.Types...))
}

func (n AstTypeIntersection) Source(indent int) string {
	parts := make([]string, len(n.Types))

	for i, typ := range n.Types {
		parts[i] = typ.Source(indent)
	}

	return strings.Join(parts, " & ")
}

func (n AstTypeOptional) String() string {
	return n.describe()
}

func (n AstTypeOptional) Source(int) string {
	return "?"
}

func (n AstTypePackExplicit) String() string {
	return n.describe(describeNodes("TypeList", n.TypeList))
}

func (n AstTypePackExplicit) Source(indent int) string {
	list := strings.Join(n.TypeList.sources(indent), ", ")

	if len(n.TypeList.Types) == 1 {
		return list
	}

	return "(" + list + ")"
}

func (n AstTypePackGeneric) String() string {
	return n.describe(describeField("GenericName", n.GenericName))
}

func (n AstTypePackGeneric) Source(int) string {
	return n.GenericName + "..."
}

func (n AstTypePackVariadic) String() string {
	return n.describe(describeField("VariadicType", n.VariadicType))
}

func (n AstTypePackVariadic) Source(indent int) string {
	return "..." + n.VariadicType.Source(indent)
}

func (n AstTypeReference) String() string {
	return n.describe(describeField("Name", n.Name), describeField("NameLocation", n.NameLocation), describeNodes("Parameters", n.Parameters...))
}

func (n AstTypeReference) Source(indent int) string {
	name := n.Name

	if n.Prefix != "" {
		name = n.Prefix + "." + name
	}

	if len(n.Parameters) == 0 {
		return name
	}

	return name + "<" + sourceList(n.Parameters, indent) + ">"
}

func (n AstTypeSingletonBool) String() string {
	return n.describe(describeField("Value", n.Value))
}

func (n AstTypeSingletonBool) Source(int) string {
	return fmt.Sprint(n.Value)
}

func (n AstTypeSingletonString) String() string {
	return n.describe(describeField("Value", n.Value))
}

func (n AstTypeSingletonString) Source(int) string {
	return StringToSource(string(n.Value))
}

func (n AstTypeTable) String() string {
	var indexer string

	if n.Indexer != nil {
		indexer = "\n" + indentStart(n.Indexer.String())
	}

	return n.describe(describeNodes("Props", n.Props...), "\nIndexer:", indexer)
}

func (n AstTypeTable) Source(indent int) string {
	parts := make([]string, 0, len(n.Props)+1)

	if n.Indexer != nil {
		// { number } etc, these don't work with additional object/hash fields or whatever
		if ref, ok := n.Indexer.IndexType.Node.(AstTypeReference); ok && ref.Prefix == "" && ref.Name == "number" && len(n.Props) == 0 { // it doesn't matter if the type is *actually* number. Fun experiment: do `type number = string` in your Luau script and see how much you can upset the typechecker!
			return "{ " + n.Indexer.ResultType.Source(indent) + " }"
		}

		parts = append(parts, n.Indexer.Source(indent))
	}

	for _, prop := range n.Props {
		parts = append(parts, prop.Source(indent))
	}

	if len(parts) == 0 {
		return "{}"
	}

	return "{ " + strings.Join(parts, ", ") + " }"
}

func (n AstTypeTypeof) String() string {
	return n.describe(describeNodes("Expr", n.Expr))
}

func (n AstTypeTypeof) Source(indent int) string {
	return "typeof(" + n.Expr.Source(indent) + ")"
}

func (n AstTypeUnion) String() string {
	return n.describe(describeNodes("Types", n.Types...))
}

func (n AstTypeUnion) Source(indent int) string {
	var (
		seenOptional bool
		types []Child
	)

	for _, typ := range n.Types {
		if _, ok := typ.Node.(AstTypeOptional); ok {
			seenOptional = true
			continue
		}

		types = append(types, typ)
	}

	parts := make([]string, len(types))

	for i, typ := range types {
		parts[i] = typ.Source(indent)
	}

	joined := strings.Join(parts, " | ")

	switch {
	case !seenOptional:
		return joined
	case len(types) == 1:
		return joined + "?"
	}

	return "(" + joined + ")?"
}
