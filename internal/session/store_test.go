package session

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/aguinelo/dcode/internal/protocol"
)

const waitLimit = 5 * time.Second

type runnerFunc func(ctx context.Context, turn Turn, emit Emit) error

func (f runnerFunc) Run(ctx context.Context, turn Turn, emit Emit) error { return f(ctx, turn, emit) }

// says answers with one fragment and ends.
var says = runnerFunc(func(_ context.Context, turn Turn, emit Emit) error {
	return emit(protocol.EventMessageDelta, protocol.MessageDelta{TurnID: turn.ID, Text: "ok"})
})

// hangs runs until it is cancelled.
var hangs = runnerFunc(func(ctx context.Context, _ Turn, _ Emit) error {
	<-ctx.Done()
	return ctx.Err()
})

func openTestStore(t *testing.T, dir string, r Runner) *Store {
	t.Helper()
	s, err := OpenStore(Config{Dir: dir, Model: "test-model", Runner: r, Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	t.Cleanup(func() { closeStore(s) })
	return s
}

func closeStore(s *Store) error {
	ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
	defer cancel()
	return s.Close(ctx)
}

func createSession(t *testing.T, s *Store) *Session {
	t.Helper()
	sess, err := s.Create(t.TempDir())
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return sess
}

func submit(t *testing.T, sess *Session, text string) protocol.TurnStarted {
	t.Helper()
	turn, err := sess.Submit(text)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	return turn
}

// follow reads events from the start until one of type last, or fails.
func follow(t *testing.T, sess *Session, last protocol.EventType) []protocol.Event {
	t.Helper()
	timeout := time.After(waitLimit)
	var got []protocol.Event
	for {
		events, more := sess.Next(uint64(len(got) + 1))
		for _, e := range events {
			got = append(got, e)
			if e.Type == last {
				return got
			}
		}
		if len(events) > 0 {
			continue
		}
		if more == nil {
			t.Fatalf("log ended before %s: %v", last, types(got))
		}
		select {
		case <-more:
		case <-timeout:
			t.Fatalf("no %s in time: %v", last, types(got))
		}
	}
}

func types(events []protocol.Event) []protocol.EventType {
	var out []protocol.EventType
	for _, e := range events {
		out = append(out, e.Type)
	}
	return out
}

func decode[T any](t *testing.T, e protocol.Event) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(e.Payload, &v); err != nil {
		t.Fatalf("payload of %s: %v", e.Type, err)
	}
	return v
}

func wantTypes(t *testing.T, got []protocol.Event, want ...protocol.EventType) {
	t.Helper()
	if !reflect.DeepEqual(types(got), want) {
		t.Fatalf("events = %v, want %v", types(got), want)
	}
}

func TestEventLog_NextWaitsForTheRequestedEvent(t *testing.T) {
	l, _ := newTestLog(t)

	events, _ := l.Next(1)
	wantTypes(t, events, protocol.EventSessionCreated)

	events, more := l.Next(3)
	if len(events) != 0 || more == nil {
		t.Fatalf("Next past the end = %v, %v; want nothing yet and a channel", events, more)
	}
	mustAppend(t, l, protocol.EventTurnStarted, protocol.TurnStarted{TurnID: "t1"})
	select {
	case <-more:
	default:
		t.Fatal("append did not wake the reader")
	}
	if events, _ := l.Next(3); len(events) != 0 {
		t.Fatalf("Next(3) returned %v, which was not asked for", types(events))
	}
	mustAppend(t, l, protocol.EventTurnCompleted, protocol.TurnCompleted{TurnID: "t1"})
	events, _ = l.Next(3)
	wantTypes(t, events, protocol.EventTurnCompleted)
}

func TestEventLog_NextEndsWhenTheLogCloses(t *testing.T) {
	l, _ := newTestLog(t)
	_, more := l.Next(2)
	l.Close()

	select {
	case <-more:
	default:
		t.Fatal("close did not wake the reader")
	}
	if events, more := l.Next(1); len(events) != 1 || more != nil {
		t.Errorf("Next(1) = %d events, channel %v; want the recorded event and no channel", len(events), more)
	}
	if events, more := l.Next(2); len(events) != 0 || more != nil {
		t.Errorf("Next(2) = %d events, channel %v; want the end", len(events), more)
	}
}

func TestStore_TurnIsRecordedFromStartToEnd(t *testing.T) {
	var got Turn
	s := openTestStore(t, t.TempDir(), runnerFunc(func(ctx context.Context, turn Turn, emit Emit) error {
		got = turn
		return says(ctx, turn, emit)
	}))
	workspace := t.TempDir()
	sess, err := s.Create(workspace)
	if err != nil {
		t.Fatal(err)
	}
	if info := sess.Info(); !ValidID(info.ID) || info.Workspace != workspace || info.Model != "test-model" ||
		info.State != protocol.SessionStateIdle || info.LastSeq != 1 || info.CreatedAt.IsZero() {
		t.Fatalf("new session = %+v", info)
	}

	turn := submit(t, sess, "hello")
	events := follow(t, sess, protocol.EventTurnCompleted)

	wantTypes(t, events, protocol.EventSessionCreated, protocol.EventTurnStarted, protocol.EventMessageDelta, protocol.EventTurnCompleted)
	if started := decode[protocol.TurnStarted](t, events[1]); started != turn || started.Text != "hello" || started.TurnID == "" {
		t.Errorf("turn.started = %+v, Submit returned %+v", started, turn)
	}
	if done := decode[protocol.TurnCompleted](t, events[3]); done.TurnID != turn.TurnID || done.Reason != protocol.ReasonDone {
		t.Errorf("turn.completed = %+v", done)
	}
	if got.ID != turn.TurnID || got.Text != "hello" || got.Session.Workspace != workspace {
		t.Errorf("runner received %+v", got)
	}
	if state := sess.Info().State; state != protocol.SessionStateIdle {
		t.Errorf("state after the turn = %s", state)
	}
}

func TestStore_RefusesWorkspace(t *testing.T) {
	s := openTestStore(t, t.TempDir(), says)
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, workspace := range map[string]string{
		"empty": "", "relative": "some/dir", "missing": filepath.Join(t.TempDir(), "none"), "file": file,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := s.Create(workspace); !errors.Is(err, ErrWorkspaceInvalid) {
				t.Errorf("Create(%q) = %v, want ErrWorkspaceInvalid", workspace, err)
			}
		})
	}
}

