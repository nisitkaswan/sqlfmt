package sqlfmt

import (
	"slices"
	"strings"
	"testing"
	"unicode"
)

func TestLex(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []Token
	}{
		// Nothing to lex.
		{"empty", "", nil},
		{"whitespace only", " \t\n\r ", nil},

		// Words.
		{"identifier", "users", []Token{{Ident, "users"}}},
		{"underscores and digits", "foo_bar t1 _x", []Token{
			{Ident, "foo_bar"}, {Ident, "t1"}, {Ident, "_x"},
		}},
		{"case is preserved", "UsErS", []Token{{Ident, "UsErS"}}},
		{"unicode letters", "café", []Token{{Ident, "café"}}},

		// Numbers.
		{"integer", "42", []Token{{Number, "42"}}},
		{"decimal", "3.14", []Token{{Number, "3.14"}}},

		// Punctuation: , ( ) ; .
		{"punctuation", ", ( ) ; .", []Token{
			{Punct, ","}, {Punct, "("}, {Punct, ")"}, {Punct, ";"}, {Punct, "."},
		}},
		{"qualified name", "u.id", []Token{
			{Ident, "u"}, {Punct, "."}, {Ident, "id"},
		}},

		// Operators.
		{"one-char operators", "= < > + - * / %", []Token{
			{Operator, "="}, {Operator, "<"}, {Operator, ">"}, {Operator, "+"},
			{Operator, "-"}, {Operator, "*"}, {Operator, "/"}, {Operator, "%"},
		}},
		{"two-char operators are one token", "<= >= <> != ||", []Token{
			{Operator, "<="}, {Operator, ">="}, {Operator, "<>"},
			{Operator, "!="}, {Operator, "||"},
		}},
		{"operator at end of input", "a <", []Token{
			{Ident, "a"}, {Operator, "<"},
		}},

		// Tokens do not need whitespace between them.
		{"no spaces needed", "a>=1", []Token{
			{Ident, "a"}, {Operator, ">="}, {Number, "1"},
		}},
		{"function call", "count(*)", []Token{
			{Ident, "count"}, {Punct, "("}, {Operator, "*"}, {Punct, ")"},
		}},
		{"mixed whitespace", "a\n\t,  b", []Token{
			{Ident, "a"}, {Punct, ","}, {Ident, "b"},
		}},

		// Never fail: a character we do not recognise becomes a
		// one-character Operator token instead of an error.
		{"unknown ascii character", "a ? b", []Token{
			{Ident, "a"}, {Operator, "?"}, {Ident, "b"},
		}},
		{"unknown multi-byte character", "a → b", []Token{
			{Ident, "a"}, {Operator, "→"}, {Ident, "b"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Lex(tt.src)
			if !slices.Equal(got, tt.want) {
				t.Errorf("Lex(%q)\n got: %v\nwant: %v", tt.src, got, tt.want)
			}
		})
	}
}

