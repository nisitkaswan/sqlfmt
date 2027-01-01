package sqlfmt

import (
	"fmt"
	"testing"
)

func TestKindString(t *testing.T) {
	tests := []struct {
		kind Kind
		want string
	}{
		{Keyword, "Keyword"},
		{Ident, "Ident"},
		{Number, "Number"},
		{StringLit, "StringLit"},
		{Comment, "Comment"},
		{Punct, "Punct"},
		{Operator, "Operator"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := tt.kind.String(); got != tt.want {
				t.Errorf("Kind(%d).String() = %q, want %q", int(tt.kind), got, tt.want)
			}
		})
	}
}

func TestKindsAreDistinct(t *testing.T) {
	kinds := []Kind{Keyword, Ident, Number, StringLit, Comment, Punct, Operator}
	seen := map[Kind]bool{}
	for _, k := range kinds {
		if seen[k] {
			t.Errorf("kind %v has the same value as another kind", k)
		}
		seen[k] = true
	}
}

func TestKindStringOutOfRange(t *testing.T) {
	// A Kind nobody defined must not panic; it should describe itself.
	if got, want := Kind(99).String(), "Kind(99)"; got != want {
		t.Errorf("Kind(99).String() = %q, want %q", got, want)
	}
}

func TestKindIsStringer(t *testing.T) {
	// Compile-time check: Kind satisfies fmt.Stringer.
	var _ fmt.Stringer = Keyword

	// Because of that, %v prints the name, not the number.
	if got, want := fmt.Sprintf("%v", Ident), "Ident"; got != want {
		t.Errorf("Sprintf(%%v, Ident) = %q, want %q", got, want)
	}
}

func TestTokenFields(t *testing.T) {
	tok := Token{Kind: Ident, Text: "users"}
	if tok.Kind != Ident {
		t.Errorf("tok.Kind = %v, want Ident", tok.Kind)
	}
	if tok.Text != "users" {
		t.Errorf("tok.Text = %q, want %q", tok.Text, "users")
	}
}