func TestSession_OneTurnAtATime(t *testing.T) {
	s := openTestStore(t, t.TempDir(), hangs)
	sess := createSession(t, s)

	var wg sync.WaitGroup
	errs := make([]error, 20)
	for i := range errs {
		wg.Go(func() { _, errs[i] = sess.Submit("go") })
	}
	wg.Wait()

	accepted := 0
	for _, err := range errs {
		switch {
		case err == nil:
			accepted++
		case !errors.Is(err, ErrTurnActive):
			t.Errorf("Submit = %v, want ErrTurnActive", err)
		}
	}
	if accepted != 1 {
		t.Errorf("%d turns accepted, want 1", accepted)
	}
	if n := sess.Info().LastSeq; n != 2 {
		t.Errorf("last seq = %d, want 2: a refused turn must leave no event", n)
	}
}

func TestSession_AcceptsAnotherTurnAfterOneEnds(t *testing.T) {
	s := openTestStore(t, t.TempDir(), says)
	sess := createSession(t, s)
	submit(t, sess, "one")
	first := follow(t, sess, protocol.EventTurnCompleted)
	submit(t, sess, "two")

	if len(first) != 4 || sess.Info().LastSeq < 5 {
		t.Errorf("second turn was not recorded after the first")
	}
}

func TestSession_RunnerFailureIsVisible(t *testing.T) {
	s := openTestStore(t, t.TempDir(), runnerFunc(func(context.Context, Turn, Emit) error {
		return errors.New("the model is on fire")
	}))
	sess := createSession(t, s)
	submit(t, sess, "go")
	events := follow(t, sess, protocol.EventTurnCompleted)

	wantTypes(t, events, protocol.EventSessionCreated, protocol.EventTurnStarted, protocol.EventSessionError, protocol.EventTurnCompleted)
	if e := decode[protocol.Error](t, events[2]); e.Code != protocol.CodeInternal || e.Message != "the model is on fire" {
		t.Errorf("session.error = %+v", e)
	}
	if done := decode[protocol.TurnCompleted](t, events[3]); done.Reason != protocol.ReasonError {
		t.Errorf("reason = %q, want error", done.Reason)
	}
}

