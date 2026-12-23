package policy

import (
	"slices"
	"testing"
)

func TestModes(t *testing.T) {
	if got := Modes(); !slices.Equal(got, []string{"plan", "assist", "auto"}) {
		t.Errorf("modes %q", got)
	}
	for name, want := range map[string]Pair{
		"plan": {ModeReadOnly, PolicyNever}, "assist": {ModeWorkspaceWrite, PolicyOnRequest}, "auto": {ModeFullAccess, PolicyOnRequest},
	} {
		if got, ok := Named(name); !ok || got != want || got.Name() != name || !got.Valid() {
			t.Errorf("%s: %+v, %v", name, got, ok)
		}
	}
	if _, ok := Named("Plan"); ok {
		t.Error("a mode that does not exist")
	}
	if p := (Pair{ModeReadOnly, PolicyOnRequest}); p.Name() != "" || !p.Valid() {
		t.Errorf("a pair with no name is called %q", p.Name())
	}
	for _, p := range []Pair{{}, {ModeReadOnly, "x"}, {"x", PolicyNever}} {
		if p.Valid() {
			t.Errorf("%+v is valid", p)
		}
	}
}
