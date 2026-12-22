package memory

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const byHand = "# Memory\n\n## gotcha: make test needs go generate\n<!-- aprendido em 2026-08-18 · commit a2c6e69 -->\n\n`make test` fails.\n\nRun go generate.\n" +
	"\n## idea: not a type\n\nlost?\n\n## convention: tabs\r\n\n## decision: keep -race\n<!-- a comment of a person -->\nWe talked about it.\n"

func TestParse(t *testing.T) {
	entries, bad := Parse(byHand)
	want := []Entry{
		{Type: Gotcha, Subject: "make test needs go generate", Body: "`make test` fails.\n\nRun go generate.", Date: "2026-08-18", Commit: "a2c6e69"},
		{Type: Convention, Subject: "tabs"},
		{Type: Decision, Subject: "keep -race", Body: "<!-- a comment of a person -->\nWe talked about it."},
	}
	if !reflect.DeepEqual(entries, want) || !reflect.DeepEqual(bad, []int{10}) {
		t.Errorf("got %+v, bad %v", entries, bad)
	}
	if entries, bad = Parse("some prose\n\n## gotcha:  \n"); entries != nil || !reflect.DeepEqual(bad, []int{1, 3}) {
		t.Errorf("got %+v, bad %v", entries, bad)
	}
}

func TestWhatIsWrittenIsWhatIsRead(t *testing.T) {
	for _, e := range []Entry{
		{Type: Gotcha, Subject: "a: b", Body: "one\n\n### two", Date: "2026-12-22", Commit: "abcdef1"},
		{Type: Decision, Subject: "no repository", Body: "x", Date: "2026-12-22"},
	} {
		got, bad := Parse(e.String() + "\n" + e.String())
		if !reflect.DeepEqual(got, []Entry{e, e}) || bad != nil {
			t.Errorf("got %+v, bad %v", got, bad)
		}
	}
	e := Entry{Type: Gotcha, Subject: "s", Body: "b", Date: "2026-08-18", Commit: "a2c6e69"}
	if got := e.String(); got != "## gotcha: s\n<!-- aprendido em 2026-08-18 · commit a2c6e69 -->\n\nb\n" {
		t.Errorf("got %q", got)
	}
}

func TestRenderKeepsTheNewestAndSaysWhatItCut(t *testing.T) {
	all := []Entry{{Type: Gotcha, Subject: "first"}, {Type: Gotcha, Subject: "second", Commit: "abcdef1", Date: "2026-01-02"}, {Type: Gotcha, Subject: "third"}}
	got := Render(all, []int{4, 9}, map[string]bool{"abcdef1": true}, 2)
	at := -1
	for _, part := range []string{Path, "1 older note", "lines 4, 9", "second", "abcdef1, which is no longer", "third"} {
		next := strings.Index(got, part)
		if next <= at {
			t.Errorf("%q is out of place in %s", part, got)
		}
		at = next
	}
	if strings.Contains(got, "first") {
		t.Errorf("the oldest stayed: %s", got)
	}
	if got := Render(all, nil, nil, 3); strings.Contains(got, "older") || strings.Contains(got, "no longer") || strings.Contains(got, "left out") {
		t.Errorf("says that something is wrong: %s", got)
	}
	if got := Render(nil, nil, nil, 3); got != "" {
		t.Errorf("no notes gave %q", got)
	}
	if got := Render(nil, []int{1}, nil, 3); !strings.Contains(got, "line 1 ") {
		t.Errorf("a file with nothing right is silent: %q", got)
	}
	long := strings.Repeat("a", maxShown*2/3)
	got = Render([]Entry{{Type: Gotcha, Subject: "old", Body: long}, {Type: Gotcha, Subject: "new", Body: long}}, nil, nil, 3)
	if strings.Contains(got, "## gotcha: old") || !strings.Contains(got, "## gotcha: new") || !strings.Contains(got, "1 older note") {
		t.Error("notes that do not fit are not cut, or the cut is not said")
	}
}

func repo(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".dcode"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, Path), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadMarksWhatWasTrueInACommitThatIsGone(t *testing.T) {
	dir := t.TempDir()
	if text, commit, err := Load(t.Context(), dir, 5); text != "" || commit != "" || err != nil {
		t.Errorf("an empty directory: %q, %q, %v", text, commit, err)
	}
	repo(t, dir, "init", "-q")
	if _, commit, err := Load(t.Context(), dir, 5); commit != "" || err != nil {
		t.Errorf("no commits: %q, %v", commit, err)
	}
	repo(t, dir, "commit", "-q", "--allow-empty", "-m", "x")
	head := repo(t, dir, "rev-parse", "--short", "HEAD")
	here, gone := Entry{Type: Gotcha, Subject: "here", Commit: head, Date: "2026-01-01"}, Entry{Type: Gotcha, Subject: "gone", Commit: "0123456789", Date: "2026-01-01"}
	content := here.String() + "\n" + gone.String()
	write(t, dir, content)
	text, commit, err := Load(t.Context(), dir, 5)
	if err != nil || commit != head {
		t.Fatalf("%q, %v", commit, err)
	}
	if strings.Count(text, "no longer") != 1 || !strings.Contains(text, "0123456789, which is no longer") {
		t.Errorf("got %s", text)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, Path)); string(data) != content {
		t.Error("reading changed the file")
	}
}

func TestLoadDoesNotGuessWithoutARepository(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, Entry{Type: Gotcha, Subject: "s", Commit: "0123456789", Date: "2026-01-01"}.String())
	if text, _, err := Load(t.Context(), dir, 5); err != nil || strings.Contains(text, "no longer") || !strings.Contains(text, "gotcha: s") {
		t.Errorf("got %q, %v", text, err)
	}
}

func TestAMemoryThatCannotBeReadIsAnError(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, Path), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{dir, filepath.Join(dir, "missing")} {
		if _, _, err := Load(t.Context(), d, 5); err == nil || !strings.Contains(err.Error(), "DCODE_MEMORY_ENABLED") {
			t.Errorf("%v", err)
		}
	}
}
