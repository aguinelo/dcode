package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/aguinelo/dcode/internal/policy"
)

type editTool struct {
	workspace string
	lim       Limits
}

// EditInput is the input of edit.
type EditInput struct {
	Path       string `json:"path"`
	OldString  string `json:"old_string"`
	NewString  string `json:"new_string"`
	ReplaceAll bool   `json:"replace_all,omitempty"`
}

func (editTool) Name() string { return "edit" }

func (editTool) Description() string {
	return "Replace a piece of text in a file that was read in this session. old_string has to match the file exactly, spaces and line breaks included, and appear once; add lines around it to make it unique, or set replace_all."
}

func (editTool) Schema() json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{"path":{"type":"string","description":"File to change, relative to the workspace"},"old_string":{"type":"string","description":"The exact text to replace, without the line numbers that read shows"},"new_string":{"type":"string","description":"The text to put in its place"},"replace_all":{"type":"boolean","description":"Replace every occurrence instead of exactly one"}},"required":["path","old_string","new_string"],"additionalProperties":false}`)
}

func (t editTool) Declare(input json.RawMessage) (policy.Request, error) {
	var in EditInput
	if err := decode("edit", input, &in, "path", "old_string", "new_string"); err != nil {
		return policy.Request{}, err
	}
	return declare("edit", t.workspace, in.Path, true)
}

func (t editTool) Execute(_ context.Context, input json.RawMessage, s *State) (Result, error) {
	var in EditInput
	if err := decode("edit", input, &in, "path", "old_string", "new_string"); err != nil {
		return Failed(err), nil
	}
	refuse := func(code, reason, hint string) (Result, error) {
		return Failed(&ToolError{Tool: "edit", Code: code, Reason: reason, Hint: hint}), nil
	}
	root, rel, err := open("edit", t.workspace, in.Path)
	if err != nil {
		return Failed(err), nil
	}
	defer root.Close()
	content, mode, err := load("edit", root, rel)
	if err != nil {
		return Failed(err), nil
	}
	if no := s.CheckEditable(rel, content); no != nil {
		return Failed(no), nil
	}
	if in.OldString == "" {
		return refuse(CodeBadInput, "old_string is empty", "Give the text to replace; to fill an empty file, use write")
	}
	if in.OldString == in.NewString {
		return refuse(CodeNoOpEdit, "old_string and new_string are the same", "Nothing would change")
	}
	n := strings.Count(content, in.OldString)
	if n == 0 {
		return refuse(CodeNoMatch, "old_string is not in "+rel, "Copy it exactly as read shows it, with its spaces and without the line numbers")
	}
	if n > 1 && !in.ReplaceAll {
		return refuse(CodeAmbiguousMatch, fmt.Sprintf("old_string appears %d times in %s, and nothing was changed", n, rel),
			"Add the lines around it until it is unique, or set replace_all to change them all")
	}

	changed := strings.ReplaceAll(content, in.OldString, in.NewString)
	if err := replace(root, rel, changed, mode); err != nil {
		return Failed(err), nil
	}
	s.markEdited(rel, changed, s.message())
	res := Result{Output: fmt.Sprintf("replaced %s in %s", count(n, "occurrence", "occurrences"), rel)}
	if n == 1 {
		return res, nil // the model wrote both sides, so it knows the result
	}
	diff := changes(content, in.OldString, in.NewString)
	if left := len(diff) - t.lim.DiffMaxLines; left > 0 {
		diff = append(diff[:t.lim.DiffMaxLines], fmt.Sprintf("[%s not shown]", count(left, "more diff line", "more diff lines")))
		res.Truncated, res.Remaining = true, left
	}
	res.Output += "\n" + strings.Join(diff, "\n")
	return res, nil
}

// changes shows the lines that replacing every old by new changes, before and
// after, with the number each had before.
func changes(content, old, new string) []string {
	var diff []string
	line, at := 1, 0 // the number of the line that starts at at
	for {
		found := strings.Index(content[at:], old)
		if found < 0 {
			return diff
		}
		start := at + strings.LastIndex(content[at:at+found], "\n") + 1
		line += strings.Count(content[at:start], "\n")
		// Take whole lines until no occurrence is left half inside.
		end, from := start, at+found
		for {
			end = lineEnd(content, from+len(old))
			next := strings.Index(content[from+len(old):], old)
			if next < 0 || from+len(old)+next >= end {
				break
			}
			from += len(old) + next
		}
		before := content[start:end]
		diff = append(diff, fmt.Sprintf("@@ line %d", line))
		diff = append(diff, prefixed("-", before)...)
		diff = append(diff, prefixed("+", strings.ReplaceAll(before, old, new))...)
		line += strings.Count(before, "\n")
		at = end
	}
}

// lineEnd returns where the line that has the character before at ends, after
// its line break.
func lineEnd(s string, at int) int {
	if at > 0 && s[at-1] == '\n' {
		return at
	}
	if i := strings.IndexByte(s[at:], '\n'); i >= 0 {
		return at + i + 1
	}
	return len(s)
}

func prefixed(mark, text string) []string {
	if text == "" {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	for i := range lines {
		lines[i] = mark + lines[i]
	}
	return lines
}
