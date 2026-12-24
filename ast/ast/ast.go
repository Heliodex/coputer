package ast

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

type (
	// base for every node
	ASTNode struct {
		Type string `json:"type"`
	}

	Position struct {
		Line, Column int
	}

	// Location represents a source location range
	Location struct {
		Begin, End Position
	}

	NodeLoc struct {
		ASTNode

		Location Location `json:"location"`
	}

	// Node is an expression, statement, type or type pack.
	Node interface {
		GetLocation() Location
		String() string
		// Source renders the node as Luau code. The first line of a statement is indented, and the first line of any other node isn't.
		Source(indent int) string
	}

	// Child is a node inside another node, decoded as the type it names in the JSON. Its Node is nil when the JSON has null, or nothing, in its place.
	Child struct {
		Node
	}

	Comment struct {
		NodeLoc

		source string // not in json, set when the source is known
	}

	AST struct {
		Root AstStatBlock `json:"root"`
		CommentLocations []*Comment `json:"commentLocations"`
	}
)

// -------------------------------------------------------------------------------- -- LOCATIONS --------------------------------------------------------------------------------

func (p Position) After(op Position) bool {
	return p.Line > op.Line || p.Line == op.Line && p.Column > op.Column
}

func (p Position) String() string {
	return fmt.Sprintf("%d,%d", p.Line, p.Column)
}

// Contains reports whether ol is inside l, including at its edges.
func (l Location) Contains(ol Location) bool {
	return !l.Begin.After(ol.Begin) && !ol.End.After(l.End)
}

func (l Location) String() string {
	return fmt.Sprintf("%s - %s", l.Begin, l.End)
}

// UnmarshalJSON custom unmarshaler for location strings like "0,0 - 2,0"
func (l *Location) UnmarshalJSON(data []byte) error {
	var s string

	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}

	_, err := fmt.Sscanf(s, "%d,%d - %d,%d", &l.Begin.Line, &l.Begin.Column, &l.End.Line, &l.End.Column)

	return err
}

func (l Location) GetFromSource(source string) (string, error) {
	lines := strings.Split(source, "\n")
	if l.Begin.Line < 0 || l.End.Line >= len(lines) {
		return "", errors.New("location out of bounds")
	}

	var b strings.Builder

	for i := l.Begin.Line; i <= l.End.Line; i++ {
		line := lines[i]

		if i == l.Begin.Line && i == l.End.Line {
			line = line[l.Begin.Column:l.End.Column]
		} else if i == l.Begin.Line {
			line = line[l.Begin.Column:]
		} else if i == l.End.Line {
			line = line[:min(l.End.Column, len(line))]
		}

		b.WriteString(line)

		if i < l.End.Line {
			b.WriteString("\n")
		}
	}

	return b.String(), nil
}

func (nl NodeLoc) GetLocation() Location {
	return nl.Location
}

// -------------------------------------------------------------------------------- -- DECODING --------------------------------------------------------------------------------

func decodeAs[T Node](data []byte) (Node, error) {
	var n T

	err := json.Unmarshal(data, &n)

	return n, err
}

// decoders gives the decoder of each type of node that can be a Child.
var decoders = map[string]func([]byte) (Node, error){
	"AstExprBinary": decodeAs[AstExprBinary],
	"AstExprCall": decodeAs[AstExprCall],
	"AstExprConstantBool": decodeAs[AstExprConstantBool],
	"AstExprConstantInteger": decodeAs[AstExprConstantInteger],
	"AstExprConstantNil": decodeAs[AstExprConstantNil],
	"AstExprConstantNumber": decodeAs[AstExprConstantNumber],
	"AstExprConstantString": decodeAs[AstExprConstantString],
	"AstExprFunction": decodeAs[AstExprFunction],
	"AstExprGlobal": decodeAs[AstExprGlobal],
	"AstExprGroup": decodeAs[AstExprGroup],
	"AstExprIfElse": decodeAs[AstExprIfElse],
	"AstExprIndexExpr": decodeAs[AstExprIndexExpr],
	"AstExprIndexName": decodeAs[AstExprIndexName],
	"AstExprInterpString": decodeAs[AstExprInterpString],
	"AstExprLocal": decodeAs[AstExprLocal],
	"AstExprTable": decodeAs[AstExprTable],
	"AstExprTypeAssertion": decodeAs[AstExprTypeAssertion],
	"AstExprUnary": decodeAs[AstExprUnary],
	"AstExprVarargs": decodeAs[AstExprVarargs],
	"AstStatAssign": decodeAs[AstStatAssign],
	"AstStatBlock": decodeAs[AstStatBlock],
	"AstStatBreak": decodeAs[AstStatBreak],
	"AstStatCompoundAssign": decodeAs[AstStatCompoundAssign],
	"AstStatContinue": decodeAs[AstStatContinue],
	"AstStatDeclareClass": decodeAs[AstStatDeclareClass],
	"AstStatExpr": decodeAs[AstStatExpr],
	"AstStatFor": decodeAs[AstStatFor],
	"AstStatForIn": decodeAs[AstStatForIn],
	"AstStatFunction": decodeAs[AstStatFunction],
	"AstStatIf": decodeAs[AstStatIf],
	"AstStatLocal": decodeAs[AstStatLocal],
	"AstStatLocalFunction": decodeAs[AstStatLocalFunction],
	"AstStatRepeat": decodeAs[AstStatRepeat],
	"AstStatReturn": decodeAs[AstStatReturn],
	"AstStatTypeAlias": decodeAs[AstStatTypeAlias],
	"AstStatWhile": decodeAs[AstStatWhile],
	"AstTypeFunction": decodeAs[AstTypeFunction],
	"AstTypeGroup": decodeAs[AstTypeGroup],
	"AstTypeIntersection": decodeAs[AstTypeIntersection],
	"AstTypeOptional": decodeAs[AstTypeOptional],
	"AstTypePackExplicit": decodeAs[AstTypePackExplicit],
	"AstTypePackGeneric": decodeAs[AstTypePackGeneric],
	"AstTypePackVariadic": decodeAs[AstTypePackVariadic],
	"AstTypeReference": decodeAs[AstTypeReference],
	"AstTypeSingletonBool": decodeAs[AstTypeSingletonBool],
	"AstTypeSingletonString": decodeAs[AstTypeSingletonString],
	"AstTypeTable": decodeAs[AstTypeTable],
	"AstTypeTypeof": decodeAs[AstTypeTypeof],
	"AstTypeUnion": decodeAs[AstTypeUnion],
}

