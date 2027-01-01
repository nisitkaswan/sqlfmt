package sqlfmt

import (
	"slices"
	"strings"
	"testing"
)

func TestLexKeywords(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []Token
	}{
		// Keywords are matched without regard to case, and the token keeps
		// the text exactly as it was written.
		{"lowercase keyword", "select", []Token{{Keyword, "select"}}},
		{"uppercase keyword", "SELECT", []Token{{Keyword, "SELECT"}}},
		{"mixed-case keyword", "SeLeCt", []Token{{Keyword, "SeLeCt"}}},

		// Anything else that looks like a word is an identifier.
		{"plain word", "users", []Token{{Ident, "users"}}},
		{"function name", "count", []Token{{Ident, "count"}}},
		{"word that starts with a keyword", "selected", []Token{{Ident, "selected"}}},
		{"word that contains a keyword", "from_date", []Token{{Ident, "from_date"}}},

		// Quoting a keyword makes it an identifier; strings and comments
		// are never searched for keywords.
		{"double-quoted keyword", `"select"`, []Token{{Ident, `"select"`}}},
		{"backtick-quoted keyword", "`from`", []Token{{Ident, "`from`"}}},
		{"keyword inside a string", "'select'", []Token{{StringLit, "'select'"}}},
		{"keyword inside a comment", "-- select", []Token{{Comment, "-- select"}}},

		// A keyword next to a dot is a table or column name.
		{"keyword after a dot", "t.order", []Token{
			{Ident, "t"}, {Punct, "."}, {Ident, "order"},
		}},
		{"keyword before a dot", "order.id", []Token{
			{Ident, "order"}, {Punct, "."}, {Ident, "id"},
		}},
		{"keyword before a dot, with spaces", "order . id", []Token{
			{Ident, "order"}, {Punct, "."}, {Ident, "id"},
		}},
		{"a dot that starts a number does not count", "select .5", []Token{
			{Keyword, "select"}, {Punct, "."}, {Number, "5"},
		}},

		// A word attached to an operator the formatter does not know is
		// left alone: it may be part of a name.
		{"keyword attached to an unknown operator", "[order]", []Token{
			{Operator, "["}, {Ident, "order"}, {Operator, "]"},
		}},
		{"keyword apart from an unknown operator", "[ order ]", []Token{
			{Operator, "["}, {Keyword, "order"}, {Operator, "]"},
		}},
		{"keyword attached to a known operator", "a=null", []Token{
			{Ident, "a"}, {Operator, "="}, {Keyword, "null"},
		}},

		// LEFT and RIGHT are functions when a parenthesis follows.
		{"left function", "left(name, 3)", []Token{
			{Ident, "left"}, {Punct, "("}, {Ident, "name"}, {Punct, ","}, {Number, "3"}, {Punct, ")"},
		}},
		{"right function, with a space", "RIGHT (name", []Token{
			{Ident, "RIGHT"}, {Punct, "("}, {Ident, "name"},
		}},
		{"left join", "left join t", []Token{
			{Keyword, "left"}, {Keyword, "join"}, {Ident, "t"},
		}},

		{"statement", "select u.id from users u where u.id = 1", []Token{
			{Keyword, "select"}, {Ident, "u"}, {Punct, "."}, {Ident, "id"},
			{Keyword, "from"}, {Ident, "users"}, {Ident, "u"},
			{Keyword, "where"}, {Ident, "u"}, {Punct, "."}, {Ident, "id"},
			{Operator, "="}, {Number, "1"},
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

// Every word the formatter lays out or uppercases must lex as a Keyword,
// in either case.
func TestKeywordSet(t *testing.T) {
	words := []string{
		"select", "distinct", "from", "where", "group", "by", "having",
		"order", "limit", "offset",
		"join", "left", "right", "inner", "outer", "full", "cross", "on",
		"and", "or", "not", "in", "is", "like", "between",
		"as", "asc", "desc",
		"case", "when", "then", "else", "end",
		"null", "true", "false",
	}
	for _, w := range words {
		for _, src := range []string{w, strings.ToUpper(w)} {
			got := Lex(src)
			want := []Token{{Keyword, src}}
			if !slices.Equal(got, want) {
				t.Errorf("Lex(%q) = %v, want %v", src, got, want)
			}
		}
	}
}
