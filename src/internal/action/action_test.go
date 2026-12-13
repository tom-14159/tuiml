package action

import (
	"fmt"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		in       string
		actions  string
		problems int
	}{
		{"open(#d)", "[open(#d)]", 0},
		{" close ( ) ; focus( #name ) ;", "[close() focus(#name)]", 0},
		{"close(#d)", "[close(#d)]", 0},
		{"", "[]", 0},
		{"toggle(#x); open(#d)", "[open(#d)]", 1},
		{"open()", "[]", 1},
		{"focus(name)", "[]", 1},
		{"open(#a b)", "[]", 1},
		{"close", "[]", 1},
		{"close(); quit()", "[close() quit()]", 0},
		{"quit(#x)", "[]", 1},
	}
	for _, tt := range tests {
		actions, problems := Parse(tt.in)
		if got := fmt.Sprint(actions); got != tt.actions || len(problems) != tt.problems {
			t.Errorf("Parse(%q) = %s, %q; want %s, %d problems", tt.in, got, problems, tt.actions, tt.problems)
		}
	}
}
