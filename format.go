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
// The input is expected to be valid UTF-8. A byte that is not comes out as
// the Unicode replacement character U+FFFD.
func Format(sql string) string {
	var p printer
	for _, tok := range Lex(sql) {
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
}

// write appends token to the output, preceded by whatever belongs before it.
func (p *printer) write(tok Token) {
	brk := p.breakBefore(tok)

	switch {
	case p.out.Len() == 0:
		// Nothing goes before the first token.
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

	p.update(tok)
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

// needsSpace reports whether a space belongs between two adjacent tokens.
func needsSpace(prev, cur Token) bool {
	// Nothing follows an opening parenthesis or a dot directly: (a, u.id.
	if isPunct(prev, "(") || isPunct(prev, ".") {
		return false
	}

	// These attach to whatever came before them: a, b) c; u.id.
	if isPunct(cur, ",") || isPunct(cur, ")") || isPunct(cur, ";") || isPunct(cur, ".") {
		return false
	}

	// An opening parenthesis attaches to an identifier, which makes it a
	// function call: count(. After a keyword or an operator it stands
	// apart: IN (, * (.
	if isPunct(cur, "(") && prev.Kind == Ident {
		return false
	}

	return true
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
