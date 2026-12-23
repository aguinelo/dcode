// Package tools holds what the model can do: read, write and edit files, and
// run commands. What a tool says when it fails is how the model learns to
// recover, so every failure names the next step.
package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/aguinelo/dcode/internal/policy"
	"github.com/aguinelo/dcode/internal/sandbox"
)

// Tool is one thing the model can ask for.
type Tool interface {
	Name() string
	Description() string
	Schema() json.RawMessage

	// Declare says what the call would touch, without doing any of it.
	Declare(input json.RawMessage) (policy.Request, error)

	// Execute runs only after the policy allowed what Declare said. A failure
	// the model can act on is a Result; an error is not one.
	Execute(ctx context.Context, input json.RawMessage, s *State) (Result, error)
}

// Result is what the model reads back.
type Result struct {
	Output    string
	IsError   bool
	Code      string // when IsError
	Truncated bool
	Exit      int // of a command that ended by itself
	Remaining int // what was left out: lines for read and edit, bytes for bash
}

// The codes of a failed call.
const (
	CodeFileNotRead    = "file_not_read"
	CodeFileChanged    = "file_changed"
	CodeNoMatch        = "no_match"
	CodeAmbiguousMatch = "ambiguous_match"
	CodeNoOpEdit       = "no_op_edit"
	CodeNotFound       = "not_found"
	CodeTimeout        = "timeout"
	CodeBadInput       = "bad_input"
	CodeDenied         = "denied"
)

// ToolError is a failure the model can recover from.
type ToolError struct {
	Tool   string
	Code   string
	Reason string // what failed
	Hint   string // what usually helps; may be empty
}

func (e *ToolError) Error() string {
	if e.Hint == "" {
		return e.Reason
	}
	return e.Reason + ". " + e.Hint
}

// Failed turns an error into what the model reads. It names no path of this
// machine.
func Failed(err error) Result {
	var tool *ToolError
	if errors.As(err, &tool) {
		return Result{Output: tool.Error(), IsError: true, Code: tool.Code}
	}
	return Result{Output: withoutPath(err).Error(), IsError: true}
}

func withoutPath(err error) error {
	var path *fs.PathError
	var link *os.LinkError
	switch {
	case errors.As(err, &path):
		return fmt.Errorf("%s: %w", path.Op, path.Err)
	case errors.As(err, &link):
		return fmt.Errorf("%s: %w", link.Op, link.Err)
	}
	return err
}

// Limits says how much a call can take and return.
type Limits struct {
	ReadMaxLines   int
	MaxToolOutput  int // bytes
	DiffMaxLines   int
	CommandTimeout time.Duration // when the call names none
	MaxTimeout     time.Duration
}

func DefaultLimits() Limits {
	return Limits{
		ReadMaxLines: 2000, MaxToolOutput: 64 << 10, DiffMaxLines: 200,
		CommandTimeout: 2 * time.Minute, MaxTimeout: 10 * time.Minute,
	}
}

// Hold is what holds the commands.
type Hold struct {
	Sandbox sandbox.Config
	Mode    func() policy.SandboxMode // now; without it, a command only reads
}

func (h Hold) mode() policy.SandboxMode {
	if h.Mode == nil {
		return policy.ModeReadOnly
	}
	return h.Mode()
}

// New returns the tools of a session on workspace, always in the same order:
// their definitions open the context, and a cache only matches equal bytes.
//
// The mode is asked for each command, and not when the tools are made.
func New(workspace string, lim Limits, hold Hold) []Tool {
	return []Tool{
		readTool{workspace, lim}, writeTool{workspace, lim}, editTool{workspace, lim}, bashTool{workspace, lim, hold},
	}
}

// decode reads the input of a call. A field that is missing is an error even
// where its empty value would be valid: an absent content is not an empty file.
func decode(tool string, input json.RawMessage, into any, required ...string) error {
	bad := func(format string, args ...any) error {
		return &ToolError{Tool: tool, Code: CodeBadInput, Reason: fmt.Sprintf(format, args...)}
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(input, &fields); err != nil {
		return bad("the input is not a JSON object: %v", err)
	}
	for _, name := range required {
		if raw, ok := fields[name]; !ok || string(raw) == "null" {
			return bad("the field %q is missing", name)
		}
	}
	// The decoder would take a name in another case for the field, and what the
	// person sees on the screen is the field in its own case.
	for name := range fields {
		if strings.ContainsFunc(name, func(r rune) bool { return r != '_' && (r < 'a' || r > 'z') }) {
			return bad("unknown field %q", name)
		}
	}
	dec := json.NewDecoder(bytes.NewReader(input))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return bad("the input does not match the schema: %s", strings.TrimPrefix(err.Error(), "json: "))
	}
	return nil
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
