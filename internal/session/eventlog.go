// Package session owns sessions and their append-only event logs.
package session

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/aguinelo/dcode/internal/protocol"
)

// logFile is what the log needs from the file it appends to.
type logFile interface {
	io.WriteCloser
	Truncate(size int64) error
}

// EventLog is the append-only log of one session, kept as one JSON event per
// line. The log is the session: everything else is derived from it.
//
// It is safe for concurrent use inside one process. Two processes must not
// open the same log.
type EventLog struct {
	now     func() time.Time
	dropped int

	mu      sync.Mutex
	file    logFile
	size    int64 // bytes of complete events in the file
	events  []protocol.Event
	session protocol.Session
	broken  error // set when the file can no longer be trusted
	closed  bool
	changed chan struct{} // closed by the next append or by Close; nil if nobody waits
}

// Create starts the log of a new session in dir, with session.created as its
// first event. It fails if the session already has a log.
func Create(dir string, s protocol.Session) (*EventLog, error) {
	return create(dir, s, time.Now)
}

func create(dir string, s protocol.Session, now func() time.Time) (*EventLog, error) {
	if !ValidID(s.ID) {
		return nil, fmt.Errorf("%w: %q", ErrInvalidID, s.ID)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create session directory: %w", err)
	}
	path := logPath(dir, s.ID)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("create session log: %w", err)
	}

	l := &EventLog{now: now, file: f, session: protocol.Session{ID: s.ID}}
	if _, err := l.Append(context.Background(), protocol.EventSessionCreated, s); err != nil {
		// The file is ours and holds no event, so it must not block a retry.
		return nil, errors.Join(err, f.Close(), os.Remove(path))
	}
	return l, nil
}

// Open reads the log of an existing session and continues it.
//
// A last line with no newline is an event whose write never finished, so no
// caller was told it exists. Open removes it and reports its size in Dropped.
// Any other damage is an error, and leaves the file as it was.
func Open(dir, id string) (*EventLog, error) {
	l, err := readLog(dir, id)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(logPath(dir, id), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return nil, fmt.Errorf("open session log: %w", err)
	}
	if l.dropped > 0 {
		if err := f.Truncate(l.size); err != nil {
			return nil, errors.Join(fmt.Errorf("remove unfinished event: %w", err), f.Close())
		}
	}
	l.file = f
	return l, nil
}

// readLog reads a log without changing it. The result has no file, so it
// cannot be appended to.
func readLog(dir, id string) (*EventLog, error) {
	if !ValidID(id) {
		return nil, fmt.Errorf("%w: %q", ErrInvalidID, id)
	}
	path := logPath(dir, id)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read session log: %w", err)
	}
	complete := data[:bytes.LastIndexByte(data, '\n')+1]

	l := &EventLog{
		now:     time.Now,
		dropped: len(data) - len(complete),
		size:    int64(len(complete)),
		session: protocol.Session{ID: id},
	}
	for line := range bytes.Lines(complete) {
		if err := l.load(line); err != nil {
			return nil, fmt.Errorf("session log %s is damaged: line %d: %w", path, len(l.events)+1, err)
		}
	}
	if len(l.events) == 0 {
		return nil, fmt.Errorf("session log %s is damaged: no %s event", path, protocol.EventSessionCreated)
	}
	return l, nil
}

func (l *EventLog) load(line []byte) error {
	var e protocol.Event
	if err := json.Unmarshal(line, &e); err != nil {
		return err
	}
	if want := uint64(len(l.events) + 1); e.Seq != want {
		return fmt.Errorf("seq is %d, want %d", e.Seq, want)
	}
	if e.SessionID != l.session.ID {
		return fmt.Errorf("event belongs to session %q", e.SessionID)
	}
	next, err := advance(l.session, e)
	if err != nil {
		return err
	}
	l.events = append(l.events, e)
	l.session = next
	return nil
}

