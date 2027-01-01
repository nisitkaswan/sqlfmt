package sqlfmt

import (
	"slices"
	"strings"
	"unicode"
)

// Lex splits SQL source into tokens.
//
// Whitespace between tokens is discarded. Every other character ends up in
// exactly one token, so Lex never fails: a character it does not recognise
// becomes an Operator token, and an unterminated string, quoted identifier
// or block comment runs to the end of the input.
func Lex(src string) []Token {
	lexemes := lex(src)
	if len(lexemes) == 0 {
		return nil
	}
	tokens := make([]Token, len(lexemes))
	for i, l := range lexemes {
		tokens[i] = l.Token
	}
	return tokens
}

// lexeme is a Token together with how it sat in the source.
type lexeme struct {
	Token

	// glued reports whether the token directly followed the one before it,
	// with no whitespace between them. The formatter needs it to avoid
	// pulling apart text it does not fully understand.
	glued bool
}

// lex is Lex, keeping for each token whether it was glued to the one before.
func lex(src string) []lexeme {
	var lexemes []lexeme

	// Work on runes (Unicode code points), not bytes, so a multi-byte
	// character such as 'é' or '→' is one element.
	runes := []rune(src)

	glued := false
	i := 0
	for i < len(runes) {
		if unicode.IsSpace(runes[i]) {
			glued = false
			i++
			continue
		}
		kind, end := scanToken(runes, i)

		if kind == Keyword && len(lexemes) > 0 {
			prev := lexemes[len(lexemes)-1].Token
			switch {
			case isPunct(prev, "."):
				// A word after a dot is a name, whatever it spells:
				// t.order.
				kind = Ident
			case glued && isUnknownOperator(prev):
				// So may be a word attached to an operator the
				// formatter does not know: [order].
				kind = Ident
			}
		}

		lexemes = append(lexemes, lexeme{
			Token: Token{Kind: kind, Text: string(runes[i:end])},
			glued: glued,
		})
		glued = true
		i = end
	}

	return lexemes
}

