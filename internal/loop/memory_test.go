package loop

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aguinelo/dcode/internal/behavior"
	"github.com/aguinelo/dcode/internal/memory"
	"github.com/aguinelo/dcode/internal/provider"
)

func remembering(entries int) Config {
	return Config{MemoryEntries: entries, Instructions: func(string) ([]behavior.Instruction, error) {
		return []behavior.Instruction{{Source: behavior.SourceUser, File: "AGENTS.md", Text: "A PERSON SAID"}}, nil
	}}
}

func TestLoop_TheNextSessionKnows(t *testing.T) {
	s := &script{answers: [][]provider.StreamEvent{
		answer(calls("c1", "remember", in{"type": "gotcha", "subject": "generate first", "body": "Run go generate."}), done("one")),
		answer(done("two")), answer(done("three")), answer(done("four")),
	}}
	b := newBenchWith(t, s, remembering(5))
	for _, r := range results(t, b.turn("a")) {
		if !r.OK {
			t.Fatalf("failed: %+v", r)
		}
	}
	b.turn("b")
	for i, r := range s.requests {
		if strings.Contains(r.Messages[0].Text, "generate first") {
			t.Errorf("request %d of the session that took the note starts with it", i)
		}
	}
	b.another()
	b.turn("c")
	system := s.requests[3].Messages[0].Text
	learned, person := strings.Index(system, "generate first"), strings.Index(system, "A PERSON SAID")
	if learned < 0 || person < learned {
		t.Errorf("the note is at %d and the person's rule at %d", learned, person)
	}
}

func TestLoop_WithMemoryOffNothingSpeaksOfIt(t *testing.T) {
	b := newBenchWith(t, &script{answers: [][]provider.StreamEvent{answer(calls("c1", "remember", in{"type": "gotcha", "subject": "s", "body": "b"}), done("one")), answer(done("two"))}}, Config{})
	if err := os.Mkdir(filepath.Join(b.workspace, ".dcode"), 0o755); err != nil {
		t.Fatal(err)
	}
	b.write(memory.Path, "## gotcha: known\n")
	if r := results(t, b.turn("a")); len(r) != 1 || r[0].OK {
		t.Errorf("the tool works: %+v", r)
	}
	first := b.script.requests[0]
	if len(first.Tools) != 4 || strings.Contains(first.Messages[0].Text, "known") || strings.Contains(first.Messages[0].Text, "memory") {
		t.Errorf("%d tools, %s", len(first.Tools), first.Messages[0].Text)
	}
	if data, _ := os.ReadFile(filepath.Join(b.workspace, memory.Path)); string(data) != "## gotcha: known\n" {
		t.Errorf("the file has %q", data)
	}
}

func TestLoop_ANoteHasTheCommitTheSessionStartedAt(t *testing.T) {
	b := newBenchWith(t, &script{answers: [][]provider.StreamEvent{
		answer(done("one")),
		answer(calls("c1", "remember", in{"type": "gotcha", "subject": "s", "body": "b"}), done("two")), answer(done("three")),
	}}, remembering(5))
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", b.workspace, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("commit", "-q", "--allow-empty", "-m", "first")
	start := git("rev-parse", "--short", "HEAD")
	b.turn("a")
	git("commit", "-q", "--allow-empty", "-m", "second")
	b.turn("b")
	data, err := os.ReadFile(filepath.Join(b.workspace, memory.Path))
	if err != nil || !strings.Contains(string(data), "commit "+start+" -->") {
		t.Errorf("started at %s; the file has %q, %v", start, data, err)
	}
}
