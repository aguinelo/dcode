package protocol

import "time"

// ApprovalRequest asks a person whether a tool call may go on.
type ApprovalRequest struct {
	ApprovalID      string    `json:"approval_id"`
	TurnID          string    `json:"turn_id"`
	ToolCallID      string    `json:"tool_call_id"`
	Tool            string    `json:"tool"`
	Command         string    `json:"command,omitempty"` // exactly as it would run
	BoundaryCrossed string    `json:"boundary_crossed"`
	ExpiresAt       time.Time `json:"expires_at"` // when no answer becomes a no
}

// BoundaryCommand is crossed by every command while there is no sandbox to
// hold one.
const BoundaryCommand = "command"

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
