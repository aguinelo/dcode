package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/aguinelo/dcode/internal/policy"
	"github.com/aguinelo/dcode/internal/protocol"
)

var (
	ErrNotFound         = errors.New("session not found")
	ErrTurnActive       = errors.New("a turn is already running in this session")
	ErrWorkspaceInvalid = errors.New("invalid workspace")
	ErrClosed           = errors.New("the daemon is stopping")
	ErrInUse            = errors.New("another daemon is using these sessions")
)

// Turn is one user input for a Runner to answer.
type Turn struct {
	ID      string
	Text    string
	Session protocol.Session

	// Mode returns what the session can do at this moment. It can change while
	// the turn runs, so it is asked for each call and never kept.
	Mode func() policy.Pair

	// Events returns all that the session has recorded, this turn included.
	Events func() []protocol.Event

	// Ask puts a question to the person and waits for the answer. A question
	// that nobody answered in time is not allowed, and expired. The IDs and the
	// deadline of the request are filled in.
	Ask func(ctx context.Context, req protocol.ApprovalRequest) (allowed, expired bool, err error)
}

// Stopped is what a Runner returns to end a turn for one of the protocol's
// reasons that is not a failure of dcode.
type Stopped string

func (s Stopped) Error() string { return "the turn stopped: " + string(s) }

// Emit records an event of the running turn. After an error the turn cannot be
// recorded, so the runner must stop. Being interrupted is not such an error:
// what a tool did until then is still recorded.
type Emit func(typ protocol.EventType, payload any) error

// Runner answers turns. The session records turn.started before Run and
// turn.completed after it; the runner emits what happens between them. Run
// must return soon after ctx is cancelled, and must not emit after returning.
type Runner interface {
	Run(ctx context.Context, turn Turn, emit Emit) error
}

// Config says how a Store works.
type Config struct {
	Dir    string // where the session logs live
	Model  string // the model new sessions report
	Runner Runner
	Log    *slog.Logger
	Mode   policy.Pair // of new sessions; zero if the runner has no use for one

	ApprovalTimeout time.Duration // DefaultApprovalTimeout if zero
}

// Store owns every session under one directory. Sessions are read from disk
// the first time they are asked for.
type Store struct {
	cfg    Config
	lock   *os.File
	ctx    context.Context // ends when the store closes
	cancel context.CancelFunc
	turns  sync.WaitGroup

	mu     sync.Mutex
	closed bool
	live   map[string]*Session
	listed map[string]listed // recorded conversations List has read
}

// OpenStore takes ownership of cfg.Dir, creating it if needed. It fails with
// ErrInUse while another store owns it: two writers would corrupt a log.
func OpenStore(cfg Config) (*Store, error) {
	if err := os.MkdirAll(cfg.Dir, 0o700); err != nil {
		return nil, fmt.Errorf("create session directory: %w", err)
	}
	lock, err := os.OpenFile(filepath.Join(cfg.Dir, ".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open session lock: %w", err)
	}
	// The system drops the lock when the process ends, however it ends.
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("%w: %s", ErrInUse, cfg.Dir)
		}
		return nil, fmt.Errorf("lock session directory: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Store{cfg: cfg, lock: lock, ctx: ctx, cancel: cancel, live: map[string]*Session{}, listed: map[string]listed{}}, nil
}

// Create starts a session on workspace, an absolute path to a directory.
func (s *Store) Create(workspace string) (*Session, error) {
	if !filepath.IsAbs(workspace) {
		return nil, fmt.Errorf("%w: %q is not an absolute path", ErrWorkspaceInvalid, workspace)
	}
	info, err := os.Stat(workspace)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrWorkspaceInvalid, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%w: %s is not a directory", ErrWorkspaceInvalid, workspace)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, ErrClosed
	}
	log, err := Create(s.cfg.Dir, protocol.Session{
		ID:        NewID(),
		State:     protocol.SessionStateIdle,
		Workspace: filepath.Clean(workspace),
		Model:     s.cfg.Model,
		Mode:      s.cfg.Mode.Name(), SandboxMode: string(s.cfg.Mode.Sandbox),
		CreatedAt: time.Now().UTC().Truncate(time.Millisecond),
	})
	if err != nil {
		return nil, err
	}
	return s.add(log), nil
}

// Get returns a session, reading it from disk if it is not in memory.
func (s *Store) Get(id string) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, ErrClosed
	}
	if sess, ok := s.live[id]; ok {
		return sess, nil
	}

	log, err := Open(s.cfg.Dir, id)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, ErrInvalidID) {
		return nil, fmt.Errorf("%w: %q", ErrNotFound, id)
	}
	if err != nil {
		return nil, err
	}
	if n := log.Dropped(); n > 0 {
		s.cfg.Log.Warn("removed an unfinished event from the session log", "session", id, "bytes", n)
	}
	if err := endOpenTurn(log); err != nil {
		return nil, errors.Join(err, log.Close())
	}
	sess := &Session{store: s, log: log}
	if s.cfg.Mode.Sandbox != "" && log.Session().SandboxMode == "" { // from before there were modes
		if err := sess.announce(s.cfg.Mode); err != nil {
			return nil, errors.Join(err, log.Close())
		}
	}
	s.live[id] = sess
	return sess, nil
}

