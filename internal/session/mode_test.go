package session

import (
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/aguinelo/dcode/internal/policy"
	"github.com/aguinelo/dcode/internal/protocol"
)

func modeStore(t *testing.T, dir string, mode policy.Pair, r Runner) *Store {
	t.Helper()
	s, err := OpenStore(Config{Dir: dir, Model: "m", Mode: mode, Runner: r, Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeStore(s) })
	return s
}

func TestMode(t *testing.T) {
	assist, _ := policy.Named("assist")
	auto, _ := policy.Named("auto")
	dir := t.TempDir()
	store := modeStore(t, dir, assist, hangs)
	s := createSession(t, store)
	if info := s.Info(); info.Mode != "assist" || info.SandboxMode != "workspace-write" || s.Mode() != assist {
		t.Errorf("starts as %+v", info)
	}
	submit(t, s, "go")
	if err := s.SetMode("auto"); err != nil { // with a turn running
		t.Fatal(err)
	}
	if info := s.Info(); info.Mode != "auto" || info.SandboxMode != "full-access" || info.State != protocol.SessionStateRunning || s.Mode() != auto {
		t.Errorf("changed to %+v", info)
	}
	seq := s.Info().LastSeq
	if err := s.SetMode("auto"); err != nil || s.Info().LastSeq != seq {
		t.Errorf("the same mode is recorded again: %v", err)
	}
	if err := s.SetMode("yolo"); !errors.Is(err, ErrMode) || !strings.Contains(err.Error(), `"yolo"`) || s.Mode() != auto {
		t.Errorf("a mode that does not exist: %v", err)
	}
	events, _ := s.Next(seq)
	if e := events[0]; e.Type != protocol.EventSessionModeChanged || string(e.Payload) != `{"previous":"assist","mode":"auto","sandbox_mode":"full-access"}` {
		t.Errorf("recorded %s %s", e.Type, e.Payload)
	}
	// It is the conversation that has the mode, and not the daemon.
	id := s.Info().ID
	if err := closeStore(store); err != nil {
		t.Fatal(err)
	}
	s, err := modeStore(t, dir, assist, says).Get(id)
	if err != nil || s.Mode() != auto {
		t.Errorf("opened again as %+v, %v", s.Mode(), err)
	}
}

// Whoever draws the modes reads their names from the protocol.
func TestMode_Names(t *testing.T) {
	if got := policy.Modes(); !slices.Equal(got, protocol.Modes) {
		t.Errorf("%q in the policy, %q in the protocol", got, protocol.Modes)
	}
}

func TestMode_WithNoName(t *testing.T) {
	pair := policy.Pair{Sandbox: policy.ModeReadOnly, Approval: policy.PolicyOnRequest}
	s := createSession(t, modeStore(t, t.TempDir(), pair, says))
	if info := s.Info(); info.Mode != "" || info.SandboxMode != "read-only" || s.Mode() != pair {
		t.Errorf("%+v, %+v", info, s.Mode())
	}
}

// A conversation from before there were modes gets the one of new ones, and
// says so.
func TestMode_OfAnOldConversation(t *testing.T) {
	dir := t.TempDir()
	old := openTestStore(t, dir, says)
	id := createSession(t, old).Info().ID
	if err := closeStore(old); err != nil {
		t.Fatal(err)
	}
	assist, _ := policy.Named("assist")
	s, err := modeStore(t, dir, assist, says).Get(id)
	if err != nil || s.Info().Mode != "assist" || s.Info().LastSeq != 2 {
		t.Errorf("%+v, %v", s.Info(), err)
	}
}
