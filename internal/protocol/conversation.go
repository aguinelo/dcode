package protocol

import "time"

// SessionStateRecorded is the state of a conversation that is on disk and not
// in the daemon's memory.
const SessionStateRecorded SessionState = "recorded"

// Conversation is a session as a list shows it.
type Conversation struct {
	ID           string       `json:"id"`
	Title        string       `json:"title"` // the first question; empty if none was asked
	Workspace    string       `json:"workspace"`
	Model        string       `json:"model,omitempty"`
	State        SessionState `json:"state"`
	Live         bool         `json:"live"`
	Turns        int          `json:"turns"` // completed turns
	Started      time.Time    `json:"started"`
	LastActivity time.Time    `json:"last_activity"`
}

// ListConversationsResponse holds the most recently active first.
type ListConversationsResponse struct {
	Conversations []Conversation `json:"conversations"`
}
