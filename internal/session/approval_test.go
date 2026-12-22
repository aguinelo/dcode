package session

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/aguinelo/dcode/internal/protocol"
)

type answer struct {
	allowed, expired bool
	err              error
}

// asks puts one question and reports the answer.
func asks(answers chan<- answer) Runner {
	return runnerFunc(func(ctx context.Context, turn Turn, _ Emit) error {
		allowed, expired, err := turn.Ask(ctx, protocol.ApprovalRequest{ToolCallID: "c1", Tool: "bash", Command: "make"})
		answers <- answer{allowed, expired, err}
		return ctx.Err()
	})
}

func question(t *testing.T, sess *Session) protocol.ApprovalRequest {
	t.Helper()
	events := follow(t, sess, protocol.EventApprovalRequired)
	return decode[protocol.ApprovalRequest](t, events[len(events)-1])
}

func TestApproval_TheFirstAnswerWins(t *testing.T) {
	for _, decision := range []protocol.ApprovalDecision{protocol.DecisionAllow, protocol.DecisionDeny} {
		answers := make(chan answer, 1)
		sess := createSession(t, openTestStore(t, t.TempDir(), asks(answers)))
		turn := submit(t, sess, "go")
		q := question(t, sess)
		if q.TurnID != turn.TurnID || q.ToolCallID != "c1" || q.Command != "make" || !q.ExpiresAt.After(time.Now()) {
			t.Errorf("question %+v", q)
		}
		if state := sess.Info().State; state != protocol.SessionStateBlocked {
			t.Errorf("state while asking = %s", state)
		}
		if _, err := sess.Submit("more"); !errors.Is(err, ErrTurnActive) {
			t.Errorf("Submit while asking = %v", err)
		}
		if err := sess.Resolve("other", decision); !errors.Is(err, ErrApprovalNotFound) {
			t.Errorf("another question = %v", err)
		}
		if err := sess.Resolve(q.ApprovalID, decision); err != nil {
			t.Fatal(err)
		}
		if err := sess.Resolve(q.ApprovalID, protocol.DecisionAllow); !errors.Is(err, ErrApprovalResolved) {
			t.Errorf("second answer = %v", err)
		}
		if got := <-answers; got != (answer{allowed: decision == protocol.DecisionAllow}) {
			t.Errorf("%s gave %+v", decision, got)
		}
		wantTypes(t, follow(t, sess, protocol.EventTurnCompleted), protocol.EventSessionCreated, protocol.EventTurnStarted,
			protocol.EventApprovalRequired, protocol.EventApprovalResolved, protocol.EventTurnCompleted)
	}
}

func TestApproval_NoAnswerIsNo(t *testing.T) {
	answers := make(chan answer, 1)
	s, err := OpenStore(Config{Dir: t.TempDir(), Runner: asks(answers), Log: slog.New(slog.DiscardHandler), ApprovalTimeout: 10 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeStore(s) })
	sess := createSession(t, s)
	submit(t, sess, "go")
	if got := <-answers; got != (answer{expired: true}) {
		t.Errorf("got %+v", got)
	}
	events := follow(t, sess, protocol.EventTurnCompleted)
	if r := decode[protocol.ApprovalResolved](t, events[3]); r.Decision != protocol.DecisionDeny {
		t.Errorf("resolved %+v", r)
	}
	if err := sess.Resolve(question(t, sess).ApprovalID, protocol.DecisionAllow); !errors.Is(err, ErrApprovalExpired) {
		t.Errorf("late answer = %v", err)
	}
}

func TestApproval_InterruptingIsNo(t *testing.T) {
	answers := make(chan answer, 1)
	sess := createSession(t, openTestStore(t, t.TempDir(), asks(answers)))
	submit(t, sess, "go")
	question(t, sess)
	sess.Interrupt()
	if got := <-answers; got != (answer{}) {
		t.Errorf("got %+v", got)
	}
	events := follow(t, sess, protocol.EventTurnCompleted)
	if done := decode[protocol.TurnCompleted](t, events[len(events)-1]); done.Reason != protocol.ReasonInterrupted || len(events) != 5 {
		t.Errorf("events %v, reason %s", types(events), done.Reason)
	}
}

func TestSession_RecordsWhatHappenedAfterTheInterruption(t *testing.T) {
	sess := createSession(t, openTestStore(t, t.TempDir(), runnerFunc(func(ctx context.Context, turn Turn, emit Emit) error {
		<-ctx.Done()
		if n := len(turn.Events()); n != 2 {
			t.Errorf("the turn sees %d events", n)
		}
		if err := says(ctx, turn, emit); err != nil {
			t.Errorf("emit after the interruption: %v", err)
		}
		return ctx.Err()
	})))
	submit(t, sess, "go")
	sess.Interrupt()
	wantTypes(t, follow(t, sess, protocol.EventTurnCompleted), protocol.EventSessionCreated, protocol.EventTurnStarted,
		protocol.EventMessageDelta, protocol.EventTurnCompleted)
}

func TestSession_StoppedGivesTheReason(t *testing.T) {
	sess := createSession(t, openTestStore(t, t.TempDir(), runnerFunc(func(context.Context, Turn, Emit) error {
		return Stopped(protocol.ReasonRepeatLoop)
	})))
	submit(t, sess, "go")
	events := follow(t, sess, protocol.EventTurnCompleted)
	wantTypes(t, events, protocol.EventSessionCreated, protocol.EventTurnStarted, protocol.EventTurnCompleted)
	if done := decode[protocol.TurnCompleted](t, events[2]); done.Reason != protocol.ReasonRepeatLoop {
		t.Errorf("reason %q", done.Reason)
	}
}

func TestStore_EndsATurnThatWasAskingWhenTheDaemonDied(t *testing.T) {
	dir := t.TempDir()
	l, err := create(dir, testSession(), testClock)
	if err != nil {
		t.Fatal(err)
	}
	mustAppend(t, l, protocol.EventTurnStarted, protocol.TurnStarted{TurnID: "t9"})
	mustAppend(t, l, protocol.EventApprovalRequired, protocol.ApprovalRequest{ApprovalID: "a1", TurnID: "t9"})
	l.Close()
	sess, err := openTestStore(t, dir, says).Get(testID)
	if err != nil {
		t.Fatal(err)
	}
	if state := sess.Info().State; state != protocol.SessionStateIdle {
		t.Errorf("state %s", state)
	}
	if err := sess.Resolve("a1", protocol.DecisionAllow); !errors.Is(err, ErrApprovalNotFound) {
		t.Errorf("answer to a dead question = %v", err)
	}
}
