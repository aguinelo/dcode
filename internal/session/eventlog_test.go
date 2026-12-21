package session

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aguinelo/dcode/internal/protocol"
)

var update = flag.Bool("update", false, "rewrite golden files")

const (
	goldenPath = "testdata/session.jsonl"
	testID     = "01JFMZ7Q8R9S0T1V2W3X4Y5Z6A"
)

var testTime = time.Date(2026, 12, 21, 13, 0, 0, 123_000_000, time.UTC)

func testClock() time.Time { return testTime.Add(456 * time.Microsecond) }

func testSession() protocol.Session {
	return protocol.Session{
		ID:        testID,
		State:     protocol.SessionStateIdle,
		Workspace: "/work/dcode",
		Model:     "test-model",
		CreatedAt: testTime,
	}
}

// newTestLog creates a log in a fresh directory, and returns that directory.
func newTestLog(t *testing.T) (*EventLog, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "sessions")
	l, err := create(dir, testSession(), testClock)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	return l, dir
}

func mustAppend(t *testing.T, l *EventLog, typ protocol.EventType, payload any) protocol.Event {
	t.Helper()
	e, err := l.Append(context.Background(), typ, payload)
	if err != nil {
		t.Fatalf("Append(%s): %v", typ, err)
	}
	return e
}

// appendOneOfEach writes every event type v0 has. The payloads carry what JSON
// encoding likes to change: HTML characters, newlines, and spaced raw input.
func appendOneOfEach(t *testing.T, l *EventLog) {
	t.Helper()
	mustAppend(t, l, protocol.EventTurnStarted, protocol.TurnStarted{TurnID: "t1", Text: "corrige <main> & roda\nde novo"})
	mustAppend(t, l, protocol.EventMessageDelta, protocol.MessageDelta{TurnID: "t1", Text: "Vou ler."})
	mustAppend(t, l, protocol.EventToolRequested, protocol.ToolRequested{
		TurnID: "t1", ToolCallID: "c1", Name: "read", Input: json.RawMessage(`{ "path": "a<b>.go" }`),
	})
	mustAppend(t, l, protocol.EventToolCompleted, protocol.ToolCompleted{ToolCallID: "c1", OK: true, Output: "package main\n"})
	mustAppend(t, l, protocol.EventTurnCompleted, protocol.TurnCompleted{TurnID: "t1", Reason: protocol.ReasonDone})
	mustAppend(t, l, protocol.EventSessionError, protocol.Error{Code: "internal", Message: "disk is full"})
}

