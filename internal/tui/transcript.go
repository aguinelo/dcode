package tui

import (
	"cmp"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"github.com/aguinelo/dcode/internal/protocol"
)

type entryKind int

const (
	fromPerson entryKind = iota
	fromModel
	toolCall
	failure  // a session.error
	ending   // why a turn did not simply finish
	question // whether a command may run
)

// entry is one item of the conversation.
type entry struct {
	kind entryKind
	text string // what was said; for ending, the reason

	// Of a tool call, and of fromPerson, which stands for the whole turn.
	started, ended time.Time
	done, ok       bool

	// Of a tool call.
	id, tool, target string
	path             bool // target is a path
	cut              bool

	// Of fromPerson: the project was checked after the last change, and it
	// passed. Of fromModel: a summary shows it, though it is not the last.
	verified, keep bool

	// Of a question, with id and text, the command or the file. It is done once
	// answered, and ok if the answer was yes.
	about   string // the boundary it would cross
	file    bool   // text is a path
	expires time.Time
	late    bool // the answer was that nobody answered

	drawn drawn
}

// drawn keeps the lines of an entry that cannot change by itself.
type drawn struct {
	lines []string
	width int
	open  bool
}

// transcript is the conversation as its events tell it. The same events always
// give the same transcript, whether they arrive live or are read back.
type transcript struct {
	session protocol.Session // zero until session.created arrives
	entries []entry
	running bool
	started time.Time // of the last turn
	reason  string    // how the last turn ended
	parted  bool      // what the model says next is another message
	unset   bool      // the last check had no command to run
	changed bool      // a file was changed and nobody has said yet how it went
	verdict protocol.Verdict
}

func (t *transcript) apply(e protocol.Event) {
	if err := t.fold(e); err != nil {
		t.entries = append(t.entries, entry{kind: failure, text: fmt.Sprintf("cannot read event %d (%s): %v", e.Seq, e.Type, err)})
	}
}

func (t *transcript) fold(e protocol.Event) error {
	switch e.Type {
	case protocol.EventSessionCreated:
		return json.Unmarshal(e.Payload, &t.session)
	case protocol.EventSessionModeChanged:
		var p protocol.ModeChanged
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		t.session.Mode, t.session.SandboxMode = p.Mode, p.SandboxMode
	case protocol.EventTurnStarted:
		var p protocol.TurnStarted
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		t.running, t.started, t.reason = true, e.At, ""
		t.entries = append(t.entries, entry{kind: fromPerson, text: clean(p.Text), started: e.At})
	case protocol.EventMessageDelta:
		var p protocol.MessageDelta
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		if n := len(t.entries); n > 0 && t.entries[n-1].kind == fromModel && !t.parted {
			last := &t.entries[n-1]
			last.text += clean(p.Text)
			last.drawn = drawn{}
			return nil
		}
		t.parted = false
		t.entries = append(t.entries, entry{kind: fromModel, text: clean(p.Text)})
	case protocol.EventToolRequested:
		var p protocol.ToolRequested
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		c := entry{kind: toolCall, id: p.ToolCallID, tool: oneLine(p.Name), started: e.At}
		c.target, c.path = target(p.Input)
		t.entries = append(t.entries, c)
	case protocol.EventToolCompleted:
		var p protocol.ToolCompleted
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		for i := len(t.entries) - 1; i >= 0; i-- {
			if c := &t.entries[i]; c.kind == toolCall && c.id == p.ToolCallID {
				c.done, c.ok, c.cut, c.ended = true, p.OK, p.Truncated, e.At
				c.text = strings.TrimRight(clean(p.Output), "\n")
				t.changed = t.changed || p.OK && (c.tool == "edit" || c.tool == "write")
				return nil
			}
		}
		return fmt.Errorf("no call %q", p.ToolCallID)
	case protocol.EventApprovalRequired:
		var p protocol.ApprovalRequest
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		if p.ToolCallID == "" { // the check of the project, which the model did not ask for
			t.entries = append(t.entries, entry{kind: toolCall, tool: verifyTool, target: oneLine(p.Command), started: e.At})
		}
		t.entries = append(t.entries, entry{kind: question, id: p.ApprovalID, text: cmp.Or(p.Command, p.Path), about: p.BoundaryCrossed, file: p.Command == "", expires: p.ExpiresAt})
	case protocol.EventApprovalResolved:
		var p protocol.ApprovalResolved
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		for i := len(t.entries) - 1; i >= 0; i-- {
			if q := &t.entries[i]; q.kind == question && q.id == p.ApprovalID {
				q.done, q.ok = true, p.Decision == protocol.DecisionAllow
				q.late = !q.ok && !e.At.Before(q.expires)
				return nil
			}
		}
		return fmt.Errorf("no question %q", p.ApprovalID)
	case protocol.EventDoneChecked:
		var p protocol.DoneChecked
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		t.checked(p, e.At)
	case protocol.EventSessionVerdict:
		var p protocol.VerdictGiven
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		t.changed, t.verdict = false, p.Verdict
	case protocol.EventSessionError:
		var p protocol.Error
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		t.entries = append(t.entries, entry{kind: failure, text: clean(p.Message)})
	case protocol.EventTurnCompleted:
		var p protocol.TurnCompleted
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		t.running, t.reason = false, p.Reason
		for i := len(t.entries) - 1; i >= 0; i-- {
			if turn := &t.entries[i]; turn.kind == fromPerson {
				turn.done, turn.ok, turn.ended = true, wentWell(p.Reason), e.At
				break
			}
		}
		if p.Reason != protocol.ReasonDone && p.Reason != protocol.ReasonError {
			t.entries = append(t.entries, entry{kind: ending, text: p.Reason, ok: p.Reason == protocol.ReasonUnverified && t.unset})
		}
	}
	return nil // a type this client does not know changes nothing it shows
}

