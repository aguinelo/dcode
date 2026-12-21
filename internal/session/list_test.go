package session

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aguinelo/dcode/internal/protocol"
)

func TestStore_ListsLiveAndRecordedConversations(t *testing.T) {
	dir, workspace := t.TempDir(), t.TempDir()
	first := openTestStore(t, dir, says)
	old, err := first.Create(workspace)
	if err != nil {
		t.Fatal(err)
	}
	submit(t, old, "the first question")
	follow(t, old, protocol.EventTurnCompleted)
	submit(t, old, "another one")
	if err := closeStore(first); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond) // activity is recorded in milliseconds

	s := openTestStore(t, dir, says)
	open, err := s.Create(workspace)
	if err != nil {
		t.Fatal(err)
	}
	createSession(t, s) // another workspace

	got, err := s.List(workspace)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != open.Info().ID || got[1].ID != old.Info().ID {
		t.Fatalf("list = %+v, want the open session and then the old one", got)
	}
	if c := got[0]; !c.Live || c.State != protocol.SessionStateIdle || c.Title != "" || c.Turns != 0 {
		t.Errorf("open session = %+v", c)
	}
	if c := got[1]; c.Live || c.State != protocol.SessionStateRecorded || c.Title != "the first question" || c.Turns != 2 ||
		c.Workspace != workspace || c.Model != "test-model" || c.LastActivity.Before(c.Started) {
		t.Errorf("recorded session = %+v", c)
	}
	if all, _ := s.List(""); len(all) != 3 {
		t.Errorf("without a workspace: %d conversations, want 3", len(all))
	}
}

func TestStore_ListReadsAChangedRecordAgain(t *testing.T) {
	dir := t.TempDir()
	l, err := create(dir, testSession(), testClock)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	s := openTestStore(t, dir, says)
	for want := range 3 {
		got, err := s.List("")
		if err != nil || len(got) != 1 || got[0].Turns != want {
			t.Fatalf("list = %+v, %v; want %d turns", got, err, want)
		}
		mustAppend(t, l, protocol.EventTurnStarted, protocol.TurnStarted{TurnID: "t"})
		mustAppend(t, l, protocol.EventTurnCompleted, protocol.TurnCompleted{TurnID: "t"})
	}
}

// One bad file must not take the whole list away.
func TestStore_ListSkipsWhatItCannotRead(t *testing.T) {
	dir := t.TempDir()
	s := openTestStore(t, dir, says)
	createSession(t, s)
	for name, data := range map[string]string{"damaged.jsonl": "nope\n", "bad id.jsonl": "", "notes.txt": "x"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := s.List(""); err != nil || len(got) != 1 {
		t.Errorf("list = %+v, %v; want the good session only", got, err)
	}
	closeStore(s)
	if _, err := s.List(""); !errors.Is(err, ErrClosed) {
		t.Errorf("List after Close = %v, want ErrClosed", err)
	}
}

func TestSession_InterruptEndsOnlyTheRunningTurn(t *testing.T) {
	s := openTestStore(t, t.TempDir(), hangs)
	sess := createSession(t, s)
	sess.Interrupt() // nothing runs: nothing happens
	for range 2 {    // the session is usable after an interruption
		turn := submit(t, sess, "go")
		sess.Interrupt()
		sess.Interrupt()
		var last protocol.TurnCompleted
		for last.TurnID != turn.TurnID {
			_, more := sess.Next(sess.Info().LastSeq + 1)
			if sess.Info().State == protocol.SessionStateIdle {
				events, _ := sess.Next(sess.Info().LastSeq)
				last = decode[protocol.TurnCompleted](t, events[0])
				continue
			}
			select {
			case <-more:
			case <-time.After(waitLimit):
				t.Fatal("the turn did not stop")
			}
		}
		if last.Reason != protocol.ReasonInterrupted {
			t.Errorf("reason = %q, want interrupted", last.Reason)
		}
	}
	if n := sess.Info().LastSeq; n != 5 {
		t.Errorf("last seq = %d, want 5", n)
	}
}

func TestStore_ListAcceptsAnUncleanPath(t *testing.T) {
	workspace := t.TempDir()
	s := openTestStore(t, t.TempDir(), says)
	if _, err := s.Create(workspace + "/"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.List(workspace + "/"); err != nil || len(got) != 1 {
		t.Errorf("list = %+v, %v; want the session created with the same path", got, err)
	}
}

// A context kept after its turn would stay in the daemon until it stops.
func TestSession_AFinishedTurnReleasesItsContext(t *testing.T) {
	turns := make(chan context.Context, 1)
	s := openTestStore(t, t.TempDir(), runnerFunc(func(ctx context.Context, _ Turn, _ Emit) error {
		turns <- ctx
		return nil
	}))
	submit(t, createSession(t, s), "go")
	select {
	case <-(<-turns).Done():
	case <-time.After(time.Second):
		t.Error("the context of a finished turn is still open")
	}
}
