package behavior

import (
	"flag"
	"os"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func TestThePromptOfASession(t *testing.T) {
	for family, boundary := range map[string]string{
		"claude": Boundary("workspace-write"), "other": Boundary("workspace-write"), "plan": Boundary("read-only"), "auto": Boundary("full-access"),
	} {
		got, err := Build(Prompt{Doctrine: Default(), Boundary: boundary}, FormulationFor(family))
		if err != nil {
			t.Fatal(err)
		}
		golden := "testdata/" + family + ".golden"
		if *update {
			if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(golden)
		if err != nil {
			t.Fatal(err)
		}
		if got != string(want) {
			t.Errorf("the %s prompt changed:\n%s", family, got)
		}
		// It is paid for in every call, so growing it has to be a decision.
		if words := len(strings.Fields(got)); words > 350 {
			t.Errorf("the %s prompt has %d words", family, words)
		}
	}
}

func TestBuildKeepsTheOrderAndTheRules(t *testing.T) {
	p := Prompt{Doctrine: Doctrine{Identity: "IDENTITY", ToolPolicy: "TOOLS", Safety: "SAFETY", Style: "STYLE"}, Boundary: "BOUNDARY"}
	for _, family := range []string{"claude", "", "unknown"} {
		got, err := Build(p, FormulationFor(family))
		if err != nil {
			t.Fatal(err)
		}
		at := -1
		for _, part := range []string{"IDENTITY", "TOOLS", "SAFETY", "BOUNDARY", "STYLE"} {
			next := strings.Index(got, part)
			if next <= at {
				t.Errorf("family %q: %s is out of place in %q", family, part, got)
			}
			at = next
		}
	}
	got, err := Build(p, nil)
	if want, _ := Build(p, FormulationFor("")); err != nil || got != want {
		t.Errorf("no formulation gave %q, %v", got, err)
	}
}

func TestBuildFailsWithoutWhatItCannotDoWithout(t *testing.T) {
	full := Prompt{Doctrine: Default(), Boundary: Boundary("workspace-write")}
	for name, change := range map[string]func(*Prompt){
		"identity": func(p *Prompt) { p.Doctrine.Identity = "" },
		"safety":   func(p *Prompt) { p.Doctrine.Safety = " " },
		"boundary": func(p *Prompt) { p.Boundary = "" },
	} {
		p := full
		change(&p)
		if got, err := Build(p, nil); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("without %s: %q, %v", name, got, err)
		}
	}
}

func TestAnEmptySectionLeavesNoTrace(t *testing.T) {
	p := Prompt{Doctrine: Default(), Boundary: Boundary("workspace-write")}
	p.Doctrine.Style = ""
	got, err := Build(p, FormulationFor("other"))
	if err != nil || strings.Contains(got, "Style") {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestFormulationSaysItsFamily(t *testing.T) {
	for _, family := range []string{"claude", "other"} {
		if got := FormulationFor(family).Family(); got != family {
			t.Errorf("%s says %s", family, got)
		}
	}
}
