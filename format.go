// Package sqlfmt formats SQL using only the standard library.
//
// Format lays a statement out one clause per line, with consistent spacing
// and upper-case keywords. It works on the stream of tokens that Lex
// produces, without building a syntax tree, so it never fails and never
// drops or reorders anything, whatever it is given.
package sqlfmt

import "strings"

// indent is the indentation of a select-list column and of an AND or OR
// line.
const indent = "  "

// Format returns sql laid out one clause per line, with consistent spacing
// and upper-case keywords.
//
// It never fails and never drops, adds or reorders a token: only the
// whitespace between tokens and the case of keywords change. The result has
// no trailing newline.
//
// Text it does not fully understand is left as it was written. In
// particular it never puts whitespace inside an operator, a placeholder or
// a literal it does not recognise, so "a::int", "b->>'k'" and "E'x'" come
// out unchanged.
//
// The input is expected to be valid UTF-8. A byte that is not comes out as
// the Unicode replacement character U+FFFD.
func Format(sql string) string {
	var p printer
	for _, tok := range lex(sql) {
		p.write(tok)
	}
	return p.out.String()
}

// lineBreak says what kind of line break, if any, goes before a token.
type lineBreak int

const (
	noBreak       lineBreak = iota // stay on the current line
	clauseBreak                    // new line, not indented
	indentedBreak                  // new line, indented
)

// printer writes tokens one at a time and carries the little state needed to
// decide what goes between them. Its zero value is ready to use.
type printer struct {
	out strings.Builder

	// clause is the clause being printed outside any parentheses: "SELECT",
	// "FROM" and so on, or "" before the first one. It decides whether a
	// comma breaks the line.
	clause string

	// depth counts the parentheses currently open. Nothing inside
	// parentheses is laid out.
	depth int

	// between is true from a BETWEEN until the AND that belongs to it.
	between bool

	// indented reports whether the current output line is indented, so
	// that text after a line comment can resume at the same place.
	indented bool

	// prev is the token written last. last is the same, but skips
	// comments: layout decisions look through comments.
	prev, last Token

	// prefixOp reports whether last is an operator with nothing to its
	// left to apply to, such as the minus in "= -1". Such an operator
	// belongs to what follows it.
	prefixOp bool
}

// write appends token to the output, preceded by whatever belongs before it.
func (p *printer) write(tok lexeme) {
	brk := p.breakBefore(tok.Token)

	switch {
	case p.out.Len() == 0:
		// Nothing goes before the first token.
	case p.staysGlued(tok):
		// Written together in the source, and not known to be safe to
		// separate: no space and no line break.
	case brk == clauseBreak:
		p.newline(false)
	case brk == indentedBreak:
		p.newline(true)
	case isLineComment(p.prev):
		// Whatever follows a line comment must start on a new line, or it
		// would become part of the comment.
		p.newline(p.indented)
	case needsSpace(p.prev, tok):
		p.out.WriteByte(' ')
	}

	if tok.Kind == Keyword {
		p.out.WriteString(strings.ToUpper(tok.Text))
	} else {
		p.out.WriteString(tok.Text)
	}

	p.update(tok.Token)
}

// newline starts a new output line.
func (p *printer) newline(indented bool) {
	p.out.WriteByte('\n')
	if indented {
		p.out.WriteString(indent)
	}
	p.indented = indented
}

// breakBefore decides which line break goes before tok. It only reads the
// printer's state.
func (p *printer) breakBefore(tok Token) lineBreak {
	// A comment stays on the line of the token before it, and nothing
	// inside parentheses is laid out.
	if tok.Kind == Comment || p.depth > 0 {
		return noBreak
	}

	switch {
	case isOneOf(tok, clauseStarters), isOneOf(tok, joinModifiers):
		return clauseBreak

	case isWord(tok, "JOIN"):
		// In LEFT JOIN and LEFT OUTER JOIN the line already started at
		// the modifier.
		if isOneOf(p.last, joinModifiers) || isWord(p.last, "OUTER") {
			return noBreak
		}
		return clauseBreak

	case isWord(tok, "AND"):
		// The AND in "BETWEEN a AND b" is part of the BETWEEN.
		if p.between {
			return noBreak
		}
		return indentedBreak

	case isWord(tok, "OR"):
		return indentedBreak
	}

	// Each column of the select list goes on its own line: the first one
	// after SELECT or SELECT DISTINCT, the others after a comma.
	if p.clause == "SELECT" && !isWord(tok, "DISTINCT") &&
		(isWord(p.last, "SELECT") || isWord(p.last, "DISTINCT") || isPunct(p.last, ",")) {
		return indentedBreak
	}

	return noBreak
}

// update records tok as written and adjusts the printer's state for the
// tokens that follow.
func (p *printer) update(tok Token) {
	p.prev = tok
	if tok.Kind == Comment {
		return
	}
	p.prefixOp = isKnownOperator(tok) && !endsOperand(p.last)
	p.last = tok

	switch {
	case isPunct(tok, "("):
		p.depth++

	case isPunct(tok, ")"):
		// Never go below zero on an unmatched ")".
		if p.depth > 0 {
			p.depth--
		}

	case isPunct(tok, ";"):
		// A semicolon ends the statement, whatever was left open.
		p.depth = 0
		p.clause = ""
		p.between = false

	case p.depth > 0:
		// Keywords inside parentheses do not change the outer state.

	case isOneOf(tok, clauseStarters):
		p.clause = strings.ToUpper(tok.Text)
		p.between = false

	case isWord(tok, "BETWEEN"):
		p.between = true

	case isWord(tok, "AND"):
		p.between = false
	}
}

