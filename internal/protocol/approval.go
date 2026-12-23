package protocol

import "time"

// ApprovalRequest asks a person whether a tool call may go on.
type ApprovalRequest struct {
	ApprovalID      string    `json:"approval_id"`
	TurnID          string    `json:"turn_id"`
	ToolCallID      string    `json:"tool_call_id"`
	Tool            string    `json:"tool"`
	Command         string    `json:"command,omitempty"` // exactly as it would run
	Path            string    `json:"path,omitempty"`    // of the file, when it is not a command; with links resolved
	Rule            string    `json:"rule,omitempty"`    // the rule that asked, if it was one
	BoundaryCrossed string    `json:"boundary_crossed"`
	ExpiresAt       time.Time `json:"expires_at"` // when no answer becomes a no
}

// What a question can be about.
const (
	BoundaryNetwork   = "network"
	BoundaryWrite     = "workspace_write"
	BoundaryRead      = "filesystem_read"
	BoundaryCommand   = "command" // any command, where the session asks about each
	BoundaryRuleWrite = "rule:write"
	BoundaryRuleRead  = "rule:read"
	BoundaryRule      = "rule:command"
)

// ApprovalDecision is a person's answer.
type ApprovalDecision string

const (
	DecisionAllow ApprovalDecision = "allow"
	DecisionDeny  ApprovalDecision = "deny"
)

// ApprovalResolved records the answer to an ApprovalRequest. Each has exactly
// one, unless the daemon died or the turn's record ended first.
type ApprovalResolved struct {
	ApprovalID string           `json:"approval_id"`
	Decision   ApprovalDecision `json:"decision"`
}

// ResolveApprovalRequest answers an ApprovalRequest.
type ResolveApprovalRequest struct {
	Decision ApprovalDecision `json:"decision"`
}
