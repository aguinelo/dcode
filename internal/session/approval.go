package session

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aguinelo/dcode/internal/protocol"
)

// DefaultApprovalTimeout is how long a question waits for a person.
const DefaultApprovalTimeout = 2 * time.Minute

var (
	ErrApprovalNotFound = errors.New("there is no such question in this session")
	ErrApprovalResolved = errors.New("the question was already answered")
	ErrApprovalExpired  = errors.New("nobody answered the question in time, so the answer was no")
)

// approval is a question of the last turns. The channel closes when it has its
// answer.
type approval struct {
	decision protocol.ApprovalDecision
	expired  bool
	done     chan struct{}
}

// ask records a question and waits for its answer. Nobody answering in time,
// and the turn being interrupted, are both a no; expired tells the first one
// from a person's no.
func (s *Session) ask(ctx context.Context, req protocol.ApprovalRequest) (allowed, expired bool, err error) {
	limit := s.store.cfg.ApprovalTimeout
	if limit <= 0 {
		limit = DefaultApprovalTimeout
	}
	req.ApprovalID = NewID()
	req.ExpiresAt = time.Now().Add(limit).UTC().Truncate(time.Millisecond)
	a := &approval{done: make(chan struct{})}

	s.mu.Lock()
	if s.approvals == nil {
		s.approvals = map[string]*approval{}
	}
	s.approvals[req.ApprovalID] = a // before the event: a client can be that fast
	_, err = s.log.Append(ctx, protocol.EventApprovalRequired, req)
	if err != nil {
		delete(s.approvals, req.ApprovalID)
	}
	s.mu.Unlock()
	if err != nil {
		return false, false, err
	}

	deadline := time.NewTimer(limit)
	defer deadline.Stop()
	select {
	case <-a.done:
	case <-deadline.C:
		err = s.resolve(req.ApprovalID, protocol.DecisionDeny, true)
	case <-ctx.Done():
		err = s.resolve(req.ApprovalID, protocol.DecisionDeny, false)
	}
	if err != nil && !errors.Is(err, ErrApprovalResolved) { // an answer that came just before stands
		return false, false, err
	}
	return a.decision == protocol.DecisionAllow, a.expired, nil
}

// Resolve answers a question of the running turn. The first answer wins.
func (s *Session) Resolve(id string, decision protocol.ApprovalDecision) error {
	return s.resolve(id, decision, false)
}

func (s *Session) resolve(id string, decision protocol.ApprovalDecision, expired bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.approvals[id]
	switch {
	case a == nil:
		return fmt.Errorf("%w: %q", ErrApprovalNotFound, id)
	case a.expired:
		return ErrApprovalExpired
	case a.decision != "":
		return ErrApprovalResolved
	}
	if _, err := s.log.Append(context.Background(), protocol.EventApprovalResolved, protocol.ApprovalResolved{ApprovalID: id, Decision: decision}); err != nil {
		return err
	}
	a.decision, a.expired = decision, expired
	close(a.done)
	return nil
}
