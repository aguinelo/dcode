package tools

import (
	"crypto/sha256"
	"sync"
)

// State is what a session knows about the files it touched. It is what lets
// the tools refuse to change a file the model has not seen as it is now.
type State struct {
	mu    sync.Mutex
	files map[string]fileState // by path
	now   int
}

type fileState struct {
	hash   [sha256.Size]byte // of the content when last read or written
	readAt int               // index of the message in the history, not a time
}

func NewState() *State { return &State{files: map[string]fileState{}} }

// AtMessage says which message of the history the next calls belong to.
func (s *State) AtMessage(idx int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.now = idx
}

func (s *State) message() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.now
}

// MarkRead records content as what the model knows of path since message
// msgIdx.
func (s *State) MarkRead(path, content string, msgIdx int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[path] = fileState{sha256.Sum256([]byte(content)), msgIdx}
}

// CheckEditable reports why path, whose content is current, cannot be changed,
// or nil if it can.
func (s *State) CheckEditable(path, current string) *ToolError {
	s.mu.Lock()
	known, ok := s.files[path]
	s.mu.Unlock()
	switch {
	case !ok:
		return &ToolError{Code: CodeFileNotRead, Reason: path + " was not read in this session", Hint: "Use read on it first, then try again"}
	case known.hash != sha256.Sum256([]byte(current)):
		return &ToolError{Code: CodeFileChanged, Reason: path + " changed since it was read", Hint: "Use read on it again, then redo the change on what it says now"}
	}
	return nil
}
