package tools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheFourToolsInAFixedOrder(t *testing.T) {
	var names []string
	for _, tool := range New(t.TempDir(), DefaultLimits(), free) {
		names = append(names, tool.Name())
		var schema struct {
			Type                 string
			Properties           map[string]struct{ Type, Description string }
			Required             []string
			AdditionalProperties *bool
		}
		if err := json.Unmarshal(tool.Schema(), &schema); err != nil {
			t.Fatalf("%s: %v", tool.Name(), err)
		}
		if schema.Type != "object" || len(schema.Required) == 0 || schema.AdditionalProperties == nil || *schema.AdditionalProperties {
			t.Errorf("%s: schema %s", tool.Name(), tool.Schema())
		}
		for field, p := range schema.Properties {
			if p.Type == "" || p.Description == "" {
				t.Errorf("%s: field %s is not described", tool.Name(), field)
			}
		}
		if tool.Description() == "" {
			t.Errorf("%s has no description", tool.Name())
		}
	}
	if got := strings.Join(names, " "); got != "read write edit bash" {
		t.Errorf("tools: %s", got)
	}
}

func TestReadNumbersLines(t *testing.T) {
	b := newBench(t, DefaultLimits())
	b.file("a.txt", "one\ntwo\nthree\n")
	if got, want := b.works("read", args{"path": "a.txt"}).Output, "1\tone\n2\ttwo\n3\tthree"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	res := b.works("read", args{"path": "a.txt", "offset": 2, "limit": 1})
	if want := "2\ttwo\n[1 more line; read again with offset 3]"; res.Output != want || res.Remaining != 1 {
		t.Errorf("got %q and %d remaining, want %q", res.Output, res.Remaining, want)
	}
}

func TestReadStopsAtTheLimits(t *testing.T) {
	lim := DefaultLimits()
	lim.ReadMaxLines = 2
	b := newBench(t, lim)
	b.file("a.txt", "1\n2\n3\n4\n5")
	if res := b.works("read", args{"path": "a.txt"}); res.Remaining != 3 || !strings.Contains(res.Output, "offset 3") {
		t.Errorf("got %+v", res)
	}

	lim = DefaultLimits()
	lim.MaxToolOutput = 20
	b = newBench(t, lim)
	b.file("a.txt", "0123456789\n0123456789\nend")
	if res := b.works("read", args{"path": "a.txt"}); res.Remaining != 2 || strings.Contains(res.Output, "2\t") {
		t.Errorf("got %+v", res)
	}
	b.file("long.txt", strings.Repeat("é", 100))
	res := b.works("read", args{"path": "long.txt"})
	if res.Remaining != 1 || !strings.Contains(res.Output, "line 1 is cut") || strings.Contains(res.Output, "\uFFFD") {
		t.Errorf("got %+v", res)
	}
}

func TestReadSaysWhatItCannotShow(t *testing.T) {
	b := newBench(t, DefaultLimits())
	b.file("dir/a", "x")
	b.file("empty", "")
	b.file("image", "\x89PNG\x00\x01")
	b.file("a", "x")
	b.refuses("read", args{"path": "none"}, CodeNotFound, "none")
	b.refuses("read", args{"path": "dir"}, CodeBadInput, "directory", "bash")
	b.refuses("read", args{"path": "a", "offset": 9}, CodeBadInput, "1 line")
	b.refuses("read", args{"path": "a", "offset": -1}, CodeBadInput, "offset")
	if got := b.works("read", args{"path": "empty"}).Output; got != "(empty file)" {
		t.Errorf("empty: %q", got)
	}
	if got := b.works("read", args{"path": "image"}).Output; !strings.Contains(got, "binary") || !strings.Contains(got, "6 bytes") {
		t.Errorf("binary: %q", got)
	}
}

func TestBadInputSaysWhatIsWrong(t *testing.T) {
	b := newBench(t, DefaultLimits())
	b.file("a", "x")
	b.refuses("read", args{}, CodeBadInput, "path")
	b.refuses("read", args{"path": ""}, CodeBadInput, "path")
	b.refuses("read", args{"path": 3}, CodeBadInput)
	b.refuses("read", args{"path": "a", "lines": 3}, CodeBadInput, "lines")
	b.refuses("write", args{"path": "a"}, CodeBadInput, "content") // would empty the file
	b.refuses("edit", args{"path": "a", "old_string": "x"}, CodeBadInput, "new_string")
	b.refuses("bash", args{"command": " "}, CodeBadInput, "command")
	for name, tool := range b.tools {
		if _, err := tool.Declare(json.RawMessage(`{`)); err == nil {
			t.Errorf("%s declared an input it cannot read", name)
		}
	}
}

