package tools

import (
	"crypto/sha256"
	"strings"
	"sync"
)

// State is what a session knows about the files it touched. It is what lets
// the tools refuse to change a file the model has not seen as it is now.
type State struct {
	mu    sync.Mutex
	files map[string]fileState // by path
	now   int

	commit string

	allowed string // the one path outside the workspace that the next call may touch

	unchecked bool // files changed, and the project was not checked since
}

type fileState struct {
	hash   [sha256.Size]byte // of the content when last read or written
	readAt int               // index of the message in the history, not a time
	unseen map[int]bool      // lines the model was not shown, counting from 0
}

func NewState() *State { return &State{files: map[string]fileState{}} }

// AtMessage says which message of the history the next calls belong to.
func (s *State) AtMessage(idx int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.now = idx
}

// AtCommit says which commit the workspace was at when the session started.
func (s *State) AtCommit(commit string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.commit = commit
}

func (s *State) commitAtStart() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.commit
}

// SetUnchecked notes whether files changed since the project was last checked.
func (s *State) SetUnchecked(yes bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unchecked = yes
}

func (s *State) Unchecked() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.unchecked
}

// Reach allows the next calls to touch one file outside the workspace, or none
// if path is empty.
func (s *State) Reach(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.allowed = path
}

func (s *State) reach() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.allowed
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
	s.files[path] = fileState{hash: sha256.Sum256([]byte(content)), readAt: msgIdx}
}

// MarkPart records that the model was shown the lines of content from first up
// to next, out of total. Parts of the same content add up.
func (s *State) MarkPart(path, content string, first, next, total, msgIdx int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, known := s.files[path]
	if hash := sha256.Sum256([]byte(content)); !known || f.hash != hash {
		f = fileState{hash: hash, unseen: make(map[int]bool, total)}
		for i := range total {
			f.unseen[i] = true
		}
	}
	for i := first; i < next; i++ {
		delete(f.unseen, i)
	}
	f.readAt = msgIdx
	s.files[path] = f
}

// markEdited records content as what an edit left in path. The model knows all
// of it only if it did before.
func (s *State) markEdited(path, content string, msgIdx int) {
	if s.sawAll(path) {
		s.MarkRead(path, content, msgIdx)
		return
	}
	s.MarkPart(path, content, 0, 0, strings.Count(strings.TrimSuffix(content, "\n"), "\n")+1, msgIdx)
}

func (s *State) sawAll(path string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.files[path].unseen) == 0
}

// CheckReplaceable is CheckEditable for a change that leaves nothing of what
// was there, so the model has to have seen all of it.
func (s *State) CheckReplaceable(path, current string) *ToolError {
	if no := s.CheckEditable(path, current); no != nil {
		return no
	}
	if !s.sawAll(path) {
		return &ToolError{Code: CodeFileNotRead, Reason: "only a part of " + path + " was read, and write would replace all of it", Hint: "Read the rest first, or use edit to change a part"}
	}
	return nil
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
