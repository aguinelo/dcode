package client

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/aguinelo/dcode/internal/protocol"
	"github.com/aguinelo/dcode/internal/server"
	"github.com/aguinelo/dcode/internal/session"
)

type asking chan bool

func (a asking) Run(ctx context.Context, turn session.Turn, _ session.Emit) error {
	allowed, _, err := turn.Ask(ctx, protocol.ApprovalRequest{Command: "make"})
	a <- allowed
	return err
}

// daemonWith runs a daemon that answers with r and returns its client.
func daemonWith(t *testing.T, r session.Runner) *Client {
	t.Helper()
	dir := shortDir(t)
	c := New(filepath.Join(dir, "s"))
	ready, done := make(chan struct{}), make(chan error, 1)
	running, stop := context.WithCancel(context.Background())
	go func() {
		done <- server.Run(running, server.Config{
			Socket: c.socket, StateDir: dir, Runner: r, Log: slog.New(slog.DiscardHandler), Ready: func() { close(ready) },
		})
	}()
	t.Cleanup(func() {
		stop()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	select {
	case <-ready:
	case err := <-done:
		t.Fatal(err)
	}
	return c
}

func TestClient_AnswersAQuestion(t *testing.T) {
	ctx, answered := testContext(t), make(asking, 1)
	c := daemonWith(t, answered)
	s, err := c.Create(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Submit(ctx, s.ID, "go"); err != nil {
		t.Fatal(err)
	}

	var q protocol.ApprovalRequest
	following, enough := context.WithCancel(ctx)
	c.Follow(following, s.ID, 1, func(e protocol.Event) {
		if e.Type == protocol.EventApprovalRequired {
			if err := json.Unmarshal(e.Payload, &q); err != nil {
				t.Error(err)
			}
			enough()
		}
	}, func(error) {})
	for _, tt := range []struct {
		id       string
		decision protocol.ApprovalDecision
		status   int
		code     string
	}{
		{q.ApprovalID, "allow_session", 400, protocol.CodeInvalidInput},
		{"other", protocol.DecisionAllow, 404, protocol.CodeApprovalNotFound},
		{q.ApprovalID, protocol.DecisionAllow, 0, ""},
		{q.ApprovalID, protocol.DecisionDeny, 409, protocol.CodeApprovalAlreadyResolved},
	} {
		err := c.Resolve(ctx, s.ID, tt.id, tt.decision)
		var refused *Error
		if errors.As(err, &refused); tt.status == 0 && err != nil || tt.status != 0 && (refused == nil || refused.Status != tt.status || refused.Code != tt.code) {
			t.Errorf("%s %s: %v", tt.id, tt.decision, err)
		}
	}
	if !<-answered {
		t.Error("the yes did not reach the turn")
	}
}
