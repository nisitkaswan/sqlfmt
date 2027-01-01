package sqlfmt

import "fmt"

type Kind int

const (
	Keyword Kind = iota
	Ident
	Number
	StringLit
	Comment
	Punct
	Operator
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

func (k Kind) String() string {
	if k < 0 || int(k) >= len(kindNames) {
		return fmt.Sprintf("Kind(%d)", k)
	}

	return kindNames[k]
}

type Token struct {
	Kind Kind
	Text string
}
