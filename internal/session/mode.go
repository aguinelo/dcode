package session

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/aguinelo/dcode/internal/policy"
	"github.com/aguinelo/dcode/internal/protocol"
)

// ErrMode reports a mode that does not exist.
var ErrMode = errors.New("no such mode")

// Mode returns what the session can do now. The log is where it is, so that it
// is the same for whoever reads the conversation and for what holds it.
func (s *Session) Mode() policy.Pair {
	info := s.log.Session()
	if p, ok := policy.Named(info.Mode); ok {
		return p
	}
	if info.SandboxMode == "" {
		return s.store.cfg.Mode
	}
	return policy.Pair{Sandbox: policy.SandboxMode(info.SandboxMode), Approval: s.store.cfg.Mode.Approval}
}

// SetMode changes what the session can do. A running turn goes on: its next
// call is held by the new mode, and the one that runs now by the one it
// started with.
func (s *Session) SetMode(name string) error {
	pair, ok := policy.Named(name)
	if !ok {
		return fmt.Errorf("%w: %q; there are %s", ErrMode, name, strings.Join(policy.Modes(), ", "))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.log.Session().Mode == name {
		return nil
	}
	return s.announce(pair)
}

func (s *Session) announce(pair policy.Pair) error {
	_, err := s.log.Append(context.Background(), protocol.EventSessionModeChanged, protocol.ModeChanged{
		Previous: s.log.Session().Mode, Mode: pair.Name(), SandboxMode: string(pair.Sandbox),
	})
	return err
}
