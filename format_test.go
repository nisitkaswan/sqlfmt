package sqlfmt

import (
	"strings"
	"testing"
)

func TestFormatSpacing(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		// Whitespace in the input never reaches the output.
		{"empty", "", ""},
		{"whitespace only", "  \n\t ", ""},
		{"single identifier", "users", "users"},
		{"leading and trailing whitespace is dropped", "  users \n", "users"},
		{"runs of whitespace collapse", "a   =\n\t1", "a = 1"},
		{"missing whitespace is added", "a=1", "a = 1"},

		// Only keywords change case.
		{"keywords are uppercased", "x is not null", "x IS NOT NULL"},
		{"identifiers keep their case", "MyTable", "MyTable"},
		{"function names keep their case", "Count(x)", "Count(x)"},
		{"strings are untouched", "'select  x'", "'select  x'"},
		{"quoted identifiers are untouched", `"select"`, `"select"`},

		// Punctuation.
		{"no space before comma, one after", "a ,b , c", "a, b, c"},
		{"no space before semicolon", "a ;", "a;"},
		{"no space around dot", "u . id", "u.id"},
		{"dot star", "u . *", "u.*"},
		{"no space inside parentheses", "( a )", "(a)"},
		{"space after closing parenthesis", "(a)as b", "(a) AS b"},

		// An opening parenthesis hugs an identifier (a function call) but
		// not a keyword or an operator.
		{"function call", "count ( * )", "count(*)"},
		{"function arguments", "coalesce( a,b )", "coalesce(a, b)"},
		{"nested calls", "lower ( trim ( name ) )", "lower(trim(name))"},
		{"keyword before parenthesis", "x in(1,2,3)", "x IN (1, 2, 3)"},
		{"operator before parenthesis", "a*(b+c)", "a * (b + c)"},

		{"operators are spaced", "a<=b||c", "a <= b || c"},

		// A line comment runs to the end of its line, so whatever follows
		// it must start on a new line or it would be commented out.
		{"block comment is spaced like any token", "a/* note */b", "a /* note */ b"},
		{"line comment is followed by a newline", "a -- note\nb", "a -- note\nb"},
		{"line comment at end of input", "a -- note", "a -- note"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Format(tt.src); got != tt.want {
				t.Errorf("Format(%q)\n got: %q\nwant: %q", tt.src, got, tt.want)
			}
		})
	}
}

// lines joins its arguments with newlines, so an expected layout can be
// written one output line per argument.
func lines(l ...string) string {
	return strings.Join(l, "\n")
}

