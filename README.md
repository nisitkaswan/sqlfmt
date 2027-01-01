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

As a library:

```go
import "github.com/nisitkaswan/sqlfmt"

out := sqlfmt.Format("select a, b from t")
```

The linter is a development tool only; `go.mod` has no dependencies. Its
configuration, `.golangci.yml`, also enforces the standard-library-only rule:
an import from outside the standard library fails the lint.

CI (`.github/workflows/ci.yml`) runs the linter, the tests with the race
detector, and a 20-second fuzz on every push and pull request.

## How it works

Two passes, no syntax tree.

1. `Lex` (`lexer.go`) splits the input into tokens of seven kinds: keyword,
   identifier, number, string, comment, punctuation, operator. Whitespace is
   discarded, but the lexer remembers for each token whether it was written
   directly against the one before it.
2. `Format` (`format.go`) walks the tokens once. Before each token it decides
   between a line break, a space, or nothing, using a small amount of state:
   the current clause, the parenthesis depth, whether a `BETWEEN` is open,
   whether the current line is indented, and the previous token.

A full parser was ruled out on purpose. A token stream is enough to lay out
clauses, it cannot drop or reorder anything, and it still does something
sensible with SQL it does not understand.

That last point rests on one rule: **what the formatter does not understand,
it leaves as written.** Two tokens written with nothing between them are only
separated when the formatter knows both well enough to be sure a space is
harmless. So `a=1` becomes `a = 1`, but `a::int`, `b->>'k'` and `E'x'` are
left alone, even though the formatter has no idea what a cast, a JSON arrow
or an escape string is.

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
  function name and its `(`. A sign stays on its number: `a = -1`.
- String literals, quoted identifiers (`"x"` and `` `x` ``), dollar-quoted
  strings (`$$...$$`, `$tag$...$tag$`) and comments (`--` and `/* */`) are
  copied through untouched. Code after a `--` comment always starts a new
  line, so it cannot be commented out.
- Placeholders and variables are single tokens and never mistaken for
  keywords: `$1`, `:name`, `?`, `@var`, `@@var`, `#temp`.
- Numbers with exponents and hexadecimal numbers: `1e10`, `2.5E-3`, `0xFF`.
- Operators and literal forms it does not know are kept as written: `a::int`,
  `b->>'k'`, `x <=> y`, `arr[1]`, `E'a'`, `N'x'`, `date'2024-01-01'`.
- A keyword used as a name is left alone where that is unambiguous: next to a
  dot (`t.order`, `order.id`) and for the functions `left(...)` and
  `right(...)`.
- It never returns an error. Unterminated strings and comments, unbalanced
  parentheses and unknown characters are passed through.

Four properties are checked as invariants over a list of awkward inputs and
by a fuzz test:

1. Formatting is idempotent: formatting the output again changes nothing.
2. No text is dropped, added or reordered. Apart from whitespace and the case
   of keywords, the output is the input.
3. The output splits into exactly the same tokens as the input. Whitespace is
   never added or removed in a way that merges two tokens or splits one.
4. Tokens written together stay together unless the formatter knows both.

## What doesn't work

### Can change what the SQL means

All of these come from syntax that means different things in different
dialects. The formatter has no dialect setting, so it reads them as standard
SQL.

| Input | Output | Why |
|---|---|---|
| `'it\'s   two   spaces'` | `'it\'s two spaces'` | A backslash does not escape a quote in standard SQL, so the string is taken to end early and the rest is treated as code. |
| `# a  comment` | `# a comment` | `#` starts a comment only in MySQL. The text is treated as code. |
| `[my  col]` | `[my col]` | Square brackets quote a name only in SQL Server. Spaces inside are collapsed. |
| `[my order]` | `[my`, newline, `ORDER]` | Same, and a keyword after a space inside the brackets is laid out as a keyword. |
| `%(name)s` | `%(name) s` | Driver placeholders of this form are not recognised. `%s` is. |
| `{% if x %}` | `{% if x % }` | Template languages are not recognised. |

### Valid output, poor layout

- `CASE` expressions stay on one line, except that an `AND` or `OR` inside one
  breaks the line as it would in a `WHERE`.
- `UNION`, `INTERSECT`, `EXCEPT` and `WITH` are not keywords and stay on the
  line they were on.
- `INSERT`, `UPDATE`, `DELETE` and DDL get spacing only. Their keywords are
  not upper-cased, and `insert into t (a, b)` becomes `t(a, b)` because the
  table name looks like a function call.
- Subqueries stay on one line however long they are.
- Two statements are separated by a newline, not a blank line.
- An operator the formatter does not know keeps the spacing it was given, so
  `x<=>y` stays cramped, and so does `a=-1`, where the operator and the sign
  were written as one.

### Other limits

- Input must be valid UTF-8. A byte that is not comes out as U+FFFD.
- A comment keeps the `\r` of a Windows line ending.
- The whole input is read into memory.
- There are no options: no dialect, indent width, keyword case or line width,
  and no file arguments or in-place rewriting.

## What I'd do next

1. Add a dialect option. Every case in the first table above is a dialect
   difference, and a single setting would settle all of them.
2. Indent subqueries as their own block, using a stack in the printer.
3. Lay out `CASE`, `UNION`, `WITH`, then `INSERT`, `UPDATE` and `DELETE`.
4. Lex over byte offsets instead of a rune slice, so that invalid UTF-8
   passes through unchanged and large inputs are not copied.
5. Options for indent width and keyword case, and file arguments with an
   in-place mode.
