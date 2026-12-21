package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/aguinelo/dcode/internal/protocol"
)

// listed is a recorded conversation as its file was when it was read.
type listed struct {
	size     int64
	modified time.Time
	found    protocol.Conversation
}

// List returns the conversations of a workspace, or all of them if workspace
// is empty, the most recently active first. A record that cannot be read is
// logged and left out, so one bad file does not hide the others.
func (s *Store) List(workspace string) ([]protocol.Conversation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, ErrClosed
	}
	if workspace != "" {
		workspace = filepath.Clean(workspace) // as Create records it
	}
	files, err := os.ReadDir(s.cfg.Dir)
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}

	all := []protocol.Conversation{}
	for _, file := range files {
		id, ok := strings.CutSuffix(file.Name(), ".jsonl")
		if !ok {
			continue
		}
		c, err := s.conversation(id, file)
		if err != nil {
			s.cfg.Log.Warn("session left out of the list", "file", file.Name(), "error", err)
			continue
		}
		if workspace == "" || c.Workspace == workspace {
			all = append(all, c)
		}
	}
	slices.SortStableFunc(all, func(a, b protocol.Conversation) int {
		if n := b.LastActivity.Compare(a.LastActivity); n != 0 {
			return n
		}
		return strings.Compare(b.ID, a.ID)
	})
	return all, nil
}

func (s *Store) conversation(id string, file os.DirEntry) (protocol.Conversation, error) {
	if sess, ok := s.live[id]; ok {
		return summarize(sess.log, true)
	}
	info, err := file.Info()
	if err != nil {
		return protocol.Conversation{}, err
	}
	if known, ok := s.listed[id]; ok && known.size == info.Size() && known.modified.Equal(info.ModTime()) {
		return known.found, nil
	}
	log, err := readLog(s.cfg.Dir, id)
	if err != nil {
		return protocol.Conversation{}, err
	}
	c, err := summarize(log, false)
	if err != nil {
		return protocol.Conversation{}, err
	}
	s.listed[id] = listed{size: info.Size(), modified: info.ModTime(), found: c}
	return c, nil
}

// summarize describes a log the same way whether it is live or recorded.
func summarize(log *EventLog, live bool) (protocol.Conversation, error) {
	info, events := log.Session(), log.Replay(1)
	c := protocol.Conversation{
		ID: info.ID, Workspace: info.Workspace, Model: info.Model,
		State: protocol.SessionStateRecorded, Live: live,
		Started: info.CreatedAt, LastActivity: events[len(events)-1].At,
	}
	if live {
		c.State = info.State
	}
	for _, e := range events {
		switch e.Type {
		case protocol.EventTurnStarted:
			if c.Title != "" {
				continue
			}
			var turn protocol.TurnStarted
			if err := json.Unmarshal(e.Payload, &turn); err != nil {
				return c, fmt.Errorf("read %s: %w", e.Type, err)
			}
			c.Title = turn.Text
		case protocol.EventTurnCompleted:
			c.Turns++
		}
	}
	return c, nil
}
