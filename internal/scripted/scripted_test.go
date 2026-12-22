package scripted

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/aguinelo/dcode/internal/protocol"
	"github.com/aguinelo/dcode/internal/session"
)

func TestRunner_PlaysTextAndOneTool(t *testing.T) {
	var text strings.Builder
	var deltas int
	var asked, answered string
	err := Runner{}.Run(context.Background(), session.Turn{Session: protocol.Session{Model: Model}, ID: "t1", Text: "go"}, func(typ protocol.EventType, payload any) error {
		switch p := payload.(type) {
		case protocol.MessageDelta:
			deltas++
			text.WriteString(p.Text)
			if p.TurnID != "t1" {
				t.Errorf("delta of turn %q", p.TurnID)
			}
		case protocol.ToolRequested:
			asked = p.ToolCallID
			if p.TurnID != "t1" || p.Name == "" || !json.Valid(p.Input) {
				t.Errorf("tool.requested = %+v", p)
			}
		case protocol.ToolCompleted:
			answered = p.ToolCallID
			if asked == "" {
				t.Error("tool completed before it was requested")
			}
		default:
			t.Errorf("unexpected %s", typ)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if deltas < 5 {
		t.Errorf("%d fragments, want the text to arrive in pieces", deltas)
	}
	if asked == "" || asked != answered {
		t.Errorf("tool call %q was answered as %q", asked, answered)
	}
	if !strings.Contains(text.String(), "not a model") {
		t.Errorf("the text does not say it is a script: %q", text.String())
	}
}

func TestRunner_StopsWhenCancelled(t *testing.T) {
	total := 0
	count := func(protocol.EventType, any) error { total++; return nil }
	if err := (Runner{}).Run(context.Background(), session.Turn{Session: protocol.Session{Model: Model}}, count); err != nil {
		t.Fatal(err)
	}
	for stopAt := 1; stopAt < total; stopAt++ {
		ctx, cancel := context.WithCancel(context.Background())
		n := 0
		err := Runner{}.Run(ctx, session.Turn{Session: protocol.Session{Model: Model}}, func(protocol.EventType, any) error {
			if n++; n == stopAt {
				cancel()
			}
			return nil
		})
		if !errors.Is(err, context.Canceled) || n != stopAt {
			t.Fatalf("cancelled at event %d: Run = %v after %d events", stopAt, err, n)
		}
	}
}

func TestRunner_CancelCutsTheDelayShort(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := Runner{Delay: time.Minute}.Run(ctx, session.Turn{Session: protocol.Session{Model: Model}}, func(protocol.EventType, any) error { return nil })
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 5*time.Second {
		t.Errorf("Run = %v after %s", err, time.Since(start))
	}
}

func TestRunner_StopsWhenAnEventCannotBeRecorded(t *testing.T) {
	full := errors.New("disk is full")
	for failAt := 1; failAt <= 25; failAt++ {
		n := 0
		err := Runner{}.Run(context.Background(), session.Turn{Session: protocol.Session{Model: Model}}, func(protocol.EventType, any) error {
			if n++; n == failAt {
				return full
			}
			return nil
		})
		if !errors.Is(err, full) || n != failAt {
			t.Fatalf("failing event %d: Run = %v after %d events", failAt, err, n)
		}
	}
}

func TestRunner_RefusesAConversationWithAModel(t *testing.T) {
	err := Runner{}.Run(t.Context(), session.Turn{Session: protocol.Session{Model: "claude-x"}}, nil)
	if err == nil || !strings.Contains(err.Error(), "claude-x") {
		t.Errorf("got %v", err)
	}
}
