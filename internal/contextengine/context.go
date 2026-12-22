// Package contextengine turns a session into what the model reads. It is pure:
// the same log always gives the same bytes.
package contextengine

import (
	"encoding/json"
	"errors"
)

// Role says who a message is from.
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

// Message is one entry of the conversation.
type Message struct {
	Role       Role            `json:"role"`
	Text       string          `json:"text,omitempty"`
	ToolCalls  []ToolCall      `json:"tool_calls,omitempty"`  // only from the assistant
	ToolResult *ToolResult     `json:"tool_result,omitempty"` // only from a tool
	Raw        json.RawMessage `json:"raw,omitempty"`         // the same message as its provider sent it; see protocol.MessageEnded
}

// ToolCall is a tool the model asked for.
type ToolCall struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

// ToolResult answers a ToolCall.
type ToolResult struct {
	ToolCallID string `json:"tool_call_id"`
	Output     string `json:"output"`
	IsError    bool   `json:"is_error"`
	Truncated  bool   `json:"truncated"`
}

// ToolDef is a tool as the model sees it.
type ToolDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Schema      json.RawMessage `json:"schema"`
}

// Session is all that a context depends on.
type Session struct {
	Instructions string
	Tools        []ToolDef // sent beside the messages, before them
	History      []Message
	Commit       string // where the workspace was at the start; not sent
}

// Assemble returns the messages of the next model call: the instructions, then
// the history. It is pure.
func Assemble(s Session) ([]Message, error) {
	if s.Instructions == "" {
		return nil, errors.New("assemble the context: the session has no instructions")
	}
	if len(s.History) == 0 || s.History[len(s.History)-1].Role == RoleAssistant {
		return nil, errors.New("assemble the context: there is nothing for the model to answer")
	}
	return append([]Message{{Role: RoleSystem, Text: s.Instructions}}, s.History...), nil
}