func TestLexStringsQuotedIdentsComments(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []Token
	}{
		// String literals keep their quotes and their exact contents.
		{"string", "'abc'", []Token{{StringLit, "'abc'"}}},
		{"empty string", "''", []Token{{StringLit, "''"}}},
		{"doubled quote is an escaped quote", "'it''s'", []Token{{StringLit, "'it''s'"}}},
		{"whitespace inside a string is kept", "'a  b\tc'", []Token{{StringLit, "'a  b\tc'"}}},
		{"sql inside a string is not lexed", "'select -- x /* y */'", []Token{
			{StringLit, "'select -- x /* y */'"},
		}},
		{"multi-byte characters in a string", "'café →'", []Token{{StringLit, "'café →'"}}},
		{"string between other tokens", "a='x',b", []Token{
			{Ident, "a"}, {Operator, "="}, {StringLit, "'x'"}, {Punct, ","}, {Ident, "b"},
		}},
		{"two strings", "'a' 'b'", []Token{{StringLit, "'a'"}, {StringLit, "'b'"}}},
		{"unterminated string runs to end of input", "a = 'abc", []Token{
			{Ident, "a"}, {Operator, "="}, {StringLit, "'abc"},
		}},
		{"lone quote", "'", []Token{{StringLit, "'"}}},

		// Quoted identifiers are Idents that keep their quotes.
		{"double-quoted identifier", `"my col"`, []Token{{Ident, `"my col"`}}},
		{"doubled double quote is an escaped quote", `"a""b"`, []Token{{Ident, `"a""b"`}}},
		{"backtick-quoted identifier", "`my col`", []Token{{Ident, "`my col`"}}},
		{"doubled backtick is an escaped backtick", "`a``b`", []Token{{Ident, "`a``b`"}}},
		{"other quote characters do not close it", `"it's"`, []Token{{Ident, `"it's"`}}},
		{"unterminated quoted identifier runs to end of input", `"abc`, []Token{{Ident, `"abc`}}},

		// Line comments run to the end of the line; the newline is not
		// part of the token.
		{"line comment ends at newline", "-- hi\nfoo", []Token{
			{Comment, "-- hi"}, {Ident, "foo"},
		}},
		{"line comment at end of input", "foo -- hi", []Token{
			{Ident, "foo"}, {Comment, "-- hi"},
		}},
		{"empty line comment", "--\nfoo", []Token{{Comment, "--"}, {Ident, "foo"}}},
		{"line comment hides quotes", "-- it's\nfoo", []Token{
			{Comment, "-- it's"}, {Ident, "foo"},
		}},
		{"line comment needs no space before it", "a--b\nc", []Token{
			{Ident, "a"}, {Comment, "--b"}, {Ident, "c"},
		}},
		{"single minus is still an operator", "a - b", []Token{
			{Ident, "a"}, {Operator, "-"}, {Ident, "b"},
		}},

		// Block comments run to the closing */ and may span lines.
		{"block comment", "/* hi */", []Token{{Comment, "/* hi */"}}},
		{"block comment spans lines", "/* a\nb */ foo", []Token{
			{Comment, "/* a\nb */"}, {Ident, "foo"},
		}},
		{"empty block comment", "/**/", []Token{{Comment, "/**/"}}},
		{"slash-star-slash does not close itself", "/*/ x */", []Token{{Comment, "/*/ x */"}}},
		{"block comment hides quotes", "/* it's */ foo", []Token{
			{Comment, "/* it's */"}, {Ident, "foo"},
		}},
		{"unterminated block comment runs to end of input", "a /* hi", []Token{
			{Ident, "a"}, {Comment, "/* hi"},
		}},
		{"single slash is still an operator", "a / b", []Token{
			{Ident, "a"}, {Operator, "/"}, {Ident, "b"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Lex(tt.src)
			if !slices.Equal(got, tt.want) {
				t.Errorf("Lex(%q)\n got: %v\nwant: %v", tt.src, got, tt.want)
			}
		})
	}
}

