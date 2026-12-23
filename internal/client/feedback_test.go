package client

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/aguinelo/dcode/internal/protocol"
	"github.com/aguinelo/dcode/internal/session"
)

// waits is a turn that runs until it is let go.
type waits chan struct{}

func (w waits) Run(ctx context.Context, _ session.Turn, _ session.Emit) error {
	select {
	case <-w:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestClient_NotesAndVerdicts(t *testing.T) {
	ctx, let := testContext(t), make(waits)
	c := daemonWith(t, let)
	s, err := c.Create(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Submit(ctx, s.ID, "go"); err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{
		c.Note(ctx, s.ID, "went the wrong way"), // while the turn runs
		c.Judge(ctx, s.ID, protocol.VerdictAbandoned),
		c.Judge(ctx, s.ID, protocol.VerdictFixed),
		c.SetMode(ctx, s.ID, "plan"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	for what, err := range map[string]error{
		"an empty note":   c.Note(ctx, s.ID, " \n"),
		"another verdict": c.Judge(ctx, s.ID, "great"),
		"another mode":    c.SetMode(ctx, s.ID, "yolo"),
	} {
		var refused *Error
		if !errors.As(err, &refused) || refused.Code != protocol.CodeInvalidInput {
			t.Errorf("%s: %v", what, err)
		}
	}
	for _, err := range []error{c.Note(ctx, "nobody", "x"), c.Judge(ctx, "nobody", protocol.VerdictSolved)} {
		var refused *Error
		if !errors.As(err, &refused) || refused.Code != protocol.CodeSessionNotFound {
			t.Errorf("a session that is not there: %v", err)
		}
	}
	close(let)

	var note protocol.Note
	var verdicts []protocol.Verdict
	following, enough := context.WithCancel(ctx)
	c.Follow(following, s.ID, 1, func(e protocol.Event) {
		var v protocol.VerdictGiven
		switch e.Type {
		case protocol.EventSessionNote:
			err = json.Unmarshal(e.Payload, &note)
		case protocol.EventSessionVerdict:
			err = json.Unmarshal(e.Payload, &v)
			verdicts = append(verdicts, v.Verdict)
		case protocol.EventTurnCompleted:
			enough()
		}
		if err != nil {
			t.Error(err)
		}
	}, func(error) {})
	if note.Text != "went the wrong way" || len(verdicts) != 2 || verdicts[1] != protocol.VerdictFixed {
		t.Errorf("recorded %+v, %v", note, verdicts)
	}
}
