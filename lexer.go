package sqlfmt

import (
	"strings"
	"unicode"
)

// Lex splits SQL source into tokens.
//
// Whitespace is discarded. Every other character ends up in exactly one
// token, so Lex never fails: a character it does not recognise becomes a
// one-character Operator token.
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

		case isIdentStart(r):
			start := i
			for i < len(runes) && isIdentPart(runes[i]) {
				i++
			}
			tokens = append(tokens, Token{Kind: Ident, Text: string(runes[start:i])})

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
