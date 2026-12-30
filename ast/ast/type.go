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

var identifier = regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_]*$")

func (i AstTableIndexer) String() string {
	return strings.TrimPrefix(describeField("Location", i.Location), "\n") + describeNodes("IndexType", i.IndexType) + describeNodes("ResultType", i.ResultType)
}

func (p AstTableProp) String() string {
	return p.describe(describeField("Name", p.Name), describeNodes("PropType", p.PropType))
}

func (g AstTypeGroup) String() string {
	return g.describe(describeNodes("Inner", g.Inner))
}

func (i AstTypeIntersection) String() string {
	return i.describe(describeNodes("Types", i.Types...))
}

func (AstTypeOptional) Source(int) string {
	return "?"
}

func (o AstTypeOptional) String() string {
	return o.describe()
}

func (e AstTypePackExplicit) String() string {
	return e.describe(describeNodes("TypeList", e.TypeList))
}

func (g AstTypePackGeneric) Source(int) string {
	return g.GenericName + "..."
}

func (g AstTypePackGeneric) String() string {
	return g.describe(describeField("GenericName", g.GenericName))
}

func (v AstTypePackVariadic) String() string {
	return v.describe(describeField("VariadicType", v.VariadicType))
}

func (r AstTypeReference) Source(indent int) string {
	name := r.Name

	if r.Prefix != "" {
		name = r.Prefix + "." + name
	}

	if len(r.Parameters) == 0 {
		return name
	}

	return name + "<" + sourceList(r.Parameters, indent) + ">"
}

func (r AstTypeReference) String() string {
	return r.describe(describeField("Name", r.Name), describeField("NameLocation", r.NameLocation), describeNodes("Parameters", r.Parameters...))
}

func (b AstTypeSingletonBool) Source(int) string {
	return fmt.Sprint(b.Value)
}

func (b AstTypeSingletonBool) String() string {
	return b.describe(describeField("Value", b.Value))
}

func (s AstTypeSingletonString) Source(int) string {
	return StringToSource(string(s.Value))
}

func (s AstTypeSingletonString) String() string {
	return s.describe(describeField("Value", s.Value))
}

func (t AstTypeTypeof) String() string {
	return t.describe(describeNodes("Expr", t.Expr))
}

func (u AstTypeUnion) String() string {
	return u.describe(describeNodes("Types", u.Types...))
}

func (t GenericType) String() string {
	return t.ASTNode.String() + describeField("Name", t.Name)
}

func (p GenericTypePack) String() string {
	return p.ASTNode.String() + describeField("Name", p.Name)
}

func (n AstArgumentName) String() string {
	return n.ASTNode.String() + describeField("Name", n.Name) + describeField("Location", n.Location)
}

func (f AstTypeFunction) String() string {
	var argNames strings.Builder

	for _, name := range f.ArgNames {
		argNames.WriteByte('\n')

		if name == nil {
			argNames.WriteString(indentStart("<nil>"))
			continue
		}

		argNames.WriteString(indentStart(name.String()))
	}

	return f.describe(describeNodes("Attributes", f.Attributes...), describeNodes("Generics", f.Generics...), describeNodes("GenericPacks", f.GenericPacks...), describeNodes("ArgTypes", f.ArgTypes), "\nArgNames:", argNames.String(), describeNodes("ReturnTypes", f.ReturnTypes))
}

func (l AstTypeList) String() string {
	return l.ASTNode.String() + describeNodes("Types", l.Types...) + describeOptional("TailType", l.TailType)
}

func (t AstTypeTable) String() string {
	var indexer string

	if t.Indexer != nil {
		indexer = "\n" + indentStart(t.Indexer.String())
	}

	return t.describe(describeNodes("Props", t.Props...), "\nIndexer:", indexer)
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

func (i AstTableIndexer) Source(indent int) string {
	return "[" + i.IndexType.Source(indent) + "]: " + i.ResultType.Source(indent)
}

func (p AstTableProp) Source(indent int) string {
	if !identifier.MatchString(p.Name) || lex.IsReserved(p.Name) {
		return "[" + StringToSource(p.Name) + "]: " + p.PropType.Source(indent)
	}

	return p.Name + ": " + p.PropType.Source(indent)
}

func (f AstTypeFunction) Source(indent int) string {
	args := f.ArgTypes.sources(indent)

	for i, name := range f.ArgNames {
		if name != nil {
			args[i] = name.Name + ": " + args[i]
		}
	}

	return fmt.Sprintf("%s(%s) -> %s", sourceGenerics(f.Generics, f.GenericPacks), strings.Join(args, ", "), f.ReturnTypes.Source(indent))
}

func (g AstTypeGroup) Source(indent int) string {
	// now you can parse your way out of hell, only 40 000 ast nodes
	return "(" + g.Inner.Source(indent) + ")"
}

// sources renders each type in a list, and the type pack at its end.
func (l AstTypeList) sources(indent int) []string {
	parts := make([]string, 0, len(l.Types)+1)

	for _, typ := range l.Types {
		parts = append(parts, typ.Source(indent))
	}

	if l.TailType.Node != nil {
		parts = append(parts, l.TailType.Source(indent))
	}

	return parts
}

func (n AstTypeIntersection) Source(indent int) string {
	parts := make([]string, len(n.Types))

	for i, typ := range n.Types {
		parts[i] = typ.Source(indent)
	}

	return strings.Join(parts, " & ")
}

func (e AstTypePackExplicit) Source(indent int) string {
	list := strings.Join(e.TypeList.sources(indent), ", ")

	if len(e.TypeList.Types) == 1 {
		return list
	}

	return "(" + list + ")"
}

func (v AstTypePackVariadic) Source(indent int) string {
	return "..." + v.VariadicType.Source(indent)
}

func (t AstTypeTable) Source(indent int) string {
	parts := make([]string, 0, len(t.Props)+1)

	if t.Indexer != nil {
		// { number } etc, these don't work with additional object/hash fields or whatever
		if ref, ok := t.Indexer.IndexType.Node.(AstTypeReference); ok && ref.Prefix == "" && ref.Name == "number" && len(t.Props) == 0 { // it doesn't matter if the type is *actually* number. Fun experiment: do `type number = string` in your Luau script and see how much you can upset the typechecker!
			return "{ " + t.Indexer.ResultType.Source(indent) + " }"
		}

		parts = append(parts, t.Indexer.Source(indent))
	}

	for _, prop := range t.Props {
		parts = append(parts, prop.Source(indent))
	}

	if len(parts) == 0 {
		return "{}"
	}

	return "{ " + strings.Join(parts, ", ") + " }"
}

func (t AstTypeTypeof) Source(indent int) string {
	return "typeof(" + t.Expr.Source(indent) + ")"
}

func (u AstTypeUnion) Source(indent int) string {
	var (
		seenOptional bool
		types []Child
	)

	for _, typ := range u.Types {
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
