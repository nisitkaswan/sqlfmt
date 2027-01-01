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
		r := runes[i]

		// Each case decides what starts at position i, consumes it, and
		// leaves i on the first rune after it.
		switch {
		case unicode.IsSpace(r):
			i++

		case r == '\'':
			start := i
			i = scanQuoted(runes, i)
			tokens = append(tokens, Token{Kind: StringLit, Text: string(runes[start:i])})

		// Quoted identifiers: "name" (standard SQL) and `name` (MySQL).
		case r == '"' || r == '`':
			start := i
			i = scanQuoted(runes, i)
			tokens = append(tokens, Token{Kind: Ident, Text: string(runes[start:i])})

		// Line comment: runs up to, but not including, the newline.
		case r == '-' && i+1 < len(runes) && runes[i+1] == '-':
			start := i
			for i < len(runes) && runes[i] != '\n' {
				i++
			}
			tokens = append(tokens, Token{Kind: Comment, Text: string(runes[start:i])})

		// Block comment: runs through the closing "*/".
		case r == '/' && i+1 < len(runes) && runes[i+1] == '*':
			start := i
			i += 2 // skip "/*" first, so "/*/" is not read as open-then-close
			for i < len(runes) && !(runes[i] == '*' && i+1 < len(runes) && runes[i+1] == '/') {
				i++
			}
			if i < len(runes) {
				i += 2 // the closing "*/"
			}
			tokens = append(tokens, Token{Kind: Comment, Text: string(runes[start:i])})

		case isIdentStart(r):
			start := i
			for i < len(runes) && isIdentPart(runes[i]) {
				i++
			}
			word := string(runes[start:i])
			kind := Ident
			if isKeyword(word) {
				kind = Keyword
			}
			tokens = append(tokens, Token{Kind: kind, Text: word})

		case isDigit(r):
			start := i
			for i < len(runes) && isDigit(runes[i]) {
				i++
			}
			// A '.' is part of the number only when a digit follows it,
			// so "3.14" is one Number but "1." is a Number then a Punct.
			if i+1 < len(runes) && runes[i] == '.' && isDigit(runes[i+1]) {
				i++ // the '.'
				for i < len(runes) && isDigit(runes[i]) {
					i++
				}
			}
			tokens = append(tokens, Token{Kind: Number, Text: string(runes[start:i])})

		case strings.ContainsRune(",();.", r):
			tokens = append(tokens, Token{Kind: Punct, Text: string(r)})
			i++

		// Two-character operators must be tried before the default case,
		// otherwise "<=" would come out as "<" followed by "=".
		case i+1 < len(runes) && isTwoCharOperator(r, runes[i+1]):
			tokens = append(tokens, Token{Kind: Operator, Text: string(runes[i : i+2])})
			i += 2

		default:
			// One-character operators (= < > + - * / %) and anything
			// we do not recognise.
			tokens = append(tokens, Token{Kind: Operator, Text: string(r)})
			i++
		}
	}

	return tokens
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
