package main

import (
	"sort"
	"strings"

	"github.com/Heliodex/coputer/ast/lex"
)

// -------------------------------------------------------------------------------- -- TYPES --------------------------------------------------------------------------------

func (n AstTableIndexer) Source() string {
	var b strings.Builder

	switch n.Access {
	case "Read":
		b.WriteString("read ")
	case "Write":
		b.WriteString("write ")
	}

	b.WriteString("[")

	if index := n.IndexType.Source(); strings.Contains(index, "\n") {
		b.WriteString("\n")
		b.WriteString(sourceIndent(index, 1))
		b.WriteString("\n]")
	} else {
		b.WriteString(index)
		b.WriteString("]")
	}

	writeTypeAnnotation(&b, n.ResultType)

	return b.String()
}

// sourceTypeKey renders the name of a type table entry, which is written as a string key when it isn't a valid identifier.
func sourceTypeKey(name string) string {
	if sourceIsIdentifier(name) && !lex.IsReserved(name) {
		return name
	}

	return "[" + sourceString(name, QuoteStyle_QuotedSimple) + "]"
}

func (n AstTableProp) Source() string {
	var b strings.Builder

	switch n.Access {
	case "Read":
		b.WriteString("read ")
	case "Write":
		b.WriteString("write ")
	}

	b.WriteString(sourceTypeKey(n.Name.Value))
	writeTypeAnnotation(&b, n.Type)

	return b.String()
}

func (n AstTypeError) Source() string {
	if len(n.Types) > 0 {
		return n.Types[0].Source()
	}

	return "any"
}

func (n AstTypeFunction) Source() string {
	params, ret := n.sourceParamsAndReturn()

	var b strings.Builder

	if generics := sourceGenerics(n.Generics, n.GenericPacks); generics != "" {
		b.WriteString("<")
		b.WriteString(generics)
		b.WriteString(">")
	}

	b.WriteString("(")
	b.WriteString(params)
	b.WriteString(")")

	if strings.Contains(ret, "\n") && !sourceTypeStartsInline(ret) {
		b.WriteString(" ->\n")
		b.WriteString(sourceIndent(ret, 1))
	} else {
		b.WriteString(" -> ")
		b.WriteString(ret)
	}

	return b.String()
}

// sourceParamsAndReturn renders the parameter list and return type of a function type, so callers (e.g. declared methods) can splice a name in.
func (n AstTypeFunction) sourceParamsAndReturn() (params, ret string) {
	parts := make([]string, 0, len(n.ArgTypes.Types)+1)

	for i, argType := range n.ArgTypes.Types {
		p := argType.Source()

		if i < len(n.ArgNames) && n.ArgNames[i] != nil && n.ArgNames[i].Name != "" {
			p = n.ArgNames[i].Name + ": " + p
		}

		parts = append(parts, p)
	}

	if n.ArgTypes.TailType != nil {
		parts = append(parts, (*n.ArgTypes.TailType).Source())
	}

	return strings.Join(parts, ", "), n.ReturnTypes.Source()
}

func (n AstTypeGroup) Source() string {
	inner := n.Type.Source()
	if strings.Contains(inner, "\n") {
		return "(\n" + sourceIndent(inner, 1) + "\n)"
	}

	return "(" + inner + ")"
}

func (n AstTypeIntersection) Source() string {
	return sourceUnionIntersection(n.Types, "&", sourceSplitsOperands(n.LeadingSymbol, n.NodeLoc))
}

func (n AstTypeList) Source() string {
	parts := make([]string, 0, len(n.Types)+1)

	for _, typ := range n.Types {
		parts = append(parts, typ.Source())
	}

	if n.TailType != nil {
		parts = append(parts, (*n.TailType).Source())
	}

	return strings.Join(parts, ", ")
}

func (n AstTypeOrPack) Source() string {
	if n.Type != nil {
		return (*n.Type).Source()
	}

	if n.Pack != nil {
		return (*n.Pack).Source()
	}

	return ""
}

func (n AstTypePackExplicit) Source() string {
	list := n.Types.Source()

	if n.TailType != nil {
		if list != "" {
			list += ", "
		}

		list += (*n.TailType).Source()
	}

	if single := len(n.Types.Types) == 1 && n.Types.TailType == nil && n.TailType == nil; single {
		return list
	}

	return "(" + list + ")"
}

func (n AstTypePackVariadic) Source() string {
	return "..." + n.VariadicType.Source()
}

func (n AstTypeReference) Source() string {
	var b strings.Builder

	if n.Prefix != nil {
		b.WriteString(*n.Prefix)
		b.WriteByte('.')
	}

	b.WriteString(n.Name)

	if n.HasParameterList || len(n.Parameters) > 0 {
		b.WriteString("<")
		b.WriteString(sourceTypeOrPackList(n.Parameters))
		b.WriteString(">")
	}

	return b.String()
}