// scanToken reports the kind of the token that starts at runes[i], which
// must not be whitespace, and the index just past it. That index is always
// greater than i.
func scanToken(runes []rune, i int) (Kind, int) {
	r := runes[i]

	switch {
	case r == '\'':
		return StringLit, scanQuoted(runes, i)

	// Quoted identifiers: "name" (standard SQL) and `name` (MySQL).
	case r == '"' || r == '`':
		return Ident, scanQuoted(runes, i)

	// Comments are tried before operators, otherwise "--" and "/*" would
	// be read as operators.
	case startsLineComment(runes, i):
		return Comment, scanLineComment(runes, i)

	case startsBlockComment(runes, i):
		return Comment, scanBlockComment(runes, i)

	case r == '$':
		return scanDollar(runes, i)

	// Placeholders and variables are tried before operators, because
	// their first character is otherwise an operator character.
	case startsSigilWord(runes, i):
		return Ident, scanSigilWord(runes, i)

	case isIdentStart(r):
		end := scanWord(runes, i)
		return wordKind(runes, i, end), end

	case isDigit(r):
		return Number, scanNumber(runes, i)

	case strings.ContainsRune(",();.", r):
		return Punct, i + 1

	case isOperatorRune(r):
		return Operator, scanOperator(runes, i)

	default:
		// Anything else is a one-character operator.
		return Operator, i + 1
	}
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

// startsLineComment reports whether a "--" comment starts at runes[i].
func startsLineComment(runes []rune, i int) bool {
	return i+1 < len(runes) && runes[i] == '-' && runes[i+1] == '-'
}

// startsBlockComment reports whether a "/*" comment starts at runes[i].
func startsBlockComment(runes []rune, i int) bool {
	return i+1 < len(runes) && runes[i] == '/' && runes[i+1] == '*'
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

// scanDollar scans the token that starts at the '$' at runes[i]. That is a
// dollar-quoted string such as $$body$$ or $tag$body$tag$ (PostgreSQL), a
// placeholder such as $1, or else a lone '$'.
func scanDollar(runes []rune, i int) (Kind, int) {
	if end, ok := scanDollarQuoted(runes, i); ok {
		return StringLit, end
	}
	if startsSigilWord(runes, i) {
		return Ident, scanSigilWord(runes, i)
	}
	return Operator, i + 1
}

// scanDollarQuoted scans a dollar-quoted string that opens at runes[i] and
// returns the index just past it. It reports false if runes[i] does not
// open one, or if the string is never closed.
func scanDollarQuoted(runes []rune, i int) (int, bool) {
	// The opening delimiter is '$', an optional tag, '$'. A tag is made of
	// letters, digits and underscores and does not start with a digit.
	j := i + 1
	for j < len(runes) && isNameRune(runes[j]) {
		j++
	}
	if j >= len(runes) || runes[j] != '$' || isDigit(runes[i+1]) {
		return i, false
	}
	delim := runes[i : j+1]

	// The body runs to the next occurrence of the same delimiter.
	for k := j + 1; k+len(delim) <= len(runes); k++ {
		if slices.Equal(runes[k:k+len(delim)], delim) {
			return k + len(delim), true
		}
	}
	return i, false
}

// startsSigilWord reports whether a placeholder or variable starts at
// runes[i]: a sigil directly followed by a name or a number, as in :name,
// $1, ?1, @var, @@var, #temp and ##temp.
func startsSigilWord(runes []rune, i int) bool {
	if !strings.ContainsRune("@#:?$", runes[i]) {
		return false
	}
	j := sigilEnd(runes, i)
	return j < len(runes) && isNameRune(runes[j])
}

// scanSigilWord scans the placeholder or variable that starts at runes[i]
// and returns the index just past it.
func scanSigilWord(runes []rune, i int) int {
	return scanWord(runes, sigilEnd(runes, i))
}

// sigilEnd returns the index just past the sigil at runes[i]. The sigil is
// one character, or two for "@@" and "##".
func sigilEnd(runes []rune, i int) int {
	r := runes[i]
	if (r == '@' || r == '#') && i+1 < len(runes) && runes[i+1] == r {
		return i + 2
	}
	return i + 1
}

// scanWord scans the word that starts at runes[i] and returns the index
// just past it.
func scanWord(runes []rune, i int) int {
	for i < len(runes) && isIdentPart(runes[i]) {
		i++
	}
	return i
}

// wordKind reports whether the word runes[start:end] is a Keyword or an
// Ident.
func wordKind(runes []rune, start, end int) Kind {
	word := string(runes[start:end])
	if !isKeyword(word) {
		return Ident
	}

	// What follows the word, skipping whitespace, can show that it is a
	// name after all.
	next := end
	for next < len(runes) && unicode.IsSpace(runes[next]) {
		next++
	}
	if next == len(runes) {
		return Keyword
	}

	// A word before a dot is a table or schema name: order.id. A dot that
	// starts a number does not count: SELECT .5.
	if runes[next] == '.' && (next+1 == len(runes) || !isDigit(runes[next+1])) {
		return Ident
	}

	// LEFT and RIGHT are also string functions. Before an opening
	// parenthesis they are a function call, not a join.
	if runes[next] == '(' && (strings.EqualFold(word, "LEFT") || strings.EqualFold(word, "RIGHT")) {
		return Ident
	}

	return Keyword
}

// scanNumber scans the number that starts at runes[i] and returns the index
// just past it. It accepts integers, decimals, exponents and hexadecimal:
// 42, 3.14, 1e10, 2.5E-3, 0xFF. A dot is part of the number only when a
// digit follows it, so "1." is a number followed by a dot.
func scanNumber(runes []rune, i int) int {
	if i+2 < len(runes) && runes[i] == '0' && (runes[i+1] == 'x' || runes[i+1] == 'X') && isHexDigit(runes[i+2]) {
		i += 2
		for i < len(runes) && isHexDigit(runes[i]) {
			i++
		}
		return i
	}

	i = scanDigits(runes, i)
	if i+1 < len(runes) && runes[i] == '.' && isDigit(runes[i+1]) {
		i = scanDigits(runes, i+1)
	}

	// An exponent counts only when at least one digit follows it.
	if i < len(runes) && (runes[i] == 'e' || runes[i] == 'E') {
		j := i + 1
		if j < len(runes) && (runes[j] == '+' || runes[j] == '-') {
			j++
		}
		if j < len(runes) && isDigit(runes[j]) {
			i = scanDigits(runes, j)
		}
	}

	return i
}

// scanDigits skips the digits that start at runes[i] and returns the index
// just past them.
func scanDigits(runes []rune, i int) int {
	for i < len(runes) && isDigit(runes[i]) {
		i++
	}
	return i
}

// scanOperator scans the operator that starts at runes[i] and returns the
// index just past it. An operator is a run of operator characters, such as
// "<=", "||", "::" or "->>". The run ends early where a comment, a
// placeholder or a variable starts.
func scanOperator(runes []rune, i int) int {
	i++
	for i < len(runes) && isOperatorRune(runes[i]) {
		if startsLineComment(runes, i) || startsBlockComment(runes, i) {
			break
		}
		// In "a=:name" the colon starts a placeholder. In "a::int" the
		// second colon is part of the cast operator.
		isCast := runes[i] == ':' && runes[i-1] == ':'
		if startsSigilWord(runes, i) && !isCast {
			break
		}
		i++
	}
	return i
}

// isIdentStart reports whether r can begin a word.
func isIdentStart(r rune) bool {
	return r == '_' || unicode.IsLetter(r)
}

// isIdentPart reports whether r can continue a word. A dollar sign is
// allowed there, as in v$session.
func isIdentPart(r rune) bool {
	return r == '$' || isNameRune(r)
}

// isNameRune reports whether r is a letter, a digit or an underscore: what
// can follow a sigil, and what the tag of a dollar-quoted string is made
// of.
func isNameRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// isDigit reports whether r is an ASCII digit. Numbers in SQL are ASCII
// only, so this is deliberately narrower than unicode.IsDigit.
func isDigit(r rune) bool {
	return r >= '0' && r <= '9'
}

// isHexDigit reports whether r is an ASCII hexadecimal digit.
func isHexDigit(r rune) bool {
	return isDigit(r) || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')
}

// isOperatorRune reports whether r can be part of a multi-character
// operator.
func isOperatorRune(r rune) bool {
	return strings.ContainsRune("+-*/<>=~!@#%^&|:", r)
}