func TestEventLog_WritesGolden(t *testing.T) {
	l, dir := newTestLog(t)
	appendOneOfEach(t, l)

	got, err := os.ReadFile(filepath.Join(dir, testID+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.WriteFile(goldenPath, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("log differs from %s\ngot:\n%s\nwant:\n%s", goldenPath, got, want)
	}
}

func TestEventLog_ReopenRebuildsTheSession(t *testing.T) {
	l, dir := newTestLog(t)
	appendOneOfEach(t, l)
	live, liveSession := l.Replay(1), l.Session()
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(dir, testID)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer reopened.Close()

	if got := reopened.Replay(1); !reflect.DeepEqual(got, live) {
		t.Errorf("replay after reopening differs from the live log\ngot:  %+v\nwant: %+v", got, live)
	}
	want := testSession()
	want.LastSeq = 7
	if got := reopened.Session(); got != want || got != liveSession {
		t.Errorf("session = %+v, want %+v (live was %+v)", got, want, liveSession)
	}
	if reopened.Dropped() != 0 {
		t.Errorf("Dropped = %d, want 0", reopened.Dropped())
	}

	if e := mustAppend(t, reopened, protocol.EventTurnStarted, protocol.TurnStarted{TurnID: "t2"}); e.Seq != 8 {
		t.Errorf("seq after reopening = %d, want 8", e.Seq)
	}
}

func TestEventLog_SessionStateFollowsTheTurn(t *testing.T) {
	l, dir := newTestLog(t)
	mustAppend(t, l, protocol.EventTurnStarted, protocol.TurnStarted{TurnID: "t1"})
	if got := l.Session().State; got != protocol.SessionStateRunning {
		t.Errorf("state during a turn = %q, want running", got)
	}
	l.Close()

	reopened, err := Open(dir, testID)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if got := reopened.Session().State; got != protocol.SessionStateRunning {
		t.Errorf("state of a log cut mid-turn = %q, want running", got)
	}
	mustAppend(t, reopened, protocol.EventTurnCompleted, protocol.TurnCompleted{TurnID: "t1", Reason: protocol.ReasonDaemonRestart})
	if got := reopened.Session().State; got != protocol.SessionStateIdle {
		t.Errorf("state after the turn = %q, want idle", got)
	}
}

func TestEventLog_ConcurrentAppendsLeaveNoGap(t *testing.T) {
	l, dir := newTestLog(t)
	const n = 1000

	var wg sync.WaitGroup
	for range n - 1 { // session.created is the first
		wg.Go(func() {
			if _, err := l.Append(context.Background(), protocol.EventMessageDelta, protocol.MessageDelta{TurnID: "t1", Text: "x"}); err != nil {
				t.Errorf("Append: %v", err)
			}
		})
	}
	wg.Wait()

	events := l.Replay(1)
	if len(events) != n {
		t.Fatalf("got %d events, want %d", len(events), n)
	}
	for i, e := range events {
		if e.Seq != uint64(i+1) {
			t.Fatalf("event %d has seq %d", i, e.Seq)
		}
	}
	l.Close()
	reopened, err := Open(dir, testID)
	if err != nil {
		t.Fatalf("the file does not match the sequence: %v", err)
	}
	reopened.Close()
}

func TestEventLog_ReplayFrom(t *testing.T) {
	l, _ := newTestLog(t)
	appendOneOfEach(t, l)

	tests := []struct {
		from      uint64
		wantFirst uint64
		wantLen   int
	}{
		{from: 0, wantFirst: 1, wantLen: 7},
		{from: 1, wantFirst: 1, wantLen: 7},
		{from: 5, wantFirst: 5, wantLen: 3},
		{from: 7, wantFirst: 7, wantLen: 1},
		{from: 8, wantLen: 0},
		{from: 1 << 63, wantLen: 0},
	}
	for _, tt := range tests {
		got := l.Replay(tt.from)
		if len(got) != tt.wantLen {
			t.Errorf("Replay(%d) returned %d events, want %d", tt.from, len(got), tt.wantLen)
			continue
		}
		if len(got) > 0 && got[0].Seq != tt.wantFirst {
			t.Errorf("Replay(%d) starts at %d, want %d", tt.from, got[0].Seq, tt.wantFirst)
		}
	}

	snapshot := l.Replay(7)
	mustAppend(t, l, protocol.EventMessageDelta, protocol.MessageDelta{})
	_ = append(snapshot, protocol.Event{Seq: 99})
	if got := l.Replay(8)[0].Seq; got != 8 {
		t.Errorf("a caller appending to a replay changed the log: seq = %d, want 8", got)
	}
}

func TestEventLog_UnfinishedLastLineIsDroppedAndReported(t *testing.T) {
	l, dir := newTestLog(t)
	mustAppend(t, l, protocol.EventTurnStarted, protocol.TurnStarted{TurnID: "t1"})
	l.Close()

	const torn = `{"seq":3,"session_id":"01JF`
	path := filepath.Join(dir, testID+".jsonl")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(torn); err != nil {
		t.Fatal(err)
	}
	f.Close()

	reopened, err := Open(dir, testID)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got := reopened.Dropped(); got != len(torn) {
		t.Errorf("Dropped = %d, want %d", got, len(torn))
	}
	if e := mustAppend(t, reopened, protocol.EventTurnCompleted, protocol.TurnCompleted{TurnID: "t1"}); e.Seq != 3 {
		t.Errorf("seq = %d, want 3", e.Seq)
	}
	reopened.Close()

	again, err := Open(dir, testID)
	if err != nil {
		t.Fatalf("the log is corrupt after recovery: %v", err)
	}
	defer again.Close()
	if again.Dropped() != 0 || len(again.Replay(1)) != 3 {
		t.Errorf("Dropped = %d with %d events, want 0 with 3", again.Dropped(), len(again.Replay(1)))
	}
}

func TestOpen_RefusesADamagedLog(t *testing.T) {
	const (
		created = `{"seq":1,"session_id":"` + testID + `","type":"session.created","at":"2026-12-21T13:00:00Z","payload":{"id":"` + testID + `"}}` + "\n"
		delta   = `{"seq":2,"session_id":"` + testID + `","type":"message.delta","at":"2026-12-21T13:00:00Z","payload":{}}` + "\n"
	)
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{"empty file", "", "no session.created"},
		{"other first event", strings.Replace(delta, `"seq":2`, `"seq":1`, 1), "line 1"},
		{"invalid JSON in the middle", created + "garbage\n" + delta, "line 2"},
		{"gap in the sequence", created + strings.Replace(delta, `"seq":2`, `"seq":3`, 1), "line 2"},
		{"repeated sequence", created + delta + delta, "line 3"},
		{"event of another session", created + strings.Replace(delta, testID, "other", 1), "line 2"},
		{"session.created that is not a session", strings.Replace(created, `{"id":"`+testID+`"}`, `[]`, 1), "line 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, testID+".jsonl")
			if err := os.WriteFile(path, []byte(tt.content), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := Open(dir, testID)
			if err == nil {
				t.Fatal("Open accepted a damaged log")
			}
			if !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), path) {
				t.Errorf("error = %q, want it to name %q and the file", err, tt.want)
			}
			if after, _ := os.ReadFile(path); string(after) != tt.content {
				t.Error("Open changed a log it refused")
			}
		})
	}
}

