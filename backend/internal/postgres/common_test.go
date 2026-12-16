package postgres

import "testing"

func TestOptionalProblemLetter(t *testing.T) {
	if got := optionalProblemLetter(nil); got != nil {
		t.Errorf("no linked problem: got %q, want nil", *got)
	}
	for ordinal, want := range map[int32]string{1: "A", 26: "Z", 27: "AA"} {
		got := optionalProblemLetter(&ordinal)
		if got == nil {
			t.Errorf("ordinal %d: got nil, want %q", ordinal, want)
		} else if *got != want {
			t.Errorf("ordinal %d: got %q, want %q", ordinal, *got, want)
		}
	}
}
