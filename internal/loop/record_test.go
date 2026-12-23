package loop

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aguinelo/dcode/internal/contextengine"
	"github.com/aguinelo/dcode/internal/policy"
	"github.com/aguinelo/dcode/internal/protocol"
	"github.com/aguinelo/dcode/internal/provider"
	"github.com/aguinelo/dcode/internal/session"
)

// direct runs a turn with no session behind it. The emit that records event
// number failAt fails.
func direct(t *testing.T, s *script, failAt int, ask func() (bool, bool, error)) ([]protocol.Event, error) {
	t.Helper()
	engine, err := New(Config{Model: model, Provider: s, Mode: policy.ModeFullAccess, Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	var log []protocol.Event
	emit := func(typ protocol.EventType, v any) error {
		if len(log) == failAt {
			return errDisk
		}
		raw, err := json.Marshal(v)
		log = append(log, protocol.Event{Seq: uint64(len(log) + 1), Type: typ, Payload: raw})
		return err
	}
	if err := emit(protocol.EventTurnStarted, protocol.TurnStarted{TurnID: "t", Text: "go"}); err != nil {
		t.Fatal(err)
	}
	return log, errors.Join(engine.Run(t.Context(), session.Turn{
		ID: "t", Session: protocol.Session{ID: "s", Model: model, Workspace: t.TempDir()},
		Events: func() []protocol.Event { return log },
		Mode:   func() policy.Pair { return askAll },
		Ask:    func(context.Context, protocol.ApprovalRequest) (bool, bool, error) { return ask() },
	}, emit))
}

var errDisk = errors.New("the disk is full")

func TestLoop_StopsWhenItCannotRecord(t *testing.T) {
	yes := func() (bool, bool, error) { return true, false, nil }
	s := func() *script {
		s := bashScript()
		s.answers[0] = slices.Insert(s.answers[0], 0, text("Hi."))
		return s
	}
	const events = 10 // turn, context, text, usage, call, end, result, text, usage, end
	for at := 1; at < events; at++ {
		if _, err := direct(t, s(), at, yes); !errors.Is(err, errDisk) {
			t.Errorf("event %d was lost: %v", at, err)
		}
	}
	if _, err := direct(t, s(), events, yes); err != nil {
		t.Errorf("with a good disk: %v", err)
	}
	if _, err := direct(t, s(), -1, func() (bool, bool, error) { return false, false, errDisk }); !errors.Is(err, errDisk) {
		t.Errorf("a question that was not recorded: %v", err)
	}
	if _, err := direct(t, &script{answers: [][]provider.StreamEvent{answer(failed(provider.ErrClassRefused, false))}}, 2, yes); !errors.Is(err, errDisk) {
		t.Errorf("a refusal that was not recorded: %v", err)
	}
}

func TestLoop_NobodyAnswered(t *testing.T) {
	s := bashScript()
	if _, err := direct(t, s, -1, func() (bool, bool, error) { return false, true, nil }); err != nil {
		t.Fatal(err)
	}
	last := s.requests[1].Messages[len(s.requests[1].Messages)-1]
	if last.ToolResult == nil || !last.ToolResult.IsError || !strings.Contains(last.ToolResult.Output, "Nobody answered") {
		t.Errorf("the model reads %+v", last)
	}
}

func TestLoop_AnAnswerWithNoEnd(t *testing.T) {
	if _, err := direct(t, &script{answers: [][]provider.StreamEvent{nil}}, -1, nil); err == nil {
		t.Error("an answer with no end was taken as whole")
	}
}

func TestIsRepeat(t *testing.T) {
	call := func(name, input string) contextengine.ToolCall {
		return contextengine.ToolCall{ID: input, Name: name, Input: json.RawMessage(input)}
	}
	a, same, b, other := call("read", `{"a":1,"b":2}`), call("read", `{ "b":2, "a":1 }`), call("read", `{"a":2}`), call("edit", `{"a":1,"b":2}`)
	for _, c := range []struct {
		history []contextengine.ToolCall
		n       int
		want    bool
	}{
		{nil, 3, false},
		{[]contextengine.ToolCall{a, a}, 3, false},
		{[]contextengine.ToolCall{a, same, a}, 3, true},
		{[]contextengine.ToolCall{b, a, same, a}, 3, true},
		{[]contextengine.ToolCall{a, a, a, b}, 3, false},
		{[]contextengine.ToolCall{a, b, a}, 3, false},
		{[]contextengine.ToolCall{a, a, other}, 3, false},
		{[]contextengine.ToolCall{a, a, a}, 0, false},
	} {
		if got := IsRepeat(c.history, c.n); got != c.want {
			t.Errorf("%v, %d: %v", c.history, c.n, got)
		}
	}
}

func TestPause(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	start := time.Now()
	pause(ctx, time.Hour)
	pause(t.Context(), time.Millisecond)
	if time.Since(start) > waitLimit {
		t.Error("an interruption waited")
	}
}