func TestLexNumbersPlaceholdersOperators(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []Token
	}{
		// Numbers.
		{"exponent", "1e10", []Token{{Number, "1e10"}}},
		{"signed exponent", "2.5E-3", []Token{{Number, "2.5E-3"}}},
		{"hexadecimal", "0xFF", []Token{{Number, "0xFF"}}},
		{"e without digits is not an exponent", "1e", []Token{{Number, "1"}, {Ident, "e"}}},
		{"0x without digits is not hexadecimal", "0x", []Token{{Number, "0"}, {Ident, "x"}}},

		// Placeholders and variables are one identifier each.
		{"numbered placeholder", "$1", []Token{{Ident, "$1"}}},
		{"named placeholder", ":name", []Token{{Ident, ":name"}}},
		{"positional placeholder", "?", []Token{{Operator, "?"}}},
		{"numbered question mark", "?1", []Token{{Ident, "?1"}}},
		{"variable", "@v", []Token{{Ident, "@v"}}},
		{"system variable", "@@v", []Token{{Ident, "@@v"}}},
		{"temporary table", "#t", []Token{{Ident, "#t"}}},
		{"placeholder named like a keyword", ":limit", []Token{{Ident, ":limit"}}},
		{"dollar sign inside a name", "v$session", []Token{{Ident, "v$session"}}},
		{"lone dollar sign", "$ 1", []Token{{Operator, "$"}, {Number, "1"}}},

		// Dollar-quoted strings.
		{"dollar-quoted string", "$$it's a  body$$", []Token{{StringLit, "$$it's a  body$$"}}},
		{"tagged dollar-quoted string", "$fn$ select $$ 1 $fn$ x", []Token{
			{StringLit, "$fn$ select $$ 1 $fn$"}, {Ident, "x"},
		}},
		{"empty dollar-quoted string", "$$$$", []Token{{StringLit, "$$$$"}}},
		{"unterminated dollar quote is not a string", "$$ a", []Token{
			{Operator, "$"}, {Operator, "$"}, {Ident, "a"},
		}},

		// An operator is a whole run of operator characters.
		{"cast", "a::int", []Token{{Ident, "a"}, {Operator, "::"}, {Ident, "int"}}},
		{"json arrow", "b->>'k'", []Token{{Ident, "b"}, {Operator, "->>"}, {StringLit, "'k'"}}},
		{"three-character operator", "x<=>y", []Token{{Ident, "x"}, {Operator, "<=>"}, {Ident, "y"}}},
		{"assignment operator", "b:=3", []Token{{Ident, "b"}, {Operator, ":="}, {Number, "3"}}},
		{"operator and sign written together", "a=-1", []Token{
			{Ident, "a"}, {Operator, "=-"}, {Number, "1"},
		}},
		{"run stops at a line comment", "a=--c", []Token{
			{Ident, "a"}, {Operator, "="}, {Comment, "--c"},
		}},
		{"run stops at a block comment", "a=/*c*/1", []Token{
			{Ident, "a"}, {Operator, "="}, {Comment, "/*c*/"}, {Number, "1"},
		}},
		{"run stops at a placeholder", "a=:x", []Token{
			{Ident, "a"}, {Operator, "="}, {Ident, ":x"},
		}},
		{"run stops at a variable", "a>=@v", []Token{
			{Ident, "a"}, {Operator, ">="}, {Ident, "@v"},
		}},
		{"brackets are one character each", "arr[1]", []Token{
			{Ident, "arr"}, {Operator, "["}, {Number, "1"}, {Operator, "]"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Lex(tt.src)
			if !slices.Equal(got, tt.want) {
				t.Errorf("Lex(%q)\n got: %v\nwant: %v", tt.src, got, tt.want)
			}
		})
	}
}

func TestLexGlued(t *testing.T) {
	tests := []struct {
		src  string
		want []bool // for each token: did it directly follow the one before?
	}{
		{"", nil},
		{"a", []bool{false}},
		{"  a", []bool{false}},
		{"a b", []bool{false, false}},
		{"a=b", []bool{false, true, true}},
		{"a =b\tc", []bool{false, false, true, false}},
		{"a::int", []bool{false, true, true}},
		{"f(x)\n,y", []bool{false, true, true, true, false, true}},
	}
	for _, tt := range tests {
		var got []bool
		for _, l := range lex(tt.src) {
			got = append(got, l.glued)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("lex(%q) glued = %v, want %v", tt.src, got, tt.want)
		}
	}
}

// The lexer may only throw away whitespace between tokens. Gluing every
// token's text back together must give the source, ignoring whitespace.
func TestLexPreservesText(t *testing.T) {
	sources := []string{
		"",
		"users",
		"u.id , count(*)",
		"a>=1 || b <> 2.5",
		"x ? y → z ;",
		"  foo_bar\t=\n42  ",
		"a = 'it''s  here' -- why\nb",
		"/* one\ntwo */ \"my col\" , `other col`",
		"'unterminated",
		"x /* unterminated",
		"a::int, b->>'k', $1, :name, @v, 1e10, 0xFF, E'x'",
		"$fn$ it's  a body $fn$ , $$ x",
	}
	for _, src := range sources {
		var joined strings.Builder
		for _, tok := range Lex(src) {
			joined.WriteString(tok.Text)
		}
		if got, want := stripSpace(joined.String()), stripSpace(src); got != want {
			t.Errorf("Lex(%q) token texts joined = %q, want %q", src, got, want)
		}
	}
}

// stripSpace returns s with every whitespace rune removed.
func stripSpace(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}