// clauseStarters are the keywords that begin a clause on a new line.
var clauseStarters = map[string]struct{}{
	"SELECT": {}, "FROM": {}, "WHERE": {}, "GROUP": {}, "HAVING": {},
	"ORDER": {}, "LIMIT": {}, "OFFSET": {},
}

// joinModifiers are the keywords that can come before JOIN and begin the
// join's line in its place.
var joinModifiers = map[string]struct{}{
	"LEFT": {}, "RIGHT": {}, "INNER": {}, "FULL": {}, "CROSS": {},
}

// staysGlued reports whether cur must stay attached to the token before it.
//
// That is the case when the two were written with nothing between them and
// the formatter cannot be sure they are separate tokens that tolerate
// whitespace. Pulling such a pair apart could change what the SQL means:
// "a::int" is a cast, "a : : int" is a syntax error.
func (p *printer) staysGlued(cur lexeme) bool {
	if !cur.glued {
		return false
	}
	prev := p.prev

	switch {
	case isPunct(prev, ","), isPunct(prev, ";"):
		// A comma or a semicolon always ends what came before it.
		return false

	case isOperand(prev) && isOperand(cur.Token):
		// Two operands never touch in SQL the formatter understands, so
		// together they are something else: E'x', N'x', date'2024-01-01',
		// 1st, col:field.
		return true

	case isKnownOperator(prev):
		// A prefix operator belongs to its operand: -1, -(a + b). A
		// binary one takes spaces on both sides.
		return p.prefixOp && cur.Kind != Keyword

	case isKnownOperator(cur.Token):
		// The operator is a prefix one if nothing it could apply to
		// comes before it, as in arr[-1].
		return isUnknownOperator(prev) && !endsOperand(prev)

	default:
		// An operator the formatter does not know keeps whatever was
		// attached to it: a::int, b->>'k', arr[1], U&'x'.
		return isUnknownOperator(prev) || isUnknownOperator(cur.Token)
	}
}

// needsSpace reports whether a space belongs between prev and the token
// cur that follows it.
func needsSpace(prev Token, cur lexeme) bool {
	switch {
	case isPunct(prev, "("):
		// Nothing follows an opening parenthesis directly: (a.
		return false

	case isPunct(prev, "."):
		// Nor a dot: u.id. A number is the exception: it stays apart
		// unless it was written attached, so that "1. 5" cannot turn
		// into the single number "1.5".
		return cur.Kind == Number && !cur.glued

	case isPunct(cur.Token, ","), isPunct(cur.Token, ")"), isPunct(cur.Token, ";"):
		// These attach to whatever came before them: a, b) c;
		return false

	case isPunct(cur.Token, "."):
		// A dot attaches to the name before it: u.id. After a number it
		// stays apart unless it was written attached, for the same
		// reason as above. After anything else it starts a number: = .5
		if prev.Kind == Number {
			return !cur.glued
		}
		return !endsOperand(prev)

	case isPunct(cur.Token, "("):
		// An opening parenthesis attaches to an identifier, which makes
		// it a function call: count(. After a keyword or an operator it
		// stands apart: IN (, * (.
		return prev.Kind != Ident
	}

	return true
}

// knownOperators are the operators the formatter understands well enough
// to put a space on each side of. Any other operator is left attached to
// whatever it was written attached to.
var knownOperators = map[string]struct{}{
	"=": {}, "<": {}, ">": {}, "<=": {}, ">=": {}, "<>": {}, "!=": {},
	"+": {}, "-": {}, "*": {}, "/": {}, "%": {}, "||": {},
}

// isKnownOperator reports whether tok is one of the knownOperators.
func isKnownOperator(tok Token) bool {
	if tok.Kind != Operator {
		return false
	}
	_, ok := knownOperators[tok.Text]
	return ok
}

// isUnknownOperator reports whether tok is an operator that is not one of
// the knownOperators.
func isUnknownOperator(tok Token) bool {
	return tok.Kind == Operator && !isKnownOperator(tok)
}

// isOperand reports whether tok is a value: a name, a number or a string.
func isOperand(tok Token) bool {
	return tok.Kind == Ident || tok.Kind == Number || tok.Kind == StringLit
}

// endsOperand reports whether tok can be the last token of a value, so
// that an operator after it is a binary one: a - 1, f(x) - 1, arr[1] - 1,
// NULL - 1, END - 1.
func endsOperand(tok Token) bool {
	switch {
	case isOperand(tok), isPunct(tok, ")"), isOneOf(tok, valueKeywords):
		return true
	}
	return tok.Kind == Operator && (tok.Text == "]" || tok.Text == "}")
}

// valueKeywords are the keywords that end a value: the literals, and the
// END of a CASE expression.
var valueKeywords = map[string]struct{}{
	"NULL": {}, "TRUE": {}, "FALSE": {}, "END": {},
}

// isWord reports whether tok is the keyword word, ignoring case.
func isWord(tok Token, word string) bool {
	return tok.Kind == Keyword && strings.EqualFold(tok.Text, word)
}

// isOneOf reports whether tok is a keyword in set, whose keys are upper
// case.
func isOneOf(tok Token, set map[string]struct{}) bool {
	if tok.Kind != Keyword {
		return false
	}
	_, ok := set[strings.ToUpper(tok.Text)]
	return ok
}

// isPunct reports whether tok is the punctuation mark text.
func isPunct(tok Token, text string) bool {
	return tok.Kind == Punct && tok.Text == text
}

// isLineComment reports whether tok is a "--" comment, as opposed to a
// "/* */" one.
func isLineComment(tok Token) bool {
	return tok.Kind == Comment && strings.HasPrefix(tok.Text, "--")
}