func (s *Store) add(log *EventLog) *Session {
	sess := &Session{store: s, log: log}
	s.live[log.Session().ID] = sess
	return sess
}

// endOpenTurn completes a turn whose daemon stopped before it ended.
func endOpenTurn(log *EventLog) error {
	if log.Session().State == protocol.SessionStateIdle {
		return nil
	}
	var open protocol.TurnStarted
	for _, e := range log.Replay(1) {
		if e.Type != protocol.EventTurnStarted {
			continue
		}
		if err := json.Unmarshal(e.Payload, &open); err != nil {
			return fmt.Errorf("read %s: %w", e.Type, err)
		}
	}
	_, err := log.Append(context.Background(), protocol.EventTurnCompleted,
		protocol.TurnCompleted{TurnID: open.TurnID, Reason: protocol.ReasonDaemonRestart})
	return err
}

// Close interrupts the running turns, waits for them until ctx ends, and
// closes every log, which ends its readers.
func (s *Store) Close(ctx context.Context) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.mu.Unlock()
	s.cancel()

	var errs []error
	done := make(chan struct{})
	go func() {
		s.turns.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		errs = append(errs, fmt.Errorf("a turn did not stop in time: %w", ctx.Err()))
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sess := range s.live {
		errs = append(errs, sess.log.Close())
	}
	return errors.Join(append(errs, s.lock.Close())...)
}

// Session is one conversation. Its log holds all of its state.
type Session struct {
	store *Store
	log   *EventLog
	mu    sync.Mutex // makes checking for a turn and starting one a single step

	cancel    context.CancelFunc // ends the last turn; nil before the first
	approvals map[string]*approval
}

// Info describes the session as it is now.
func (s *Session) Info() protocol.Session { return s.log.Session() }

// Next returns the recorded events from sequence from on. See EventLog.Next.
func (s *Session) Next(from uint64) ([]protocol.Event, <-chan struct{}) { return s.log.Next(from) }

// Submit starts a turn and returns without waiting for it. The turn belongs to
// the session: it runs on whether or not anyone is reading.
func (s *Session) Submit(text string) (protocol.TurnStarted, error) {
	started := protocol.TurnStarted{TurnID: NewID(), Text: text}
	if !s.store.beginTurn() {
		return protocol.TurnStarted{}, ErrClosed
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	info := s.log.Session()
	if info.State != protocol.SessionStateIdle {
		s.store.turns.Done()
		return protocol.TurnStarted{}, ErrTurnActive
	}
	if _, err := s.log.Append(s.store.ctx, protocol.EventTurnStarted, started); err != nil {
		s.abandon(err)
		s.store.turns.Done()
		return protocol.TurnStarted{}, err
	}
	ctx, cancel := context.WithCancel(s.store.ctx)
	s.cancel = cancel
	go func() {
		defer cancel() // or the store keeps the context until it closes
		s.run(ctx, Turn{
			ID: started.TurnID, Text: text, Session: info,
			Mode:   s.Mode,
			Events: func() []protocol.Event { return s.log.Replay(1) },
			Ask: func(ctx context.Context, req protocol.ApprovalRequest) (bool, bool, error) {
				req.TurnID = started.TurnID
				return s.ask(ctx, req)
			},
		})
	}()
	return started, nil
}

// Interrupt cancels the running turn, if there is one. It does not wait: the
// turn has ended when its turn.completed is recorded.
func (s *Session) Interrupt() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}

// beginTurn counts a new turn, unless the store is closing.
func (s *Store) beginTurn() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.turns.Add(1)
	return true
}

func (s *Session) run(ctx context.Context, turn Turn) {
	defer s.store.turns.Done()

	recording := context.WithoutCancel(ctx)
	err := s.store.cfg.Runner.Run(ctx, turn, func(typ protocol.EventType, payload any) error {
		_, err := s.log.Append(recording, typ, payload)
		return err
	})

	cancelled := ctx.Err() != nil
	ctx = recording
	reason := protocol.ReasonDone
	var stopped Stopped
	switch {
	case errors.As(err, &stopped):
		reason = string(stopped)
	case err != nil && cancelled:
		reason = protocol.ReasonInterrupted
	case err != nil:
		reason = protocol.ReasonError
		if _, err := s.log.Append(ctx, protocol.EventSessionError, protocol.Error{Code: protocol.CodeInternal, Message: err.Error()}); err != nil {
			s.abandon(err)
			return
		}
	}
	if _, err := s.log.Append(ctx, protocol.EventTurnCompleted, protocol.TurnCompleted{TurnID: turn.ID, Reason: reason}); err != nil {
		s.abandon(err)
	}
}

// abandon drops a session whose log cannot be written. Closing the log ends
// its readers instead of leaving them waiting, and the next Get reads the
// session from disk again, which repairs it once the disk works.
func (s *Session) abandon(cause error) {
	id := s.log.Session().ID
	s.store.cfg.Log.Error("session log cannot be written; closing it", "session", id, "error", cause)
	if err := s.log.Close(); err != nil {
		s.store.cfg.Log.Error("close session log", "session", id, "error", err)
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	if s.store.live[id] == s {
		delete(s.store.live, id)
	}
}