// verifyTool stands for the check of the project, which is no tool of the model.
const verifyTool = "verify"

// checked notes how a check of the project went. Its line is there if dcode ran
// it; if the model did, the line of its call says it.
func (t *transcript) checked(p protocol.DoneChecked, at time.Time) {
	t.parted = true
	t.unset = len(p.Met)+len(p.Unmet)+len(p.Unavailable) == 0
	said := false
	for i := len(t.entries) - 1; i >= 0; i-- {
		switch c := &t.entries[i]; {
		case c.kind == toolCall && c.tool == verifyTool && !c.done:
			c.done, c.ok, c.cut, c.ended = true, len(p.Met) > 0, p.Truncated, at
			c.text = strings.TrimRight(clean(p.Output), "\n")
		case c.kind == fromModel && !said:
			// What was done is in this answer; the next only says what was
			// not checked.
			said, c.keep = true, len(p.Met)+len(p.Unmet) == 0
		case c.kind == fromPerson:
			c.verified = len(p.Met) > 0
			return
		}
	}
}

// wentWell reports whether a turn did what it was going to do. Work that nobody
// checked is not a failure, and the screen says that it was not checked.
func wentWell(reason string) bool {
	return reason == protocol.ReasonDone || reason == protocol.ReasonUnverified
}

// current returns the call that is running, or nil.
func (t *transcript) current() *entry {
	if !t.running {
		return nil
	}
	for i := len(t.entries) - 1; i >= 0 && t.entries[i].kind != fromPerson; i-- {
		if c := &t.entries[i]; c.kind == toolCall && !c.done {
			return c
		}
	}
	return nil
}

// asking returns the question that waits for an answer, or nil. One of a turn
// that ended waits for nothing.
func (t *transcript) asking() *entry {
	if n := len(t.entries); t.running && n > 0 {
		if q := &t.entries[n-1]; q.kind == question && !q.done {
			return q
		}
	}
	return nil
}

// target names what a call works on, from the input fields the tools use.
func target(input json.RawMessage) (name string, path bool) {
	var fields map[string]any
	if json.Unmarshal(input, &fields) != nil {
		return "", false
	}
	for _, field := range []string{"path", "pattern", "command", "subject"} {
		if s, ok := fields[field].(string); ok {
			return oneLine(s), field == "path"
		}
	}
	return "", false
}

// clean makes text safe to draw. Model text and tool output can carry escape
// sequences, and those would drive the person's terminal.
func clean(s string) string {
	s = strings.ReplaceAll(ansi.Strip(s), "\t", "    ")
	return strings.Map(func(r rune) rune {
		if r != '\n' && (r < ' ' || r >= 0x7f && r < 0xa0) {
			return -1
		}
		return r
	}, s)
}

// exposed returns text with every character that a terminal would not show, or
// would use to show something else, written as an escape. A person who approves
// a command has to see the one that runs.
func exposed(s string, ascii bool) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\n', r == ' ', r < 0x7f && unicode.IsPrint(r), !ascii && hasInk(r):
			b.WriteRune(r)
		default:
			b.WriteString(strings.Trim(strconv.QuoteRuneToASCII(r), "'"))
		}
	}
	return b.String()
}

// hasInk reports whether a character leaves ink on the screen.
func hasInk(r rune) bool {
	return r != utf8.RuneError && unicode.IsPrint(r) && ansi.StringWidth(string(r)) > 0 &&
		!unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r) &&
		r != '\u2800' && r != '\U0001d159' // an empty braille cell and an empty note
}

func oneLine(s string) string { return strings.Join(strings.Fields(clean(s)), " ") }
