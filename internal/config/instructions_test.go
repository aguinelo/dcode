package config

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/aguinelo/dcode/internal/behavior"
)

// tree writes files under a new directory and returns it.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func found(t *testing.T, user, workspace string) string {
	t.Helper()
	all, err := Instructions(env(map[string]string{"DCODE_CONFIG_DIR": user}), workspace)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, i := range all {
		got = append(got, string(i.Source)+" "+i.File+"="+i.Text)
	}
	return strings.Join(got, "; ")
}

func TestInstructionsGoFromTheWeakestToTheStrongest(t *testing.T) {
	files := func(who string) map[string]string {
		return map[string]string{"DCODE.md": who + "3", "AGENTS.md": who + "2\n", "CLAUDE.md": who + "1"}
	}
	const want = "user CLAUDE.md=u1; user AGENTS.md=u2; user DCODE.md=u3; project CLAUDE.md=p1; project AGENTS.md=p2; project DCODE.md=p3"
	if got := found(t, tree(t, files("u")), tree(t, files("p"))); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestInstructionsAreOptional(t *testing.T) {
	if got := found(t, filepath.Join(t.TempDir(), "missing"), tree(t, map[string]string{"AGENTS.md": " \n"})); got != "" {
		t.Errorf("got %s", got)
	}
}

func TestTheSameTextIsSaidOnce(t *testing.T) {
	workspace := tree(t, map[string]string{"AGENTS.md": "rules"})
	if err := os.Symlink("AGENTS.md", filepath.Join(workspace, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	if got := found(t, t.TempDir(), workspace); got != "project AGENTS.md=rules" {
		t.Errorf("got %s", got)
	}
}

func TestInstructionsStayInsideTheWorkspace(t *testing.T) {
	outer := tree(t, map[string]string{"AGENTS.md": "above", "project/x": ""})
	workspace := filepath.Join(outer, "project")
	if got := found(t, t.TempDir(), workspace); got != "" {
		t.Errorf("read above the workspace: %s", got)
	}
	if err := os.Symlink("../AGENTS.md", filepath.Join(workspace, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	refused(t, t.TempDir(), workspace, "AGENTS.md: it is a link")
}

// refused checks that the error names the file, and says how to go on.
func refused(t *testing.T, user, workspace, name string) {
	t.Helper()
	got, err := Instructions(env(map[string]string{"DCODE_CONFIG_DIR": user}), workspace)
	if err == nil {
		t.Fatalf("got %v", got)
	}
	for _, want := range []string{name, "DCODE_BEHAVIOR_INSTRUCTIONS_ENABLED"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q does not say %s", err, want)
		}
	}
	if strings.Contains(err.Error(), "above") {
		t.Errorf("%q shows what is in the file", err)
	}
}

func TestAnInstructionFileThatCannotBeUsedIsAnError(t *testing.T) {
	for name, make := range map[string]func(path string) error{
		"directory": func(p string) error { return os.Mkdir(p, 0o700) },
		"pipe":      func(p string) error { return syscall.Mkfifo(p, 0o600) },
		"dangling":  func(p string) error { return os.Symlink("nowhere", p) },
		"too long":  func(p string) error { return os.WriteFile(p, []byte(strings.Repeat("a", 64<<10+1)), 0o600) },
		"not text":  func(p string) error { return os.WriteFile(p, []byte("a\xff"), 0o600) },
	} {
		t.Run(name, func(t *testing.T) {
			for _, user := range []bool{true, false} {
				dirs := []string{t.TempDir(), t.TempDir()}
				bad := dirs[1]
				if user {
					bad = dirs[0]
				}
				path := filepath.Join(bad, "DCODE.md")
				if err := make(path); err != nil {
					t.Fatal(err)
				}
				refused(t, dirs[0], dirs[1], path)
			}
		})
	}
	refused(t, t.TempDir(), filepath.Join(t.TempDir(), "gone"), "gone")
}

func TestInstructionsAreNotCut(t *testing.T) {
	long := strings.Repeat("a", 64<<10)
	all, err := Instructions(env(map[string]string{"DCODE_CONFIG_DIR": t.TempDir()}), tree(t, map[string]string{"AGENTS.md": long}))
	if err != nil || len(all) != 1 || all[0] != (behavior.Instruction{Source: behavior.SourceProject, File: "AGENTS.md", Text: long}) {
		t.Errorf("%d instructions, %v", len(all), err)
	}
}

func TestASwitchIsTrueOrFalse(t *testing.T) {
	for _, c := range []struct {
		file, variable string
		want           bool
		wrong          string
	}{
		{want: true},
		{file: "false # why", want: false},
		{file: `"false"`, want: false},
		{file: "false", variable: "true", want: true},
		{variable: "maybe", wrong: "DCODE_BEHAVIOR_INSTRUCTIONS_ENABLED"},
		{file: `"maybe"`, wrong: "config.toml"},
	} {
		content := ""
		if c.file != "" {
			content = "[behavior]\ninstructions_enabled = " + c.file + "\n"
		}
		r, err := Load(with(t, content, map[string]string{"DCODE_BEHAVIOR_INSTRUCTIONS_ENABLED": c.variable}))
		if err != nil {
			t.Fatal(err)
		}
		got, err := r.Bool(BehaviorInstructions, true)
		if c.wrong != "" {
			if err == nil || !strings.Contains(err.Error(), c.wrong) || !strings.Contains(err.Error(), "maybe") {
				t.Errorf("%+v: %v", c, err)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%+v: %v, %v", c, got, err)
		}
	}
}

func TestANumberHasToBeOne(t *testing.T) {
	for _, c := range []struct {
		file, variable string
		want           int
		wrong          bool
	}{{want: 40}, {file: "7", want: 7}, {file: "7", variable: "8", want: 8}, {variable: "0", wrong: true}, {variable: "12abc", wrong: true}, {variable: "-1", wrong: true}} {
		content := ""
		if c.file != "" {
			content = "[memory]\nmax_entries = " + c.file + "\n"
		}
		r, err := Load(with(t, content, map[string]string{"DCODE_MEMORY_MAX_ENTRIES": c.variable}))
		if err != nil {
			t.Fatal(err)
		}
		got, err := r.Count(MemoryMaxEntries, 40)
		if c.wrong != (err != nil) || !c.wrong && got != c.want || c.wrong && !strings.Contains(err.Error(), "DCODE_MEMORY_MAX_ENTRIES") {
			t.Errorf("%+v: %d, %v", c, got, err)
		}
	}
}
