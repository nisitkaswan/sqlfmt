package sqlfmt

import "fmt"

// Kind is the category of a Token.
type Kind int

// The kinds of token that Lex produces.
const (
	Keyword   Kind = iota // a SQL keyword such as SELECT, in any case
	Ident                 // a name, plain or quoted
	Number                // 42 or 3.14
	StringLit             // a single-quoted string, quotes included
	Comment               // a line comment or a block comment
	Punct                 // one of , ( ) ; .
	Operator              // = <> || and any character not otherwise recognised
)

var kindNames = [...]string{
	Keyword:   "Keyword",
	Ident:     "Ident",
	Number:    "Number",
	StringLit: "StringLit",
	Comment:   "Comment",
	Punct:     "Punct",
	Operator:  "Operator",
}

// String returns the name of the kind, or Kind(n) for a value that is not
// one of the constants above.
func (k Kind) String() string {
	if k < 0 || int(k) >= len(kindNames) {
		return fmt.Sprintf("Kind(%d)", k)
	}

	return kindNames[k]
}

// Token is one lexical unit of SQL: its kind and its text exactly as it
// appeared in the source.
type Token struct {
	Kind Kind
	Text string
}
