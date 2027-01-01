package sqlfmt

import (
	"strings"
	"unicode"
)

// Lex splits SQL source into tokens.
//
// Whitespace between tokens is discarded. Every other character ends up in
// exactly one token, so Lex never fails: a character it does not recognise
// becomes a one-character Operator token, and an unterminated string,
// quoted identifier or block comment runs to the end of the input.
func Lex(src string) []Token {
	var tokens []Token

	// Work on runes (Unicode code points), not bytes, so a multi-byte
	// character such as 'é' or '→' is one element.
	runes := []rune(src)

	i := 0
	for i < len(runes) {
		if unicode.IsSpace(runes[i]) {
			i++
			continue
		}
		kind, end := scanToken(runes, i)
		tokens = append(tokens, Token{Kind: kind, Text: string(runes[i:end])})
		i = end
	}

	return tokens
}

// scanToken reports the kind of the token that starts at runes[i], which
// must not be whitespace, and the index just past it. That index is always
// greater than i.
func scanToken(runes []rune, i int) (Kind, int) {
	r := runes[i]

	// next is the rune after r, or 0 at the end of the input.
	var next rune
	if i+1 < len(runes) {
		next = runes[i+1]
	}

	switch {
	case r == '\'':
		return StringLit, scanQuoted(runes, i)

	// Quoted identifiers: "name" (standard SQL) and `name` (MySQL).
	case r == '"' || r == '`':
		return Ident, scanQuoted(runes, i)

	// Comments are tried before operators, otherwise "--" and "/*" would
	// come out as two one-character operators.
	case r == '-' && next == '-':
		return Comment, scanLineComment(runes, i)

	case r == '/' && next == '*':
		return Comment, scanBlockComment(runes, i)

	case isIdentStart(r):
		end := scanWord(runes, i)
		if isKeyword(string(runes[i:end])) {
			return Keyword, end
		}
		return Ident, end

	case isDigit(r):
		return Number, scanNumber(runes, i)

	case strings.ContainsRune(",();.", r):
		return Punct, i + 1

	// Two-character operators are tried before one-character ones,
	// otherwise "<=" would come out as "<" followed by "=".
	case isTwoCharOperator(r, next):
		return Operator, i + 2

	default:
		// One-character operators (= < > + - * / %) and anything we do
		// not recognise.
		return Operator, i + 1
	}
}

// scanWord scans the word that starts at runes[i] and returns the index
// just past it.
func scanWord(runes []rune, i int) int {
	for i < len(runes) && isIdentPart(runes[i]) {
		i++
	}
	return i
}

// scanNumber scans the number that starts at runes[i] and returns the index
// just past it. A dot is part of the number only when a digit follows it, so
// "3.14" is one number but "1." is a number followed by a dot.
func scanNumber(runes []rune, i int) int {
	for i < len(runes) && isDigit(runes[i]) {
		i++
	}
	if i+1 < len(runes) && runes[i] == '.' && isDigit(runes[i+1]) {
		i++ // the dot
		for i < len(runes) && isDigit(runes[i]) {
			i++
		}
	}
	return i
}

// scanLineComment scans the "--" comment that starts at runes[i] and returns
// the index just past it. The comment runs up to, but does not include, the
// newline.
func scanLineComment(runes []rune, i int) int {
	for i < len(runes) && runes[i] != '\n' {
		i++
	}
	return i
}

// scanBlockComment scans the "/*" comment that starts at runes[i] and
// returns the index just past its closing "*/". If that is missing, the
// comment runs to the end of input.
func scanBlockComment(runes []rune, i int) int {
	i += 2 // the opening "/*", skipped first so "/*/" does not close itself
	for i < len(runes) {
		if runes[i] == '*' && i+1 < len(runes) && runes[i+1] == '/' {
			return i + 2
		}
		i++
	}
	return i
}

// scanQuoted scans a quoted token that opens at runes[i] and returns the
// index just past it. The quote character is whatever runes[i] is. Inside
// the token, the quote character twice in a row is an escaped quote, not
// the end. If the closing quote is missing, the token runs to the end of
// input.
func scanQuoted(runes []rune, i int) int {
	quote := runes[i]
	i++ // the opening quote
	for i < len(runes) {
		if runes[i] != quote {
			i++
			continue
		}
		if i+1 < len(runes) && runes[i+1] == quote {
			i += 2 // escaped quote: skip both and keep scanning
			continue
		}
		return i + 1 // closing quote
	}
	return i
}

// isIdentStart reports whether r can begin a word.
func isIdentStart(r rune) bool {
	return r == '_' || unicode.IsLetter(r)
}

// isIdentPart reports whether r can continue a word.
func isIdentPart(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// isDigit reports whether r is an ASCII digit. Numbers in SQL are ASCII
// only, so this is deliberately narrower than unicode.IsDigit.
func isDigit(r rune) bool {
	return r >= '0' && r <= '9'
}

// isTwoCharOperator reports whether the runes a and b together form one
// operator.
func isTwoCharOperator(a, b rune) bool {
	switch string([]rune{a, b}) {
	case "<=", ">=", "<>", "!=", "||":
		return true
	}
	return false
}
