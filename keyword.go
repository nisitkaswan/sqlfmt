package sqlfmt

import "strings"

// keywords is the set of SQL words the formatter treats as keywords. The
// keys are upper case; the values are empty because only membership matters.
//
// Function names such as COUNT are left out on purpose, so they stay
// identifiers and keep the case they were written in.
var keywords = map[string]struct{}{
	// Clauses.
	"SELECT": {}, "DISTINCT": {}, "FROM": {}, "WHERE": {}, "GROUP": {},
	"BY": {}, "HAVING": {}, "ORDER": {}, "LIMIT": {}, "OFFSET": {},

	// Joins.
	"JOIN": {}, "LEFT": {}, "RIGHT": {}, "INNER": {}, "OUTER": {},
	"FULL": {}, "CROSS": {}, "ON": {},

	// Conditions.
	"AND": {}, "OR": {}, "NOT": {}, "IN": {}, "IS": {}, "LIKE": {},
	"BETWEEN": {},

	// Aliases and ordering.
	"AS": {}, "ASC": {}, "DESC": {},

	// CASE expressions.
	"CASE": {}, "WHEN": {}, "THEN": {}, "ELSE": {}, "END": {},

	// Literals.
	"NULL": {}, "TRUE": {}, "FALSE": {},
}

// isKeyword reports whether word is a SQL keyword, ignoring case.
func isKeyword(word string) bool {
	_, ok := keywords[strings.ToUpper(word)]
	return ok
}
