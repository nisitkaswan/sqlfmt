# sqlfmt

A small SQL formatter in Go, using only the standard library. It reads SQL on
standard input and writes it back laid out one clause per line, with
consistent spacing and upper-case keywords.

```
$ echo "select u.id, u.name, count(o.id) as orders from users u left join orders o on o.user_id = u.id where u.active = true and o.total > 100 group by u.id, u.name order by orders desc limit 10;" | go run ./cmd/sqlfmt
SELECT
  u.id,
  u.name,
  count(o.id) AS orders
FROM users u
LEFT JOIN orders o ON o.user_id = u.id
WHERE u.active = TRUE
  AND o.total > 100
GROUP BY u.id, u.name
ORDER BY orders DESC
LIMIT 10;
```

## Run

Needs Go 1.25.5 or later (the version in `go.mod`).

```
go run ./cmd/sqlfmt < query.sql          # format a file
go build -o sqlfmt ./cmd/sqlfmt          # build a binary
go test ./...                            # run the tests
go test -fuzz=FuzzFormat -fuzztime=20s . # fuzz the formatter
golangci-lint run ./...                  # lint (golangci-lint v2)
```

The linter is a development tool only; `go.mod` has no dependencies. Its
configuration, `.golangci.yml`, also enforces the standard-library-only rule:
an import from outside the standard library fails the lint.

CI (`.github/workflows/ci.yml`) runs the linter, the tests with the race
detector, and a 20-second fuzz on every push and pull request.

As a library:

```go
import "github.com/nisitkaswan/sqlfmt"

out := sqlfmt.Format("select a, b from t")
```

## How it works

Two passes, no syntax tree.

1. `Lex` (`lexer.go`) splits the input into tokens of seven kinds: keyword,
   identifier, number, string, comment, punctuation, operator. Whitespace is
   discarded.
2. `Format` (`format.go`) walks the tokens once. Before each token it decides
   between a line break, a space, or nothing, using a small amount of state:
   the current clause, the parenthesis depth, whether a `BETWEEN` is open,
   whether the current line is indented, and the previous token.

A full parser was ruled out on purpose. A token stream is enough to lay out
clauses, it cannot drop or reorder anything, and it still does something
sensible with SQL it does not understand.

## What works

- `SELECT` statements: the select list one column per line; `FROM`, `WHERE`,
  `GROUP BY`, `HAVING`, `ORDER BY`, `LIMIT` and `OFFSET` each on a new line.
- Joins: `JOIN`, `LEFT JOIN`, `LEFT OUTER JOIN`, `INNER JOIN`, `CROSS JOIN` and
  so on each start a line, with the `ON` condition on the same line.
- `AND` and `OR` on their own indented lines. The `AND` of a `BETWEEN` stays
  inline.
- Anything in parentheses stays on one line: function calls, `IN` lists,
  subqueries.
- Spacing: one space between tokens, none inside parentheses, none before
  commas and semicolons, none around the dot in `u.id`, none between a
  function name and its `(`.
- String literals, quoted identifiers (`"x"` and `` `x` ``) and comments
  (`--` and `/* */`) are copied through untouched. Code after a `--` comment
  always starts a new line, so it cannot be commented out.
- It never returns an error. Unterminated strings and comments, unbalanced
  parentheses and unknown characters are passed through.
- Formatting is idempotent: formatting the output again changes nothing.
- No token is dropped, added or reordered. Apart from whitespace and the case
  of keywords, the output is the input.

The last two are checked as invariants over a list of awkward inputs and by a
fuzz test.

## What doesn't work

### Breaks valid SQL

The lexer only knows a handful of operators and literal forms. Anything else
is split into smaller tokens, and the formatter then puts a space between
them. The text is all still there, but it no longer means the same thing.

| Input | Output |
|---|---|
| `a::int` | `a : : int` |
| `b->>'k'` | `b - > > 'k'` |
| `x <=> y`, `a >> 2`, `b := 3` | `x <= > y`, `a > > 2`, `b : = 3` |
| `$1`, `:name`, `@v` | `$ 1`, `: name`, `@ v` |
| `1e10`, `0xFF` | `1 e10`, `0 xFF` |
| `E'a'`, `N'x'`, `x'ff'` | `E 'a'`, `N 'x'`, `x 'ff'` |
| `$$it's a body$$` | `$ $ it 's a body$$` |
| `'it\'s'` (backslash escape) | `'it\' s '` |

The last two also change the contents of a string, because the lexer does not
recognise dollar-quoted strings or backslash escapes and so treats the body as
SQL.

### Valid output, poor layout

- `left(name, 3)` and `right(name, 2)` are treated as join keywords: they jump
  to a new line and get a space before the `(`.
- `CASE` expressions: `CASE`, `WHEN`, `THEN`, `ELSE`, `END` are not keywords,
  so they keep their case, and an `AND` inside a `CASE` breaks the line.
- `UNION`, `INTERSECT`, `EXCEPT` and `WITH` are not keywords and stay on the
  line they were on.
- `INSERT`, `UPDATE`, `DELETE` and DDL get spacing only. Their keywords are
  not upper-cased, and `insert into t (a, b)` becomes `t(a, b)` because the
  table name looks like a function call.
- Unary minus gets a space: `-1` becomes `- 1`.
- Subqueries stay on one line however long they are.
- Two statements are separated by a newline, not a blank line.

### Other limits

- Input must be valid UTF-8. A byte that is not comes out as U+FFFD.
- A comment keeps the `\r` of a Windows line ending.
- The whole input is read into memory.
- There are no options: no indent width, keyword case or line width, and no
  file arguments or in-place rewriting.

## What I'd do next

1. Stop breaking valid SQL. Record on each token whether whitespace came
   before it in the source, and never insert a space between two tokens that
   were written together unless the lexer is certain they are separate. That
   fixes the whole first table at once, including operators and dialects the
   lexer has never heard of. Add it as a third invariant and fuzz it.
2. Lex the common literal forms properly: exponents and hex numbers, prefixed
   strings, placeholders, dollar-quoted strings.
3. Only treat `LEFT` and `RIGHT` as join keywords when no `(` follows.
4. Indent subqueries as their own block, using a stack in the printer.
5. Lay out `CASE`, `UNION`, `WITH`, then `INSERT`, `UPDATE` and `DELETE`.
6. Lex over byte offsets instead of a rune slice, so that invalid UTF-8
   passes through unchanged and large inputs are not copied.
