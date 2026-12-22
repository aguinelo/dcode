package protocol

import "testing"

func TestVerdict_Valid(t *testing.T) {
	for v, want := range map[Verdict]bool{VerdictSolved: true, VerdictFixed: true, VerdictAbandoned: true, "": false, "Solved": false} {
		if v.Valid() != want {
			t.Errorf("%q: %v", v, !want)
		}
	}
}