func TestFormatLayout(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		// The select list: one column per line, indented.
		{"select list", "select a, b, c from t", lines(
			"SELECT",
			"  a,",
			"  b,",
			"  c",
			"FROM t",
		)},
		{"select star", "select * from t", lines(
			"SELECT",
			"  *",
			"FROM t",
		)},
		{"distinct stays on the select line", "select distinct a, b from t", lines(
			"SELECT DISTINCT",
			"  a,",
			"  b",
			"FROM t",
		)},
		{"commas inside a function call stay inline", "select coalesce(a, b), c from t", lines(
			"SELECT",
			"  coalesce(a, b),",
			"  c",
			"FROM t",
		)},

		// Conditions: AND and OR start an indented line.
		{"where", "select a from t where x = 1", lines(
			"SELECT",
			"  a",
			"FROM t",
			"WHERE x = 1",
		)},
		{"and", "select a from t where x = 1 and y = 2 and z = 3", lines(
			"SELECT",
			"  a",
			"FROM t",
			"WHERE x = 1",
			"  AND y = 2",
			"  AND z = 3",
		)},
		{"or", "select a from t where x = 1 or y = 2", lines(
			"SELECT",
			"  a",
			"FROM t",
			"WHERE x = 1",
			"  OR y = 2",
		)},
		{"between keeps its own and", "select a from t where x between 1 and 10 and y = 2", lines(
			"SELECT",
			"  a",
			"FROM t",
			"WHERE x BETWEEN 1 AND 10",
			"  AND y = 2",
		)},
		{"in list stays inline", "select a from t where id in (1, 2, 3) and x = 1", lines(
			"SELECT",
			"  a",
			"FROM t",
			"WHERE id IN (1, 2, 3)",
			"  AND x = 1",
		)},

		// Every clause starts a line; outside the select list, commas
		// stay inline.
		{"all clauses", "select a, b from t group by a, b having count(*) > 1 order by a desc, b limit 10 offset 5", lines(
			"SELECT",
			"  a,",
			"  b",
			"FROM t",
			"GROUP BY a, b",
			"HAVING count(*) > 1",
			"ORDER BY a DESC, b",
			"LIMIT 10",
			"OFFSET 5",
		)},

		// Joins: each starts a line, and its modifiers stay with it.
		{"join", "select a from t join u on t.id = u.id", lines(
			"SELECT",
			"  a",
			"FROM t",
			"JOIN u ON t.id = u.id",
		)},
		{"join modifiers", "select a from t left join u on t.id = u.id inner join v on v.id = t.id left outer join w on w.id = t.id cross join x", lines(
			"SELECT",
			"  a",
			"FROM t",
			"LEFT JOIN u ON t.id = u.id",
			"INNER JOIN v ON v.id = t.id",
			"LEFT OUTER JOIN w ON w.id = t.id",
			"CROSS JOIN x",
		)},
		{"and in a join condition", "select a from t join u on t.id = u.id and u.x = 1", lines(
			"SELECT",
			"  a",
			"FROM t",
			"JOIN u ON t.id = u.id",
			"  AND u.x = 1",
		)},

		// Nothing inside parentheses is laid out, and nothing inside them
		// changes the layout outside.
		{"subquery stays inline", "select a from (select b from t where c = 1 and d = 2) x where e = 3", lines(
			"SELECT",
			"  a",
			"FROM (SELECT b FROM t WHERE c = 1 AND d = 2) x",
			"WHERE e = 3",
		)},
		{"subquery in the select list", "select a, (select max(x) from t), b from u", lines(
			"SELECT",
			"  a,",
			"  (SELECT max(x) FROM t),",
			"  b",
			"FROM u",
		)},

		// Input that is not one complete statement.
		{"fragment", "where a = 1 and b = 2", lines(
			"WHERE a = 1",
			"  AND b = 2",
		)},
		{"semicolon", "select 1;", lines(
			"SELECT",
			"  1;",
		)},
		{"two statements", "select a, b from t; select c, d from u", lines(
			"SELECT",
			"  a,",
			"  b",
			"FROM t;",
			"SELECT",
			"  c,",
			"  d",
			"FROM u",
		)},
		{"unmatched closing parenthesis", "select a ) from t", lines(
			"SELECT",
			"  a)",
			"FROM t",
		)},
		{"semicolon recovers from an unclosed parenthesis", "select (a; select b from t", lines(
			"SELECT",
			"  (a;",
			"SELECT",
			"  b",
			"FROM t",
		)},

		// Line comments: what follows starts a new line at the right
		// indentation.
		{"leading line comment", "-- top\nselect a from t", lines(
			"-- top",
			"SELECT",
			"  a",
			"FROM t",
		)},
		{"line comment after a select item", "select a, -- first\nb from t", lines(
			"SELECT",
			"  a, -- first",
			"  b",
			"FROM t",
		)},
		{"line comment inside an expression", "select a + -- x\nb from t", lines(
			"SELECT",
			"  a + -- x",
			"  b",
			"FROM t",
		)},
		{"line comment before a clause", "select a -- x\nfrom t", lines(
			"SELECT",
			"  a -- x",
			"FROM t",
		)},

		{"messy whitespace and case", "SeLeCt\n\n a ,b\tFROM   t\nwhere  x=1", lines(
			"SELECT",
			"  a,",
			"  b",
			"FROM t",
			"WHERE x = 1",
		)},
		{
			"full query",
			"select u.id, u.name, count(o.id) as orders from users u left join orders o on o.user_id = u.id where u.active = true and o.total > 100 group by u.id, u.name order by orders desc limit 10;",
			lines(
				"SELECT",
				"  u.id,",
				"  u.name,",
				"  count(o.id) AS orders",
				"FROM users u",
				"LEFT JOIN orders o ON o.user_id = u.id",
				"WHERE u.active = TRUE",
				"  AND o.total > 100",
				"GROUP BY u.id, u.name",
				"ORDER BY orders DESC",
				"LIMIT 10;",
			),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Format(tt.src); got != tt.want {
				t.Errorf("Format(%q)\n--- got ---\n%s\n--- want ---\n%s", tt.src, got, tt.want)
			}
		})
	}
}