// sourceTypeTableInline renders a type table's entries on one line, the indexer first. Each entry keeps the separator written after it, and the last entry has none.
func sourceTypeTableInline(indexer *AstTableIndexer, props []AstTableProp) string {
	type entry struct {
		src string
		sep TableSeparator
	}

	var entries []entry

	if indexer != nil {
		entries = append(entries, entry{indexer.Source(), indexer.Separator})
	}

	for i := range props {
		entries = append(entries, entry{props[i].Source(), props[i].Separator})
	}

	parts := make([]string, len(entries))

	for i, e := range entries {
		parts[i] = e.src

		if i < len(entries)-1 {
			parts[i] += ","

			if e.sep == SemicolonSeparator {
				parts[i] = e.src + ";"
			}
		}
	}

	return strings.Join(parts, " ")
}

// isArray reports whether a type table can be written in the array form, e.g. { number }. An indexer that can only be read or written keeps its keyword, so it is written in full.
func (n AstTypeTable) isArray() bool {
	if len(n.Props) > 0 || n.Indexer == nil || n.Indexer.Access == "Read" || n.Indexer.Access == "Write" {
		return false
	}

	ref, ok := n.Indexer.IndexType.(AstTypeReference)

	return ok && ref.Prefix == nil && ref.Name == "number" && len(ref.Parameters) == 0
}

func (n AstTypeTable) Source() string {
	// array-style tables, e.g. { number }
	if n.isArray() && len(n.Comments) == 0 {
		return "{ " + n.Indexer.ResultType.Source() + " }"
	}

	// a table with an entry over several lines is split, whatever its separators
	if inline := sourceTypeTableInline(n.Indexer, n.Props); sourceOneLineTypeTable(n.Indexer, n.Props, n.Comments) && !strings.Contains(inline, "\n") {
		return "{ " + inline + " }"
	}

	body := sourceTypeTableItems(n.Indexer, n.Props, n.Comments)
	if body == "" {
		return "{}"
	}

	// tables are always split across multiple lines, one item per line
	return "{\n" + sourceIndent(body, 1) + "\n}"
}

// sourceTypeTableItems renders a type table's indexer and props with their comments, one per line, each followed by a comma. Comments are attributed to entries in source order (leading comments above the entry, trailing comments on its last line) while the indexer always renders first, matching the commentless layout.
func sourceTypeTableItems(indexer *AstTableIndexer, props []AstTableProp, comments []Comment) string {
	entries := make([]sourceTypeTableEntry, 0, len(props)+1)

	if indexer != nil {
		entries = append(entries, sourceTypeTableEntry{
			start: indexer.Location.Begin,
			end: indexer.Location.End,
			src: indexer.Source(),
			indexer: true,
			sep: indexer.Separator,
		})
	}

	for i := range props {
		entries = append(entries, sourceTypeTableEntry{
			start: sourceTypeTableStart(props[i]),
			end: sourceTypeTableEnd(props[i]),
			src: props[i].Source(),
			sep: props[i].Separator,
		})
	}

	// attribute comments in source order
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].start.Before(entries[j].start)
	})

	var ci int

	for i := range entries {
		// comments that start before this entry go on their own line
		for ci < len(comments) && !comments[ci].Location.Begin.After(entries[i].start) {
			entries[i].leading = append(entries[i].leading, comments[ci])
			ci++
		}

		// comments on the same line as the end of the entry stay there
		for ci < len(comments) && comments[ci].Location.Begin.Line == entries[i].end.Line && (i+1 >= len(entries) || comments[ci].Location.Begin.Before(entries[i+1].start)) {
			entries[i].trailing = append(entries[i].trailing, comments[ci])
			ci++
		}
	}

	// render with the indexer first
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].indexer && !entries[j].indexer
	})

	var (
		lines []string

		// an entry followed by a semicolon keeps the next entry on its line, unless a comment comes between them
		joinNext bool
	)

	for i, entry := range entries {
		last := i == len(entries)-1
		joins := joinNext && len(entry.leading) == 0

		for _, c := range entry.leading {
			lines = append(lines, sourceComment(c))
		}

		// a semicolon is kept, even after the last entry, since it is what splits the table
		sep := ","
		if entry.sep == SemicolonSeparator {
			sep = ";"
		}

		var src strings.Builder

		src.WriteString(entry.src + sep)

		for _, c := range entry.trailing {
			src.WriteString(" " + sourceComment(c))
		}

		if joins {
			lines[len(lines)-1] += " " + src.String()
		} else {
			lines = append(lines, src.String())
		}

		joinNext = entry.sep == SemicolonSeparator && !last && len(entry.trailing) == 0
	}

	// comments after the last entry
	for ci < len(comments) {
		lines = append(lines, sourceComment(comments[ci]))
		ci++
	}

	return strings.Join(lines, "\n")
}

func (n AstTypeTypeof) Source() string {
	return "typeof(" + sourceExprPrec(n.Expr, 0) + ")"
}

func (n AstTypeUnion) Source() string {
	return sourceUnionIntersection(n.Types, "|", sourceSplitsOperands(n.LeadingSymbol, n.NodeLoc))
}

// -------------------------------------------------------------------------------- -- HELPERS FOR VALUE/POINTER UNION CASES --------------------------------------------------------------------------------
