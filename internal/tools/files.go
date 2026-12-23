package tools

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/aguinelo/dcode/internal/policy"
)

// declare resolves the one path of a file tool.
func declare(tool, workspace, path string, write bool) (policy.Request, error) {
	a, err := policy.Resolve(workspace, path)
	if err != nil {
		return policy.Request{}, &ToolError{Tool: tool, Code: CodeBadInput, Reason: "path: " + err.Error()}
	}
	a.Write = write
	return policy.Request{Tool: tool, Paths: []policy.Access{a}}, nil
}

// open finds path again and opens the workspace so that nothing outside it can
// be reached, whatever happened to the links since the policy looked. A file
// outside is opened only if it is the one a person allowed.
func open(tool, workspace, path string, s *State) (*place, error) {
	req, err := declare(tool, workspace, path, false)
	if err != nil {
		return nil, err
	}
	f, in := &place{rel: req.Paths[0].Rel, name: req.Paths[0].Rel}, workspace
	if f.rel == "" {
		if f.name = req.Paths[0].Path; s.reach() != f.name {
			return nil, &ToolError{Tool: tool, Code: CodeDenied, Reason: "the path is outside the workspace"}
		}
		in, f.rel = "/", strings.TrimPrefix(f.name, "/")
	}
	f.Root, err = os.OpenRoot(in)
	return f, err
}

// place is a file and the directory that nothing done to it leaves.
type place struct {
	*os.Root
	rel  string // from the directory
	name string // for the model and for the state: absolute if outside the workspace
}

// load reads a file whole.
func load(tool string, f *place) (string, fs.FileMode, error) {
	info, err := f.Stat(f.rel)
	if errors.Is(err, fs.ErrNotExist) {
		return "", 0, &ToolError{Tool: tool, Code: CodeNotFound, Reason: "there is no file " + f.name, Hint: "Look for the right path with bash, for example with ls or git ls-files"}
	}
	if err != nil {
		return "", 0, err
	}
	if info.IsDir() {
		return "", 0, &ToolError{Tool: tool, Code: CodeBadInput, Reason: f.name + " is a directory", Hint: "List it with bash and ls, then name a file"}
	}
	if !info.Mode().IsRegular() {
		return "", 0, &ToolError{Tool: tool, Code: CodeBadInput, Reason: f.name + " is not a regular file"}
	}
	data, err := f.ReadFile(f.rel)
	return string(data), info.Mode().Perm(), err
}

// replace puts content in place of a file in one step, so a failure in the
// middle leaves the old one.
func replace(to *place, content string, mode fs.FileMode) error {
	temp := filepath.Join(filepath.Dir(to.rel), ".dcode-"+rand.Text())
	f, err := to.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(content)
	if err == nil {
		err = f.Chmod(mode)
	}
	if err = errors.Join(err, f.Close()); err == nil {
		err = to.Rename(temp, to.rel)
	}
	if err != nil {
		return errors.Join(err, to.Remove(temp))
	}
	return nil
}

type readTool struct {
	workspace string
	lim       Limits
}

// ReadInput is the input of read.
type ReadInput struct {
	Path   string `json:"path"`
	Offset int    `json:"offset,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

func (readTool) Name() string { return "read" }

func (t readTool) Description() string {
	return fmt.Sprintf("Read a text file of the workspace. Each line comes with its number and a tab before it; those are not part of the file. Returns up to %d lines and says how many are left.", t.lim.ReadMaxLines)
}

func (readTool) Schema() json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{"path":{"type":"string","description":"File to read, relative to the workspace"},"offset":{"type":"integer","description":"First line to return, counting from 1"},"limit":{"type":"integer","description":"How many lines to return at most"}},"required":["path"],"additionalProperties":false}`)
}

func (t readTool) Declare(input json.RawMessage) (policy.Request, error) {
	var in ReadInput
	if err := decode("read", input, &in, "path"); err != nil {
		return policy.Request{}, err
	}
	return declare("read", t.workspace, in.Path, false)
}

