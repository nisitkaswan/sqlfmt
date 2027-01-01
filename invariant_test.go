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

// canonical reduces s to what Format must leave alone: its text with all
// whitespace removed and letter case ignored.
func canonical(s string) string {
	return strings.ToUpper(stripSpace(s))
}
