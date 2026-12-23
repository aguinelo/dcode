// Package protocol is the vocabulary shared by the daemon and its clients. It
// holds types only: no I/O and no network.
package protocol

import (
	"encoding/json"
	"time"
)

// EventType names what an Event records.
type EventType string

// The event types v0 emits.
const (
	EventSessionCreated     EventType = "session.created"        // Session
	EventSessionContext     EventType = "session.context"        // SessionContext
	EventTurnStarted        EventType = "turn.started"           // TurnStarted
	EventMessageDelta       EventType = "message.delta"          // MessageDelta
	EventToolRequested      EventType = "tool.requested"         // ToolRequested
	EventMessageEnded       EventType = "message.ended"          // MessageEnded
	EventToolCompleted      EventType = "tool.completed"         // ToolCompleted
	EventTurnCompleted      EventType = "turn.completed"         // TurnCompleted
	EventApprovalRequired   EventType = "tool.approval_required" // ApprovalRequest
	EventApprovalResolved   EventType = "tool.approval_resolved" // ApprovalResolved
	EventDoneChecked        EventType = "done.checked"           // DoneChecked
	EventModelCalled        EventType = "model.called"           // ModelCalled
	EventSessionNote        EventType = "session.note"           // Note
	EventSessionVerdict     EventType = "session.verdict"        // VerdictGiven
	EventSessionModeChanged EventType = "session.mode_changed"   // ModeChanged
	EventSessionError       EventType = "session.error"          // Error
)

// Event is one numbered fact in a session log.
type Event struct {
	Seq       uint64          `json:"seq"` // per session, starts at 1, no gaps
	SessionID string          `json:"session_id"`
	Type      EventType       `json:"type"`
	At        time.Time       `json:"at"` // millisecond precision
	Payload   json.RawMessage `json:"payload"`
}

// SessionState is what a session is doing now.
type SessionState string

const (
	SessionStateIdle    SessionState = "idle"
	SessionStateRunning SessionState = "running"
	SessionStateBlocked SessionState = "blocked" // a turn waits for a person's answer
)

// Session describes a session, and is the payload of session.created.
type Session struct {
	ID        string       `json:"id"` // ULID
	State     SessionState `json:"state"`
	Workspace string       `json:"workspace"` // absolute path
	Model     string       `json:"model"`
	CreatedAt time.Time    `json:"created_at"`
	LastSeq   uint64       `json:"last_seq"`

	// Empty is an answer here, not a missing field, so neither has omitempty.
	SandboxMode string `json:"sandbox_mode"`
	Mode        string `json:"mode"`
}

// SessionContext records what every model call of the session starts with. It
// is written once: the provider's cache, and its check that a conversation was
// not edited, both need these bytes to stay the same, even after dcode changes.
type SessionContext struct {
	Instructions string           `json:"instructions"`
	Tools        []ToolDefinition `json:"tools"`
	Commit       string           `json:"commit,omitempty"` // where the workspace was; dates what the session learns
}

// ToolDefinition is a tool as the model sees it.
type ToolDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Schema      json.RawMessage `json:"schema"`
}

// TurnStarted records that user input was accepted.
type TurnStarted struct {
	TurnID string `json:"turn_id"`
	Text   string `json:"text"`
}

// MessageDelta carries a fragment of model text.
type MessageDelta struct {
	TurnID string `json:"turn_id"`
	Text   string `json:"text"`
}

// ToolRequested records a tool call the model asked for.
type ToolRequested struct {
	TurnID     string          `json:"turn_id"`
	ToolCallID string          `json:"tool_call_id"`
	Name       string          `json:"name"`
	Input      json.RawMessage `json:"input"`
}

// MessageEnded records that the model finished a message, after the last of its
// text and of the calls it asked for.
type MessageEnded struct {
	TurnID string `json:"turn_id"`

	// Raw is the message as the provider sent it, for the provider alone: it
	// can hold signed reasoning that has to be sent back unchanged. Nobody
	// else reads it, and no client shows it.
	Raw json.RawMessage `json:"raw,omitempty"`
}

// ToolCompleted records the result of a tool call.
type ToolCompleted struct {
	ToolCallID string `json:"tool_call_id"`
	OK         bool   `json:"ok"`
	Output     string `json:"output"`
	Truncated  bool   `json:"truncated"`
}

// The reasons a turn ends.
const (
	ReasonDone          = "done"
	ReasonInterrupted   = "interrupted"
	ReasonError         = "error"
	ReasonRefused       = "refused"
	ReasonDaemonRestart = "daemon_restart"
	ReasonMaxIterations = "max_iterations" // the model was called as often as a turn allows
	ReasonRepeatLoop    = "repeat_loop"    // the model kept making the same call
	ReasonMaxTokens     = "max_tokens"     // the answer was cut at its limit
	ReasonUnverified    = "unverified"     // files changed and nothing could check them
	ReasonIncomplete    = "incomplete"     // the check of the project still fails
)

// DoneChecked records a check of whether the work of a turn is done. The lists
// have the names of the criteria. All of them are empty if there was none.
type DoneChecked struct {
	TurnID      string   `json:"turn_id"`
	Cycle       int      `json:"cycle"` // from 1 in each turn
	Met         []string `json:"met,omitempty"`
	Unmet       []string `json:"unmet,omitempty"`
	Unavailable []string `json:"unavailable,omitempty"` // it could not run
	Moved       string   `json:"moved"`                 // first, forward or stalled
	Stall       int      `json:"stall"`                 // checks in a row that got no further
	StallLimit  int      `json:"stall_limit"`
	Output      string   `json:"output,omitempty"`
	Truncated   bool     `json:"truncated,omitempty"`

	// Reminder is what the model reads because of it, word for word. No client
	// shows it as something the person said.
	Reminder string `json:"reminder,omitempty"`
}

// TurnCompleted records the end of a turn.
type TurnCompleted struct {
	TurnID string `json:"turn_id"`
	Reason string `json:"reason"`
}

// Error is a failure that belongs to no turn, and the payload of session.error.
type Error struct {
	Code    string `json:"code"`    // stable, for machines
	Message string `json:"message"` // English, for people
}

// The codes of Error that v0 uses.
const (
	CodeSessionNotFound   = "session_not_found"
	CodeTurnAlreadyActive = "turn_already_active"
	CodeInvalidInput      = "invalid_input"
	CodeWorkspaceInvalid  = "workspace_invalid"
	CodeInternal          = "internal"
	CodeRefused           = "refused"

	CodeApprovalNotFound        = "approval_not_found"
	CodeApprovalAlreadyResolved = "approval_already_resolved"
	CodeApprovalExpired         = "approval_expired"
)

// ModeChanged records what a session can do from here on.
type ModeChanged struct {
	Previous    string `json:"previous,omitempty"`
	Mode        string `json:"mode"` // empty if what holds it has no name
	SandboxMode string `json:"sandbox_mode"`
}

// Modes are the names of what a session can do, from the least freedom to the
// most.
var Modes = []string{"plan", "assist", "auto"}

// ModeRequest changes what a session can do.
type ModeRequest struct {
	Mode string `json:"mode"`
}

// CreateSessionRequest asks for a new session.
type CreateSessionRequest struct {
	Workspace string `json:"workspace"` // absolute path, required
}

// SubmitTurnRequest gives a session the user's input.
type SubmitTurnRequest struct {
	Text string `json:"text"`
}

// ScriptedModel is the model name of a session answered by a fixed script.
// Clients say on screen that it is not a model.
const ScriptedModel = "scripted"
