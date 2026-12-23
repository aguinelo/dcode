package contextengine

import (
	"encoding/json"
	"fmt"

	"github.com/aguinelo/dcode/internal/behavior"
	"github.com/aguinelo/dcode/internal/protocol"
)

// unanswered is the result of a call that has none in the log. A provider
// refuses a conversation with an open call, and dropping the call would leave
// the model believing that it ran.
const unanswered = "The turn stopped before this call finished. It may not have run, or may have run in part."

// Fold reads a session back from its log.
func Fold(events []protocol.Event) (Session, error) {
	var f folding
	for _, e := range events {
		if err := f.add(e); err != nil {
			return Session{}, fmt.Errorf("read event %d, %s: %w", e.Seq, e.Type, err)
		}
	}
	f.close()
	return f.session, nil
}

type folding struct {
	session Session
	fixed   bool
	message *Message // the assistant's, still open
	ended   bool     // it has all its text and calls
	results map[string]ToolResult

	mode string // of the sandbox, now
	told string // and what the model believes it to be
}

func (f *folding) add(e protocol.Event) error {
	switch e.Type {
	case protocol.EventSessionCreated:
		var p protocol.Session
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		f.mode = p.SandboxMode
	case protocol.EventSessionModeChanged:
		var p protocol.ModeChanged
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		f.mode = p.SandboxMode
	case protocol.EventSessionContext:
		var p protocol.SessionContext
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		if f.fixed {
			return fmt.Errorf("the session already has its context")
		}
		f.fixed, f.told = true, f.mode // it was made for this mode
		f.session.Instructions, f.session.Commit = p.Instructions, p.Commit
		for _, t := range p.Tools {
			f.session.Tools = append(f.session.Tools, ToolDef(t))
		}
	case protocol.EventTurnStarted:
		var p protocol.TurnStarted
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		f.close()
		text := p.Text
		if f.fixed && f.mode != f.told {
			text = behavior.ModeChanged(f.mode) + "\n\n" + text
			f.told = f.mode
		}
		f.session.History = append(f.session.History, Message{Role: RoleUser, Text: text})
	case protocol.EventMessageDelta:
		var p protocol.MessageDelta
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		f.open().Text += p.Text
	case protocol.EventToolRequested:
		var p protocol.ToolRequested
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		m := f.open()
		m.ToolCalls = append(m.ToolCalls, ToolCall{ID: p.ToolCallID, Name: p.Name, Input: p.Input})
	case protocol.EventMessageEnded:
		var p protocol.MessageEnded
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		f.open().Raw = p.Raw
		f.ended = true
	case protocol.EventToolCompleted:
		var p protocol.ToolCompleted
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		return f.answer(ToolResult{ToolCallID: p.ToolCallID, Output: p.Output, IsError: !p.OK, Truncated: p.Truncated})
	case protocol.EventDoneChecked:
		var p protocol.DoneChecked
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		if p.Reminder != "" {
			f.close()
			f.session.History = append(f.session.History, Message{Role: RoleUser, Text: p.Reminder})
		}
	case protocol.EventTurnCompleted:
		f.close()
	}
	return nil
}

// open returns the message being written, starting one if the last has ended.
func (f *folding) open() *Message {
	if f.ended {
		f.close()
	}
	if f.message == nil {
		f.message = &Message{Role: RoleAssistant}
		f.results = map[string]ToolResult{}
	}
	return f.message
}

func (f *folding) answer(r ToolResult) error {
	if f.message == nil {
		return fmt.Errorf("result for call %q, which nobody made", r.ToolCallID)
	}
	if _, twice := f.results[r.ToolCallID]; twice {
		return fmt.Errorf("call %q has two results", r.ToolCallID)
	}
	for _, c := range f.message.ToolCalls {
		if c.ID == r.ToolCallID {
			f.results[r.ToolCallID] = r
			return nil
		}
	}
	return fmt.Errorf("result for call %q, which nobody made", r.ToolCallID)
}

// close moves the open message to the history, followed by the results of its
// calls in the order it made them.
func (f *folding) close() {
	m := f.message
	f.message, f.ended = nil, false
	if m == nil || m.Text == "" && len(m.ToolCalls) == 0 && m.Raw == nil {
		return
	}
	f.session.History = append(f.session.History, *m)
	for _, c := range m.ToolCalls {
		r, ok := f.results[c.ID]
		if !ok {
			r = ToolResult{ToolCallID: c.ID, Output: unanswered, IsError: true}
		}
		f.session.History = append(f.session.History, Message{Role: RoleTool, ToolResult: &r})
	}
}