func TestStore_ReopensASessionFromDisk(t *testing.T) {
	dir := t.TempDir()
	first := openTestStore(t, dir, says)
	sess := createSession(t, first)
	submit(t, sess, "remember me")
	want := follow(t, sess, protocol.EventTurnCompleted)
	info := sess.Info()
	if err := closeStore(first); err != nil {
		t.Fatalf("Close: %v", err)
	}

	second := openTestStore(t, dir, says)
	again, err := second.Get(info.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got := again.Info(); !reflect.DeepEqual(got, info) {
		t.Errorf("session = %+v, want %+v", got, info)
	}
	if got, _ := again.Next(1); !reflect.DeepEqual(got, want) {
		t.Errorf("events changed after reopening:\n got %v\nwant %v", got, want)
	}
	if same, _ := second.Get(info.ID); same != again {
		t.Error("Get opened the same log twice")
	}
	submit(t, again, "and go on")
}

func TestStore_ClosingInterruptsTheTurn(t *testing.T) {
	s := openTestStore(t, t.TempDir(), hangs)
	sess := createSession(t, s)
	turn := submit(t, sess, "go")
	if err := closeStore(s); err != nil {
		t.Fatalf("Close: %v", err)
	}

	events := follow(t, sess, protocol.EventTurnCompleted)
	wantTypes(t, events, protocol.EventSessionCreated, protocol.EventTurnStarted, protocol.EventTurnCompleted)
	if done := decode[protocol.TurnCompleted](t, events[2]); done.TurnID != turn.TurnID || done.Reason != protocol.ReasonInterrupted {
		t.Errorf("turn.completed = %+v, want interrupted", done)
	}
	if _, err := sess.Submit("more"); !errors.Is(err, ErrClosed) {
		t.Errorf("Submit after Close = %v, want ErrClosed", err)
	}
	if _, err := s.Create(t.TempDir()); !errors.Is(err, ErrClosed) {
		t.Errorf("Create after Close = %v, want ErrClosed", err)
	}
	if _, err := s.Get(sess.Info().ID); !errors.Is(err, ErrClosed) {
		t.Errorf("Get after Close = %v, want ErrClosed", err)
	}
}

func TestStore_CloseGivesUpOnARunnerThatWillNotStop(t *testing.T) {
	release := make(chan struct{})
	s := openTestStore(t, t.TempDir(), runnerFunc(func(context.Context, Turn, Emit) error {
		<-release
		return nil
	}))
	defer close(release)
	submit(t, createSession(t, s), "go")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if err := s.Close(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Close = %v, want the deadline", err)
	}
}

// A daemon that died left a turn open. The turn must not vanish, and the
// session must take input again.
func TestStore_EndsATurnTheLastDaemonLeftOpen(t *testing.T) {
	dir := t.TempDir()
	l, err := create(dir, testSession(), testClock)
	if err != nil {
		t.Fatal(err)
	}
	mustAppend(t, l, protocol.EventTurnStarted, protocol.TurnStarted{TurnID: "t9", Text: "go"})
	mustAppend(t, l, protocol.EventMessageDelta, protocol.MessageDelta{TurnID: "t9", Text: "hal"})
	l.Close()

	sess, err := openTestStore(t, dir, says).Get(testID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	events, _ := sess.Next(4)
	wantTypes(t, events, protocol.EventTurnCompleted)
	if done := decode[protocol.TurnCompleted](t, events[0]); done.TurnID != "t9" || done.Reason != protocol.ReasonDaemonRestart {
		t.Errorf("turn.completed = %+v, want t9 ended by daemon_restart", done)
	}
	submit(t, sess, "again")
}

func TestStore_GetFailures(t *testing.T) {
	dir := t.TempDir()
	s := openTestStore(t, dir, says)
	for _, id := range []string{"", "../escape", testID} {
		if _, err := s.Get(id); !errors.Is(err, ErrNotFound) {
			t.Errorf("Get(%q) = %v, want ErrNotFound", id, err)
		}
	}
	if err := os.WriteFile(logPath(dir, "damaged"), []byte("not json\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get("damaged"); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("Get of a damaged log = %v, want an error that is not ErrNotFound", err)
	}
}

func TestStore_OnlyOneOwnerPerDirectory(t *testing.T) {
	dir := t.TempDir()
	first := openTestStore(t, dir, says)
	if _, err := OpenStore(Config{Dir: dir, Runner: says}); !errors.Is(err, ErrInUse) {
		t.Fatalf("second OpenStore = %v, want ErrInUse", err)
	}
	if err := closeStore(first); err != nil {
		t.Fatal(err)
	}
	openTestStore(t, dir, says)
}

// If the end of a turn cannot be written, readers must not wait for it
// forever, and the session must come back once the disk does.
func TestSession_EndOfTurnThatCannotBeWritten(t *testing.T) {
	proceed := make(chan struct{})
	s := openTestStore(t, t.TempDir(), runnerFunc(func(context.Context, Turn, Emit) error {
		<-proceed
		return nil
	}))
	sess := createSession(t, s)
	submit(t, sess, "go")
	sess.log.mu.Lock()
	sess.log.file.Close()
	sess.log.mu.Unlock()
	_, more := sess.Next(3)
	close(proceed)

	select {
	case <-more:
	case <-time.After(waitLimit):
		t.Fatal("readers were left waiting")
	}
	if _, more := sess.Next(3); more != nil {
		t.Error("the log still promises events")
	}
	if err := closeWait(s); err != nil {
		t.Fatal(err)
	}
	again, err := s.Get(sess.Info().ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if again == sess || again.Info().State != protocol.SessionStateIdle {
		t.Errorf("session did not recover: %+v", again.Info())
	}
}

// closeWait waits for running turns to finish without closing the store.
func closeWait(s *Store) error {
	done := make(chan struct{})
	go func() { s.turns.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-time.After(waitLimit):
		return errors.New("turns did not finish")
	}
}
