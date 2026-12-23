package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/aguinelo/dcode/internal/memory"
	"github.com/aguinelo/dcode/internal/policy"
)

// Characters of a note. All of them are in the prompt of every conversation.
const (
	maxSubject = 200
	maxBody    = 2000
)

type rememberTool struct {
	workspace string
	now       func() time.Time
}

// NewRemember returns the tool that takes notes for later conversations.
func NewRemember(workspace string, now func() time.Time) Tool { return rememberTool{workspace, now} }

// RememberInput is the input of remember.
type RememberInput struct {
	Type    memory.Type `json:"type"`
	Subject string      `json:"subject"`
	Body    string      `json:"body"`
}

func (rememberTool) Name() string { return "remember" }

func (rememberTool) Description() string {
	return "Take a note about this project for later conversations. Use it for what you found out, that is written nowhere, and that would cost time to find out again. Do not use it for what you did, for what the code or the documentation already says, or for a secret. The person reviews the note with the other changes. This conversation does not see it; the next one starts with it."
}

func (rememberTool) Schema() json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{"type":{"type":"string","enum":["gotcha","decision","convention"],"description":"gotcha: it cost time and will again. decision: a choice that was made, with its reason. convention: how this project does something"},"subject":{"type":"string","description":"The note in one line"},"body":{"type":"string","description":"What to know, in a few lines"}},"required":["type","subject","body"],"additionalProperties":false}`)
}

func (rememberTool) input(raw json.RawMessage) (RememberInput, error) {
	var in RememberInput
	if err := decode("remember", raw, &in, "type", "subject", "body"); err != nil {
		return in, err
	}
	bad := func(format string, args ...any) (RememberInput, error) {
		return in, &ToolError{Tool: "remember", Code: CodeBadInput, Reason: fmt.Sprintf(format, args...)}
	}
	in.Subject, in.Body = strings.TrimSpace(in.Subject), strings.TrimSpace(strings.ReplaceAll(in.Body, "\r\n", "\n"))
	control := func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }
	switch {
	case !in.Type.Known():
		return bad("there is no type %q; the types are gotcha, decision and convention", in.Type)
	case in.Subject == "":
		return bad("subject is empty")
	case strings.ContainsFunc(in.Subject, unicode.IsControl):
		return bad("subject has to be one line of text")
	case in.Body == "":
		return bad("body is empty")
	case strings.ContainsFunc(in.Body, control):
		return bad("body has control characters")
	case strings.HasPrefix(in.Body, "##") && !strings.HasPrefix(in.Body, "###") || strings.Contains(strings.ReplaceAll(in.Body, "\n###", ""), "\n##"):
		return bad("a line of body starts with ##, which would start another note; use ### for a heading")
	case utf8.RuneCountInString(in.Subject) > maxSubject:
		return bad("subject has more than %d characters", maxSubject)
	case utf8.RuneCountInString(in.Body) > maxBody:
		return bad("body has more than %d characters; keep only what the next conversation needs", maxBody)
	}
	return in, nil
}

func (t rememberTool) Declare(input json.RawMessage) (policy.Request, error) {
	if _, err := t.input(input); err != nil {
		return policy.Request{}, err
	}
	req, err := declare("remember", t.workspace, memory.Path, true)
	if err == nil && !req.Paths[0].Inside() {
		return req, &ToolError{Tool: "remember", Code: CodeDenied, Reason: memory.Path + " is a link to outside the workspace", Hint: "Tell the person"}
	}
	return req, err
}

func (t rememberTool) Execute(_ context.Context, input json.RawMessage, s *State) (Result, error) {
	in, err := t.input(input)
	if err != nil {
		return Failed(err), nil
	}
	at, err := open("remember", t.workspace, memory.Path, s)
	if err != nil {
		return Failed(err), nil
	}
	defer at.Close()
	current, _, err := load("remember", at)
	var missing *ToolError
	if errors.As(err, &missing) && missing.Code == CodeNotFound {
		err = at.MkdirAll(filepath.Dir(at.rel), 0o755)
	}
	if err != nil {
		return Failed(err), nil
	}
	note := memory.Entry{Type: in.Type, Subject: in.Subject, Body: in.Body, Date: t.now().Format(time.DateOnly), Commit: s.commitAtStart()}.String()
	gap := ""
	switch {
	case current == "" || strings.HasSuffix(current, "\n\n"):
	case strings.HasSuffix(current, "\n"):
		gap = "\n"
	default:
		gap = "\n\n"
	}
	if len(current)+len(gap)+len(note) > memory.MaxBytes {
		return Failed(&ToolError{Tool: "remember", Code: CodeBadInput, Reason: memory.Path + " is full", Hint: "Tell the person, who can take out what is no longer worth keeping"}), nil
	}
	// Added in one write at the end, so that two conversations at the same
	// time both keep their notes, and what was there is never rewritten.
	f, err := at.OpenFile(at.rel, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return Failed(err), nil
	}
	_, err = f.WriteString(gap + note)
	if err = errors.Join(err, f.Close()); err != nil {
		return Failed(err), nil
	}
	return Result{Output: fmt.Sprintf("added to %s, for the next conversation on:\n\n%s", memory.Path, strings.TrimSuffix(note, "\n"))}, nil
}
