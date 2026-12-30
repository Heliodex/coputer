package main

import (
	"sort"
	"strings"

	"github.com/Heliodex/coputer/ast/lex"
)

func (i AstTypeIntersection) Source() string {
	return sourceUnionIntersection(i.Types, "&", sourceSplitsOperands(i.LeadingSymbol, i.NodeLoc))
}

func (r AstTypeReference) Source() string {
	var b strings.Builder

	if r.Prefix != nil {
		b.WriteString(*r.Prefix)
		b.WriteByte('.')
	}

	b.WriteString(r.Name)

	if r.HasParameterList || len(r.Parameters) > 0 {
		b.WriteString("<")
		b.WriteString(sourceTypeOrPackList(r.Parameters))
		b.WriteString(">")
	}

	return b.String()
}

// isArray reports whether a type table can be written in the array form, e.g. { number }. An indexer that can only be read or written keeps its keyword, so it is written in full.
func (t AstTypeTable) isArray() bool {
	if len(t.Props) > 0 || t.Indexer == nil || t.Indexer.Access == "Read" || t.Indexer.Access == "Write" {
		return false
	}

	ref, ok := t.Indexer.IndexType.(AstTypeReference)

	return ok && ref.Prefix == nil && ref.Name == "number" && len(ref.Parameters) == 0
}

func (t AstTypeTypeof) Source() string {
	return "typeof(" + sourceExprPrec(t.Expr, 0) + ")"
}

func (u AstTypeUnion) Source() string {
	return sourceUnionIntersection(u.Types, "|", sourceSplitsOperands(u.LeadingSymbol, u.NodeLoc))
}

// -------------------------------------------------------------------------------- -- HELPERS FOR VALUE/POINTER UNION CASES --------------------------------------------------------------------------------

// sourceTypeKey renders the name of a type table entry, which is written as a string key when it isn't a valid identifier.
func sourceTypeKey(name string) string {
	if sourceIsIdentifier(name) && !lex.IsReserved(name) {
		return name
	}

	return "[" + sourceString(name, QuoteStyle_QuotedSimple) + "]"
}

func (p AstTableProp) Source() string {
	var b strings.Builder

	switch p.Access {
	case "Read":
		b.WriteString("read ")
	case "Write":
		b.WriteString("write ")
	}

	b.WriteString(sourceTypeKey(p.Name.Value))
	writeTypeAnnotation(&b, p.Type)

	return b.String()
}

// -------------------------------------------------------------------------------- -- TYPES --------------------------------------------------------------------------------
func (i AstTableIndexer) Source() string {
	var b strings.Builder

	switch i.Access {
	case "Read":
		b.WriteString("read ")
	case "Write":
		b.WriteString("write ")
	}

	b.WriteString("[")

	if index := i.IndexType.Source(); strings.Contains(index, "\n") {
		b.WriteString("\n")
		b.WriteString(sourceIndent(index, 1))
		b.WriteString("\n]")
	} else {
		b.WriteString(index)
		b.WriteString("]")
	}

	writeTypeAnnotation(&b, i.ResultType)

	return b.String()
}

func (e AstTypeError) Source() string {
	if len(e.Types) > 0 {
		return e.Types[0].Source()
	}

	return "any"
}

func (f AstTypeFunction) Source() string {
	params, ret := f.sourceParamsAndReturn()

	var b strings.Builder

	if generics := sourceGenerics(f.Generics, f.GenericPacks); generics != "" {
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
func (f AstTypeFunction) sourceParamsAndReturn() (params, ret string) {
	parts := make([]string, 0, len(f.ArgTypes.Types)+1)

	for i, argType := range f.ArgTypes.Types {
		p := argType.Source()

		if i < len(f.ArgNames) && f.ArgNames[i] != nil && f.ArgNames[i].Name != "" {
			p = f.ArgNames[i].Name + ": " + p
		}

		parts = append(parts, p)
	}

	if f.ArgTypes.TailType != nil {
		parts = append(parts, (*f.ArgTypes.TailType).Source())
	}

	return strings.Join(parts, ", "), f.ReturnTypes.Source()
}

func (g AstTypeGroup) Source() string {
	inner := g.Type.Source()
	if strings.Contains(inner, "\n") {
		return "(\n" + sourceIndent(inner, 1) + "\n)"
	}

	return "(" + inner + ")"
}

func (l AstTypeList) Source() string {
	parts := make([]string, 0, len(l.Types)+1)

	for _, typ := range l.Types {
		parts = append(parts, typ.Source())
	}

	if l.TailType != nil {
		parts = append(parts, (*l.TailType).Source())
	}

	return strings.Join(parts, ", ")
}

func (p AstTypeOrPack) Source() string {
	if p.Type != nil {
		return (*p.Type).Source()
	}

	if p.Pack != nil {
		return (*p.Pack).Source()
	}

	return ""
}

func (e AstTypePackExplicit) Source() string {
	list := e.Types.Source()

	if e.TailType != nil {
		if list != "" {
			list += ", "
		}

		list += (*e.TailType).Source()
	}

	if single := len(e.Types.Types) == 1 && e.Types.TailType == nil && e.TailType == nil; single {
		return list
	}

	return "(" + list + ")"
}

func (v AstTypePackVariadic) Source() string {
	return "..." + v.VariadicType.Source()
}

// sourceTypeTableInline renders a type table's entries on one line, the indexer first. Each entry keeps the separator written after it, and the last entry has none.
func sourceTypeTableInline(indexer *AstTableIndexer, props []AstTableProp) string {
	type entry struct {
		src string
		sep TableSeparator
	}

	var entries []entry

	if indexer != nil {
		entries = append(entries, {
			src: indexer.Source(),
			sep: indexer.Separator,
		})
	}

	for i := range props {
		entries = append(entries, {
			src: props[i].Source(),
			sep: props[i].Separator,
		})
	}

	parts := make([]string, len(entries))

	for i, e := range entries {
		parts[i] = e.src

		if i < len(entries)-1 {
			parts[i] += sourceInlineSeparator(e.sep)
		}
	}

	return strings.Join(parts, " ")
}

func (t AstTypeTable) Source() string {
	// array-style tables, e.g. { number }
	if t.isArray() && len(t.Comments) == 0 {
		return "{ " + t.Indexer.ResultType.Source() + " }"
	}

	// a table with an entry over several lines is split, whatever its separators
	if inline := sourceTypeTableInline(t.Indexer, t.Props); sourceOneLineTypeTable(t.Indexer, t.Props, t.Comments) && !strings.Contains(inline, "\n") {
		return "{ " + inline + " }"
	}

	body := sourceTypeTableItems(t.Indexer, t.Props, t.Comments)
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
		entries = append(entries, {
			start: indexer.Location.Begin,
			end: indexer.Location.End,
			src: indexer.Source(),
			indexer: true,
			sep: indexer.Separator,
		})
	}

	for i := range props {
		entries = append(entries, {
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