// Append records an event and returns it as recorded. The event reaches the
// file before the log, so a failed append leaves no trace and no gap.
func (l *EventLog) Append(ctx context.Context, typ protocol.EventType, payload any) (protocol.Event, error) {
	if err := ctx.Err(); err != nil {
		return protocol.Event{}, fmt.Errorf("append %s: %w", typ, err)
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return protocol.Event{}, fmt.Errorf("append %s: %w", typ, err)
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if l.broken != nil {
		return protocol.Event{}, fmt.Errorf("append %s: session log stopped by an earlier failure: %w", typ, l.broken)
	}
	e := protocol.Event{
		Seq:       uint64(len(l.events) + 1),
		SessionID: l.session.ID,
		Type:      typ,
		At:        l.now().UTC().Truncate(time.Millisecond),
		Payload:   raw,
	}
	next, err := advance(l.session, e)
	if err != nil {
		return protocol.Event{}, fmt.Errorf("append %s: %w", typ, err)
	}
	line, err := json.Marshal(e)
	if err != nil {
		return protocol.Event{}, fmt.Errorf("append %s: %w", typ, err)
	}
	line = append(line, '\n')

	if _, err := l.file.Write(line); err != nil {
		// Part of the line may be on disk. If it stayed, the next event would
		// be glued to it.
		if undo := l.file.Truncate(l.size); undo != nil {
			err = errors.Join(err, undo)
			l.broken = err
		}
		return protocol.Event{}, fmt.Errorf("append %s: %w", typ, err)
	}
	l.size += int64(len(line))
	l.events = append(l.events, e)
	l.session = next
	l.wake()
	return e, nil
}

// advance returns the session as it stands after e.
func advance(s protocol.Session, e protocol.Event) (protocol.Session, error) {
	if (e.Seq == 1) != (e.Type == protocol.EventSessionCreated) {
		return s, fmt.Errorf("%s cannot be event %d: a log starts with one %s", e.Type, e.Seq, protocol.EventSessionCreated)
	}
	switch e.Type {
	case protocol.EventSessionCreated:
		id := s.ID
		if err := json.Unmarshal(e.Payload, &s); err != nil {
			return s, fmt.Errorf("read %s: %w", e.Type, err)
		}
		if s.ID != id {
			return s, fmt.Errorf("%s describes session %q", e.Type, s.ID)
		}
	case protocol.EventSessionModeChanged:
		var p protocol.ModeChanged
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return s, fmt.Errorf("read %s: %w", e.Type, err)
		}
		s.Mode, s.SandboxMode = p.Mode, p.SandboxMode
	case protocol.EventTurnStarted, protocol.EventApprovalResolved:
		s.State = protocol.SessionStateRunning
	case protocol.EventApprovalRequired:
		s.State = protocol.SessionStateBlocked
	case protocol.EventTurnCompleted:
		s.State = protocol.SessionStateIdle
	}
	s.LastSeq = e.Seq
	return s, nil
}

// Replay returns the events recorded so far, starting at sequence from. The
// caller must not modify them.
func (l *EventLog) Replay(from uint64) []protocol.Event {
	l.mu.Lock()
	defer l.mu.Unlock()

	n := uint64(len(l.events))
	start := min(max(from, 1)-1, n)
	return l.events[start:n:n] // capped, so a caller's append copies
}

// Next returns the events from sequence from on. If there are none yet, it
// returns a channel that is closed when the log changes, and the caller asks
// again. No events and no channel means that no more will come.
//
// Readers keep their own position and pull, so a slow one never delays Append
// and costs no memory.
func (l *EventLog) Next(from uint64) ([]protocol.Event, <-chan struct{}) {
	l.mu.Lock()
	defer l.mu.Unlock()

	n := uint64(len(l.events))
	if start := max(from, 1) - 1; start < n {
		return l.events[start:n:n], nil
	}
	if l.closed {
		return nil, nil
	}
	if l.changed == nil {
		l.changed = make(chan struct{})
	}
	return nil, l.changed
}

// wake tells waiting readers that the log changed. The caller holds l.mu.
func (l *EventLog) wake() {
	if l.changed != nil {
		close(l.changed)
		l.changed = nil
	}
}

// Session returns the session as the log describes it.
func (l *EventLog) Session() protocol.Session {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.session
}

// Dropped returns the size in bytes of the unfinished event Open removed, or
// zero. The caller should report it.
func (l *EventLog) Dropped() int { return l.dropped }

// Close closes the file and ends the readers. The recorded events stay
// readable. Closing twice does nothing.
func (l *EventLog) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	l.closed = true
	l.wake()
	return l.file.Close()
}

func logPath(dir, id string) string {
	return filepath.Join(dir, id+".jsonl")
}