func TestWrite(t *testing.T) {
	b := newBench(t, DefaultLimits())
	b.works("write", args{"path": "x/y/new.txt", "content": "hi\n"})
	if got := b.content("x/y/new.txt"); got != "hi\n" {
		t.Errorf("content %q", got)
	}
	b.works("write", args{"path": "x/y/new.txt", "content": "again\n"}) // its content is known

	b.file("old.sh", "old")
	if err := os.Chmod(filepath.Join(b.dir, "old.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	b.refuses("write", args{"path": "old.sh", "content": "new"}, CodeFileNotRead, "read")
	b.works("read", args{"path": "old.sh"})
	b.works("write", args{"path": "old.sh", "content": "new"})
	info, err := os.Stat(filepath.Join(b.dir, "old.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if b.content("old.sh") != "new" || info.Mode().Perm() != 0o755 {
		t.Errorf("content %q, mode %v", b.content("old.sh"), info.Mode())
	}
	b.refuses("write", args{"path": "x", "content": ""}, CodeBadInput, "directory")
	if left, _ := filepath.Glob(filepath.Join(b.dir, ".dcode-*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

// The write fails after the content was prepared: the file stays as it was.
func TestWriteIsAllOrNothing(t *testing.T) {
	b := newBench(t, DefaultLimits())
	b.file("d/a", "before")
	b.works("read", args{"path": "d/a"})
	dir := filepath.Join(b.dir, "d")
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	raw := json.RawMessage(`{"path":"d/a","content":"after"}`)
	res, err := b.tools["write"].Execute(t.Context(), raw, b.state)
	if err != nil || !res.IsError || strings.Contains(res.Output, b.dir) {
		t.Errorf("got %+v, %v", res, err)
	}
	if got := b.content("d/a"); got != "before" {
		t.Errorf("content %q", got)
	}
}

func TestEditNeedsAFreshRead(t *testing.T) {
	b := newBench(t, DefaultLimits())
	b.file("a", "one two")
	change := args{"path": "a", "old_string": "one", "new_string": "1"}
	b.refuses("edit", change, CodeFileNotRead, "read")
	b.works("read", args{"path": "a"})
	b.file("a", "one two three")
	b.refuses("edit", change, CodeFileChanged, "read")
	b.works("read", args{"path": "a"})
	b.works("edit", change)
	b.works("edit", args{"path": "./a", "old_string": "two", "new_string": "2"}) // its own change is known
	if got := b.content("a"); got != "1 2 three" {
		t.Errorf("content %q", got)
	}
	b.refuses("edit", args{"path": "none", "old_string": "a", "new_string": "b"}, CodeNotFound)
}

func TestEditRefusesWhatIsNotExactlyOnePlace(t *testing.T) {
	b := newBench(t, DefaultLimits())
	b.file("a", "x x\n")
	b.works("read", args{"path": "a"})
	b.refuses("edit", args{"path": "a", "old_string": "x", "new_string": "y"}, CodeAmbiguousMatch, "2", "replace_all")
	b.refuses("edit", args{"path": "a", "old_string": "z", "new_string": "y"}, CodeNoMatch, "line numbers")
	b.refuses("edit", args{"path": "a", "old_string": "x", "new_string": "x"}, CodeNoOpEdit)
	b.refuses("edit", args{"path": "a", "old_string": "", "new_string": "x"}, CodeBadInput, "old_string")
	if got := b.content("a"); got != "x x\n" {
		t.Errorf("a refused edit changed the file to %q", got)
	}
}

func TestEditReplaceAllShowsWhatChanged(t *testing.T) {
	b := newBench(t, DefaultLimits())
	b.file("a", "one\nkeep\none and one\nlast one")
	b.works("read", args{"path": "a"})
	got := b.works("edit", args{"path": "a", "old_string": "one", "new_string": "1\n2", "replace_all": true}).Output
	want := `replaced 4 occurrences in a
@@ line 1
-one
+1
+2
@@ line 3
-one and one
+1
+2 and 1
+2
@@ line 4
-last one
+last 1
+2`
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}

	b.file("b", "one\ntwo")
	b.works("read", args{"path": "b"})
	if got := b.works("edit", args{"path": "b", "old_string": "one", "new_string": "1", "replace_all": true}).Output; got != "replaced 1 occurrence in b" {
		t.Errorf("one occurrence: %q", got)
	}
}

func TestEditDiffHasALimit(t *testing.T) {
	lim := DefaultLimits()
	lim.DiffMaxLines = 4
	b := newBench(t, lim)
	b.file("a", strings.Repeat("x\n", 5))
	b.works("read", args{"path": "a"})
	res := b.works("edit", args{"path": "a", "old_string": "x", "new_string": "y", "replace_all": true})
	if res.Remaining != 11 || !strings.Contains(res.Output, "11 more diff lines") {
		t.Errorf("got %+v", res)
	}
}

func TestDeclareSaysThePathsAndTouchesNothing(t *testing.T) {
	b := newBench(t, DefaultLimits())
	b.file("a", "x")
	for name, in := range map[string]string{
		"read":  `{"path":"a"}`,
		"write": `{"path":"new/b","content":"x"}`,
		"edit":  `{"path":"a","old_string":"x","new_string":"y"}`,
	} {
		req, err := b.tools[name].Declare(json.RawMessage(in))
		if err != nil {
			t.Fatal(err)
		}
		if req.Tool != name || len(req.Paths) != 1 || req.Paths[0].Write != (name != "read") || req.Command != "" {
			t.Errorf("%s declared %+v", name, req)
		}
	}
	req, err := b.tools["bash"].Declare(json.RawMessage(`{"command":"touch c"}`))
	if err != nil || req.Command != "touch c" {
		t.Errorf("bash declared %+v, %v", req, err)
	}
	if found, _ := filepath.Glob(filepath.Join(b.dir, "*")); len(found) != 1 {
		t.Errorf("Declare left %v", found)
	}
	if got := b.content("a"); got != "x" {
		t.Errorf("Declare changed a to %q", got)
	}
}

// The policy refuses these before a tool runs. The tools refuse them too, so a
// link that changes in between does not open the way out.
func TestFilesOutsideTheWorkspaceAreOutOfReach(t *testing.T) {
	b := newBench(t, DefaultLimits())
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte("hidden"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(b.dir, "link")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{secret, "link", "../x"} {
		if res := b.run("read", args{"path": path}); !res.IsError || strings.Contains(res.Output, "hidden") {
			t.Errorf("read %s: %+v", path, res)
		}
		if res := b.run("write", args{"path": path, "content": "x"}); !res.IsError {
			t.Errorf("wrote %s", path)
		}
	}
}

func TestStateRemembersTheMessageOfARead(t *testing.T) {
	b := newBench(t, DefaultLimits())
	b.file("a", "x")
	b.state.AtMessage(7)
	b.works("read", args{"path": "a"})
	if got := b.state.files["a"].readAt; got != 7 {
		t.Errorf("read at message %d", got)
	}
}

// What write replaces is gone, so the model has to have seen all of it.
func TestWriteNeedsTheWholeFileRead(t *testing.T) {
	b := newBench(t, DefaultLimits())
	b.file("a", "1\n2\n3\n4\n")
	b.works("read", args{"path": "a", "limit": 2})
	b.refuses("write", args{"path": "a", "content": "x"}, CodeFileNotRead, "part", "edit")
	b.works("read", args{"path": "a", "offset": 4})
	b.refuses("write", args{"path": "a", "content": "x"}, CodeFileNotRead, "part")
	b.works("edit", args{"path": "a", "old_string": "4", "new_string": "four"}) // shows only the place it changes
	b.refuses("write", args{"path": "a", "content": "x"}, CodeFileNotRead, "part")
	b.works("read", args{"path": "a", "limit": 2})
	b.works("read", args{"path": "a", "offset": 3})
	b.works("write", args{"path": "a", "content": "x"})
	b.works("edit", args{"path": "a", "old_string": "x", "new_string": "y"})
	b.works("write", args{"path": "a", "content": "z"})

	lim := DefaultLimits()
	lim.MaxToolOutput = 20
	b = newBench(t, lim)
	b.file("long", strings.Repeat("a", 100))
	b.works("read", args{"path": "long"})
	b.refuses("write", args{"path": "long", "content": "x"}, CodeFileNotRead, "part")
}

// The screen shows path, so nothing else may be taken for it.
func TestAFieldInAnotherCaseIsNotTheField(t *testing.T) {
	b := newBench(t, DefaultLimits())
	for _, name := range []string{"Path", "PATH"} {
		b.refuses("write", args{"path": "a", name: "b", "content": "x"}, CodeBadInput, name)
	}
	b.refuses("bash", args{"command": "ls", "timeout_\u017feconds": 1}, CodeBadInput, "unknown field")
}

// A file outside the workspace can have, from the root, the name of one in it.
func TestOutsideIsAnotherFile(t *testing.T) {
	outside, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(outside, "a.txt")
	b := newBench(t, DefaultLimits())
	b.file(strings.TrimPrefix(path, "/"), "same")
	if err := os.WriteFile(path, []byte("same"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := b.run("read", args{"path": path}); !r.IsError {
		t.Error("read outside with nobody allowing it")
	}
	b.state.Reach(path)
	if r := b.run("read", args{"path": filepath.Join(outside, "b.txt")}); !r.IsError || !strings.Contains(r.Output, "outside") {
		t.Errorf("a yes for one file opened another: %+v", r)
	}
	if r := b.run("read", args{"path": strings.TrimPrefix(path, "/")}); r.IsError {
		t.Error(r.Output)
	}
	edit := args{"path": path, "old_string": "same", "new_string": "new"}
	if r := b.run("edit", edit); !r.IsError || !strings.Contains(r.Output, path+" was not read") {
		t.Errorf("reading one file counted for another: %+v", r)
	}
	b.run("read", args{"path": path})
	if r := b.run("edit", edit); r.IsError || !strings.Contains(r.Output, " in "+path) {
		t.Errorf("%+v", r)
	}
	if got, _ := os.ReadFile(path); string(got) != "new" {
		t.Errorf("left %q", got)
	}
}