func (t readTool) Execute(_ context.Context, input json.RawMessage, s *State) (Result, error) {
	var in ReadInput
	if err := decode("read", input, &in, "path"); err != nil {
		return Failed(err), nil
	}
	if in.Offset < 0 || in.Limit < 0 {
		return Failed(&ToolError{Tool: "read", Code: CodeBadInput, Reason: "offset and limit cannot be negative"}), nil
	}
	f, err := open("read", t.workspace, in.Path, s)
	if err != nil {
		return Failed(err), nil
	}
	defer f.Close()
	content, _, err := load("read", f)
	if err != nil {
		return Failed(err), nil
	}
	if content == "" {
		s.MarkRead(f.name, content, s.message())
		return Result{Output: "(empty file)"}, nil
	}
	if strings.ContainsRune(content, 0) || !utf8.ValidString(content) {
		return Result{Output: fmt.Sprintf("%s is a binary file of %s; its content is not shown", f.name, count(len(content), "byte", "bytes"))}, nil
	}

	lines := strings.Split(strings.TrimSuffix(content, "\n"), "\n")
	first := max(in.Offset, 1) - 1
	if first >= len(lines) {
		return Failed(&ToolError{Tool: "read", Code: CodeBadInput, Reason: fmt.Sprintf("offset %d is past the end: %s has %s", in.Offset, f.name, count(len(lines), "line", "lines"))}), nil
	}
	limit := t.lim.ReadMaxLines
	if in.Limit > 0 {
		limit = min(limit, in.Limit)
	}
	var out strings.Builder
	next := first
	for ; next < len(lines) && next-first < limit; next++ {
		line := fmt.Sprintf("%d\t%s\n", next+1, lines[next])
		if out.Len()+len(line) > t.lim.MaxToolOutput {
			if next == first {
				s.MarkPart(f.name, content, first, first, len(lines), s.message())
				kept := whole(line, t.lim.MaxToolOutput)
				left := len(lines) - first
				return Result{
					Output:    fmt.Sprintf("%s\n[line %d is cut, it has %d bytes; use bash to see a part of it]", kept, first+1, len(lines[first])),
					Truncated: true, Remaining: left,
				}, nil
			}
			break
		}
		out.WriteString(line)
	}
	s.MarkPart(f.name, content, first, next, len(lines), s.message())
	left := len(lines) - next
	if left > 0 {
		fmt.Fprintf(&out, "[%s; read again with offset %d]", count(left, "more line", "more lines"), next+1)
	}
	return Result{Output: strings.TrimSuffix(out.String(), "\n"), Truncated: left > 0, Remaining: left}, nil
}

// whole cuts s to at most n bytes without splitting a character.
func whole(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

type writeTool struct {
	workspace string
	lim       Limits
}

// WriteInput is the input of write.
type WriteInput struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

func (writeTool) Name() string { return "write" }

func (writeTool) Description() string {
	return "Create a file, or replace the whole content of one that was read in this session, all of it. Missing directories are created. To change part of a file, use edit."
}

func (writeTool) Schema() json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{"path":{"type":"string","description":"File to write, relative to the workspace"},"content":{"type":"string","description":"The whole content of the file"}},"required":["path","content"],"additionalProperties":false}`)
}

func (t writeTool) Declare(input json.RawMessage) (policy.Request, error) {
	var in WriteInput
	if err := decode("write", input, &in, "path", "content"); err != nil {
		return policy.Request{}, err
	}
	return declare("write", t.workspace, in.Path, true)
}

func (t writeTool) Execute(_ context.Context, input json.RawMessage, s *State) (Result, error) {
	var in WriteInput
	if err := decode("write", input, &in, "path", "content"); err != nil {
		return Failed(err), nil
	}
	f, err := open("write", t.workspace, in.Path, s)
	if err != nil {
		return Failed(err), nil
	}
	defer f.Close()

	did, mode := "wrote", fs.FileMode(0o644)
	current, had, err := load("write", f)
	var missing *ToolError
	switch {
	case errors.As(err, &missing) && missing.Code == CodeNotFound:
		did = "created"
		if err := f.MkdirAll(filepath.Dir(f.rel), 0o755); err != nil {
			return Failed(err), nil
		}
	case err != nil:
		return Failed(err), nil
	default:
		if no := s.CheckReplaceable(f.name, current); no != nil {
			return Failed(no), nil
		}
		mode = had
	}
	if err := replace(f, in.Content, mode); err != nil {
		return Failed(err), nil
	}
	s.MarkRead(f.name, in.Content, s.message())
	return Result{Output: fmt.Sprintf("%s %s", did, f.name)}, nil
}