// UnmarshalJSON decodes a node as the type it names.
func (c *Child) UnmarshalJSON(data []byte) (err error) {
	if string(data) == "null" {
		return nil
	}

	var node ASTNode

	if err := json.Unmarshal(data, &node); err != nil {
		return fmt.Errorf("decode node: %w", err)
	}

	decode, ok := decoders[node.Type]
	if !ok {
		return fmt.Errorf("\n%-22s unknown node type", node.Type)
	}

	if c.Node, err = decode(data); err != nil {
		return fmt.Errorf("\n%-22s %w", node.Type, err)
	}

	return nil
}

var statBlockType = reflect.TypeFor[AstStatBlock]()

// collectBlocks appends every statement block inside v to blocks, each after the blocks inside it.
func collectBlocks(v reflect.Value, blocks []AstStatBlock) []AstStatBlock {
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if !v.IsNil() {
			blocks = collectBlocks(v.Elem(), blocks)
		}
	case reflect.Slice:
		for i := range v.Len() {
			blocks = collectBlocks(v.Index(i), blocks)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			blocks = collectBlocks(v.Field(i), blocks)
		}

		if v.Type() == statBlockType {
			blocks = append(blocks, v.Interface().(AstStatBlock))
		}
	}

	return blocks
}

func DecodeAST(data []byte) (ast AST, err error) {
	if err := json.Unmarshal(data, &ast); err != nil {
		return AST{}, fmt.Errorf("unmarshal AST: %w", err)
	}

	blocks := collectBlocks(reflect.ValueOf(ast.Root), nil)

	// add each comment to the deepest block that fully contains it
	for _, comment := range ast.CommentLocations {
		for _, block := range blocks {
			if block.Location.Contains(comment.Location) {
				*block.comments = append(*block.comments, comment)
				break
			}
		}
	}

	return
}

// -------------------------------------------------------------------------------- -- STRINGS --------------------------------------------------------------------------------

func indentStart(s string) string {
	return "    " + strings.ReplaceAll(strings.TrimSpace(s), "\n", "\n    ")
}

// describeField renders a field on one line.
func describeField(name string, value any) string {
	return fmt.Sprintf("\n%s: %v", name, value)
}

// describeNodes renders a field holding any number of nodes, one after the other.
func describeNodes[T fmt.Stringer](name string, nodes ...T) string {
	var b strings.Builder

	fmt.Fprintf(&b, "\n%s:", name)

	for _, node := range nodes {
		b.WriteByte('\n')
		b.WriteString(indentStart(node.String()))
	}

	return b.String()
}

// String describes a child, or gives an empty string for one that isn't there.
func (c Child) String() string {
	if c.Node == nil {
		return ""
	}

	return c.Node.String()
}

// describeOptional renders a field holding a node that may not be there.
func describeOptional(name string, node Child) string {
	if node.Node == nil {
		return describeNodes[Child](name)
	}

	return describeNodes(name, node)
}

func (n ASTNode) String() string {
	return "Type: " + n.Type
}

// describe renders a node from its type and location, and its rendered fields.
func (nl NodeLoc) describe(fields ...string) string {
	return nl.ASTNode.String() + describeField("Location", nl.Location) + strings.Join(fields, "")
}

func (c Comment) String() string {
	return c.describe()
}

func (ast AST) String() string {
	return "Root:\n" + indentStart(ast.Root.String()) + "\n" + describeNodes("Comment Locations", ast.CommentLocations...) + "\n"
}

// Source renders the AST as Luau code. Comments are taken from og, the source the AST was made from.
func (ast AST) Source(og string) (string, error) {
	for _, c := range ast.CommentLocations {
		source, err := c.Location.GetFromSource(og)
		if err != nil {
			return "", fmt.Errorf("get comment source: %w", err)
		}

		c.source = source
	}

	return ast.Root.Source(0) + "\n", nil
}