func TestEventLog_FilesArePrivate(t *testing.T) {
	_, dir := newTestLog(t)
	for path, want := range map[string]fs.FileMode{dir: 0o700, filepath.Join(dir, testID+".jsonl"): 0o600} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s has mode %o, want %o", path, got, want)
		}
	}
}

func TestCreateAndOpen_RefuseBadInput(t *testing.T) {
	_, dir := newTestLog(t)

	if _, err := Create(dir, testSession()); !errors.Is(err, fs.ErrExist) {
		t.Errorf("Create over an existing log: err = %v, want fs.ErrExist", err)
	}
	if _, err := Open(dir, "01JFMZ7Q8R9S0T1V2W3X4Y5Z6B"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Open of a missing log: err = %v, want fs.ErrNotExist", err)
	}
	for _, id := range []string{"", "..", "../escape", "a/b", `a\b`, "a.b", "a b"} {
		if _, err := Open(dir, id); !errors.Is(err, ErrInvalidID) {
			t.Errorf("Open(%q): err = %v, want ErrInvalidID", id, err)
		}
		if _, err := Create(dir, protocol.Session{ID: id}); !errors.Is(err, ErrInvalidID) {
			t.Errorf("Create(%q): err = %v, want ErrInvalidID", id, err)
		}
	}

	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(blocked, testSession()); err == nil {
		t.Error("Create inside a regular file succeeded")
	}
}

func TestAppend_FailureRecordsNothing(t *testing.T) {
	l, _ := newTestLog(t)

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := l.Append(canceled, protocol.EventMessageDelta, protocol.MessageDelta{}); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled context: err = %v", err)
	}
	if _, err := l.Append(context.Background(), protocol.EventMessageDelta, make(chan int)); err == nil {
		t.Error("a payload that is not JSON was accepted")
	}
	if e := mustAppend(t, l, protocol.EventMessageDelta, protocol.MessageDelta{}); e.Seq != 2 {
		t.Errorf("seq after failed appends = %d, want 2", e.Seq)
	}
}

// failingFile writes half of the next event and fails, as a full disk does.
type failingFile struct {
	*os.File
	failWrites  int
	truncateErr error
}

var errDiskFull = errors.New("disk full")

func (f *failingFile) Write(p []byte) (int, error) {
	if f.failWrites == 0 {
		return f.File.Write(p)
	}
	f.failWrites--
	n, _ := f.File.Write(p[:len(p)/2])
	return n, errDiskFull
}

func (f *failingFile) Truncate(size int64) error {
	if f.truncateErr != nil {
		return f.truncateErr
	}
	return f.File.Truncate(size)
}

func TestAppend_RecoversFromAPartialWrite(t *testing.T) {
	l, dir := newTestLog(t)
	l.file = &failingFile{File: l.file.(*os.File), failWrites: 1}

	if _, err := l.Append(context.Background(), protocol.EventMessageDelta, protocol.MessageDelta{Text: "lost"}); !errors.Is(err, errDiskFull) {
		t.Fatalf("err = %v, want errDiskFull", err)
	}
	if got := len(l.Replay(1)); got != 1 {
		t.Errorf("a failed event is in the log: %d events, want 1", got)
	}
	if e := mustAppend(t, l, protocol.EventMessageDelta, protocol.MessageDelta{Text: "kept"}); e.Seq != 2 {
		t.Errorf("seq = %d, want 2", e.Seq)
	}
	l.Close()

	reopened, err := Open(dir, testID)
	if err != nil {
		t.Fatalf("the partial write corrupted the log: %v", err)
	}
	defer reopened.Close()
	if got := len(reopened.Replay(1)); got != 2 {
		t.Errorf("got %d events, want 2", got)
	}
}

func TestAppend_StopsWhenThePartialWriteCannotBeUndone(t *testing.T) {
	l, _ := newTestLog(t)
	l.file = &failingFile{File: l.file.(*os.File), failWrites: 1, truncateErr: errors.New("read-only")}

	for i := range 2 {
		_, err := l.Append(context.Background(), protocol.EventMessageDelta, protocol.MessageDelta{})
		if !errors.Is(err, errDiskFull) {
			t.Errorf("append %d: err = %v, want errDiskFull", i, err)
		}
	}
	if got := len(l.Replay(1)); got != 1 {
		t.Errorf("got %d events, want 1", got)
	}
}
