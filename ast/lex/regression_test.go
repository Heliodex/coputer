package lex

import "testing"

func TestAttributes(t *testing.T) {
	lexer := NewLexer("@native @[a] @1")

	attribute := lexer.Next0()

	CHECK_EQ(t, attribute.Type, Attribute)
	CHECK_EQ(t, attribute.String(), "'native'")

	open := lexer.Next0()

	CHECK_EQ(t, open.Type, AttributeOpen)
	CHECK_EQ(t, open.Location, Location{Position{0, 8}, Position{0, 10}})
	CHECK_EQ(t, open.String(), "'@['")
	CHECK_EQ(t, lexer.Next0().Type, Name)
	CHECK_EQ(t, lexer.Next0().Type, ']')

	// an attribute name can't start with a digit
	lone := lexer.Next0()

	CHECK_EQ(t, lone.Type, Attribute)
	CHECK_EQ(t, string(lone.Data), "")
	CHECK_EQ(t, lexer.Next0().Type, Number)
}

func TestBrokenLongBracketLocation(t *testing.T) {
	lexer := NewLexer("[==a")
	lexeme := lexer.Next0()

	CHECK_EQ(t, lexeme.Type, BrokenString)
	CHECK_EQ(t, lexeme.Location, Location{Position{0, 0}, Position{0, 3}})
}

func TestMultilineStringNewlines(t *testing.T) {
	lexer := NewLexer("")

	for _, test := range [][2]string{
		{"\r", "\r"},
		{"\r\na\r\nb", "a\nb"},
		{"\ra\rb\nc\n\rd", "\ra\rb\nc\n\rd"},
	} {
		CHECK_EQ(t, string(lexer.FixupMultilineString([]byte(test[0]))), test[1])
	}
}

func TestQuotedStringEscapedNewlines(t *testing.T) {
	lexer := NewLexer("")

	for _, test := range []string{"a\\\nb", "a\\\rb", "a\\\r\nb"} {
		ok, fixed := lexer.FixupQuotedString([]byte(test))

		CHECK_EQ(t, ok, true)
		CHECK_EQ(t, string(fixed), "a\nb")
	}
}

func TestUnicodeCodepoints(t *testing.T) {
	lexer := NewLexer("é‘😀\xc3")

	for _, codepoint := range []uint32{0xe9, 0x2018, 0x1f600} {
		lexeme := lexer.Next0()

		CHECK_EQ(t, lexeme.Type, BrokenUnicode)

		if lexeme.Codepoint == nil {
			t.Fatalf("expected codepoint U+%x to be read", codepoint)
		}

		CHECK_EQ(t, *lexeme.Codepoint, codepoint)
	}

	CHECK_EQ(t, lexer.Next0().String(), "invalid UTF-8 sequence")
}
