package sqlfmt

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// invariantInputs are inputs for the properties that must hold for any SQL,
// well-formed or not. They also seed the fuzzer.
var invariantInputs = []string{
	"",
	"   \n\t",
	"select a, b, c from t",
	"select distinct a from t where x between 1 and 10 and y = 2 or z in (1, 2, 3)",
	"select u.id, count(o.id) as orders from users u left outer join orders o on o.user_id = u.id and o.ok = true group by u.id having count(*) > 1 order by orders desc limit 10 offset 5;",
	"select a, (select max(x) from t where y = 1 and z = 2), b from u",
	"select a, -- first\nb /* second */, c from t -- last",
	"-- only a comment",
	"/* unterminated",
	"select 'it''s', \"my col\", `other` from t where name = 'unterminated",
	"select a ) ) from t where ( x = 1 and ( y",
	"select (a; select b from t",
	"select 1; select 2;",
	"select 1 . 5, x . y, count ( * ) from t",
	"select a from t where y = -1 and z::int > 0 and w ? 'k' → 2",
	"SeLeCt\n\n a ,b\tFROM   t\r\nwhere  x=1",
	"insert into t (a, b) values (1, 2)",
	"where and or between and join left join outer",
	"select a::int, b->>'k', c @> d, arr[-1], x<=>y from t where id = $1 and n = :n and v = @v and q = ?",
	"select 1e10, 2.5E-3, 0xFF, E'a', N'b', x'ff', U&'c', date'2024-01-01', -1, a - -1, .5 from t",
	"select $fn$ it's  a body $fn$, $$ x $$, $ y, $$ z from t",
	"select left(a, 1), t.order, order.id from t left join u on u.id = t.id limit :limit",
	"1 . 5 . x . 6 e7 0 xZ - - 1 : : b [ 1 ] -- c\n- /* d */ 1",
	"select case when a = 1 then -1 else %s end - 1, [order], [ order ], x<=>null, null::int from [t]",
}

func TestFormatIdempotent(t *testing.T) {
	for _, src := range invariantInputs {
		checkIdempotent(t, src)
	}
}

func TestFormatPreservesTokens(t *testing.T) {
	for _, src := range invariantInputs {
		checkPreservesTokens(t, src)
	}
}

func TestFormatPreservesLexing(t *testing.T) {
	for _, src := range invariantInputs {
		checkPreservesLexing(t, src)
	}
}

func TestFormatKeepsGluedTokensTogether(t *testing.T) {
	for _, src := range invariantInputs {
		checkKeepsGluedTokensTogether(t, src)
	}
}

// FuzzFormat checks the same properties on generated input. A plain
// "go test" runs it on the seeds only; to generate inputs, run
//
//	go test -fuzz=FuzzFormat -fuzztime=20s .
func FuzzFormat(f *testing.F) {
	for _, src := range invariantInputs {
		f.Add(src)
	}
	f.Fuzz(func(t *testing.T, src string) {
		// Format works on Unicode code points, so bytes that are not valid
		// UTF-8 come out as U+FFFD. Only valid text is promised to survive.
		if !utf8.ValidString(src) {
			t.Skip("input is not valid UTF-8")
		}
		checkIdempotent(t, src)
		checkPreservesTokens(t, src)
		checkPreservesLexing(t, src)
		checkKeepsGluedTokensTogether(t, src)
	})
}

// checkIdempotent fails t if formatting already formatted SQL changes it.
func checkIdempotent(t *testing.T, src string) {
	t.Helper()
	once := Format(src)
	if twice := Format(once); twice != once {
		t.Errorf("Format is not idempotent for %q\n--- once ---\n%s\n--- twice ---\n%s", src, once, twice)
	}
}

// checkPreservesTokens fails t if Format changed anything other than
// whitespace and letter case.
func checkPreservesTokens(t *testing.T, src string) {
	t.Helper()
	if got, want := canonical(Format(src)), canonical(src); got != want {
		t.Errorf("Format changed the tokens of %q\n got: %q\nwant: %q", src, got, want)
	}
}

// checkPreservesLexing fails t if the formatted SQL does not split into the
// same tokens as the source. Adding or removing whitespace must never merge
// two tokens into one or split one into two.
func checkPreservesLexing(t *testing.T, src string) {
	t.Helper()
	in, out := Lex(src), Lex(Format(src))
	if len(in) != len(out) {
		t.Errorf("Format changed the number of tokens of %q from %d to %d\n in: %v\nout: %v", src, len(in), len(out), in, out)
		return
	}
	for i := range in {
		want := in[i]
		if want.Kind == Keyword {
			want.Text = strings.ToUpper(want.Text)
		}
		if out[i] != want {
			t.Errorf("Format changed token %d of %q: got %v, want %v", i, src, out[i], want)
			return
		}
	}
}

// checkKeepsGluedTokensTogether fails t if Format put whitespace between
// two tokens that were written together and that it has no business
// separating: see mustStayGlued.
func checkKeepsGluedTokensTogether(t *testing.T, src string) {
	t.Helper()
	in, out := lex(src), lex(Format(src))
	if len(in) != len(out) {
		return // reported by checkPreservesLexing
	}
	for i := 1; i < len(in); i++ {
		if in[i].glued && !out[i].glued && mustStayGlued(in[i-1].Token, in[i].Token) {
			t.Errorf("Format separated %q from %q in %q", in[i-1].Text, in[i].Text, src)
			return
		}
	}
}

// mustStayGlued reports whether two tokens written with nothing between
// them have to stay that way. It holds for two operands, such as E'x' or
// col:field, and for an operator the formatter does not know together with
// whatever touches it, such as a::int. A comma, a semicolon and the
// operators the formatter does know are free to take a space.
func mustStayGlued(prev, cur Token) bool {
	if isOperand(prev) && isOperand(cur) {
		return true
	}
	if isPunct(prev, ",") || isPunct(prev, ";") || isKnownOperator(prev) || isKnownOperator(cur) {
		return false
	}
	return isUnknownOperator(prev) || isUnknownOperator(cur)
}

// canonical reduces s to what Format must leave alone: its text with all
// whitespace removed and letter case ignored.
func canonical(s string) string {
	return strings.ToUpper(stripSpace(s))
}
