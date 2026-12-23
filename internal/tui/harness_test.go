package tui

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/aguinelo/dcode/internal/protocol"
)

var clock = time.Date(2026, 12, 21, 15, 0, 0, 0, time.UTC)

const workspace = "/work/projects/dcode"

// fakeDaemon keeps sessions in memory and lets a test write their events.
type fakeDaemon struct {
	mu          sync.Mutex
	logs        map[string][]protocol.Event
	changed     chan struct{}
	list        []protocol.Conversation
	submitted   []string
	interrupted int
	answers     []string // question and decision
	answerErr   error
	feedback    []string // session and what was said of it
	feedbackErr error
	created     int
	createErr   error
	submitErr   error
	listErr     error
	link        func(error) // of the last Follow
}

func newFakeDaemon() *fakeDaemon {
	return &fakeDaemon{logs: map[string][]protocol.Event{}, changed: make(chan struct{})}
}

func (d *fakeDaemon) emit(id string, typ protocol.EventType, payload any) {
	raw, err := json.Marshal(payload)
	if err != nil {
		panic(err)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.logs[id] = append(d.logs[id], protocol.Event{
		Seq: uint64(len(d.logs[id]) + 1), SessionID: id, Type: typ, At: clock, Payload: raw,
	})
	close(d.changed)
	d.changed = make(chan struct{})
}

func (d *fakeDaemon) open(id string) {
	d.emit(id, protocol.EventSessionCreated, protocol.Session{ID: id, Workspace: workspace, Model: "test-model"})
}

func (d *fakeDaemon) Create(_ context.Context, w string) (protocol.Session, error) {
	d.mu.Lock()
	d.created++
	err := d.createErr
	d.mu.Unlock()
	if err != nil {
		return protocol.Session{}, err
	}
	d.open("new")
	return protocol.Session{ID: "new", Workspace: w}, nil
}

func (d *fakeDaemon) Conversations(context.Context, string) ([]protocol.Conversation, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.list), d.listErr
}

func (d *fakeDaemon) Submit(_ context.Context, _, text string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.submitted = append(d.submitted, text)
	return d.submitErr
}

func (d *fakeDaemon) Interrupt(context.Context, string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.interrupted++
	return nil
}

func (d *fakeDaemon) Resolve(_ context.Context, id, approvalID string, decision protocol.ApprovalDecision) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.answers = append(d.answers, id+" "+approvalID+" "+string(decision))
	return d.answerErr
}

func (d *fakeDaemon) Note(_ context.Context, id, text string) error {
	return d.hear(id + " note " + text)
}

func (d *fakeDaemon) Judge(_ context.Context, id string, v protocol.Verdict) error {
	return d.hear(id + " " + string(v))
}

func (d *fakeDaemon) SetMode(_ context.Context, id, mode string) error {
	if err := d.hear(id + " mode " + mode); err != nil {
		return err
	}
	d.emit(id, protocol.EventSessionModeChanged, protocol.ModeChanged{Mode: mode})
	return nil
}

func (d *fakeDaemon) hear(said string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.feedbackErr == nil {
		d.feedback = append(d.feedback, said)
	}
	return d.feedbackErr
}

func (d *fakeDaemon) answered() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.answers)
}

func (d *fakeDaemon) Follow(ctx context.Context, id string, from uint64, onEvent func(protocol.Event), onLink func(error)) error {
	d.mu.Lock()
	_, known := d.logs[id]
	d.link = onLink
	d.mu.Unlock()
	if !known {
		return errors.New("session not found")
	}
	onLink(nil)
	for {
		d.mu.Lock()
		events, changed := d.logs[id], d.changed
		d.mu.Unlock()
		for ; from <= uint64(len(events)); from++ {
			onEvent(events[from-1])
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (d *fakeDaemon) sent() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.submitted)
}

// screen runs the model the way Bubble Tea does, without a terminal.
type screen struct {
	t      *testing.T
	m      tea.Model
	daemon *fakeDaemon
	msgs   chan tea.Msg
	ctx    context.Context
	quit   bool
	ticks  int
}

func open(t *testing.T, d *fakeDaemon, change func(*Options)) *screen {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	opts := Options{
		Daemon: d, Workspace: workspace, Version: "1.2.3", Lang: "pt-BR", Now: func() time.Time { return clock },
	}
	if change != nil {
		change(&opts)
	}
	s := &screen{t: t, m: newModel(ctx, opts), daemon: d, msgs: make(chan tea.Msg, 100), ctx: ctx}
	s.run(s.m.Init())
	s.send(tea.WindowSizeMsg{Width: 120, Height: 30})
	return s
}

func (s *screen) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		select {
		case s.msgs <- cmd():
		case <-s.ctx.Done():
		}
	}()
}

func (s *screen) send(msg tea.Msg) {
	switch msg := msg.(type) {
	case nil:
		return
	case tea.QuitMsg:
		s.quit = true
		return
	case tea.BatchMsg:
		for _, cmd := range msg {
			s.run(cmd)
		}
		return
	case tickMsg:
		s.ticks++
	}
	var cmd tea.Cmd
	s.m, cmd = s.m.Update(msg)
	s.run(cmd)
}

// until handles messages until ok holds.
func (s *screen) until(what string, ok func() bool) {
	s.t.Helper()
	timeout := time.After(5 * time.Second)
	for !ok() {
		select {
		case msg := <-s.msgs:
			s.send(msg)
		case <-timeout:
			s.t.Fatalf("never: %s\n%s", what, s.text())
		}
	}
}

func (s *screen) shows(want string) {
	s.t.Helper()
	s.until("the screen shows "+want, func() bool { return strings.Contains(s.text(), want) })
}

// settle handles what is already on its way.
func (s *screen) settle() {
	for {
		select {
		case msg := <-s.msgs:
			s.send(msg)
		case <-time.After(30 * time.Millisecond):
			return
		}
	}
}

func (s *screen) text() string    { return ansi.Strip(s.raw()) }
func (s *screen) raw() string     { return s.m.View().Content }
func (s *screen) lines() []string { return strings.Split(s.text(), "\n") }

func (s *screen) lacks(unwanted string) {
	s.t.Helper()
	if strings.Contains(s.text(), unwanted) {
		s.t.Errorf("the screen shows %q:\n%s", unwanted, s.text())
	}
}

func (s *screen) typed(text string) {
	for _, r := range text {
		s.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func (s *screen) ctrl(r rune) { s.send(tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl}) }
func (s *screen) key(c rune)  { s.send(tea.KeyPressMsg{Code: c}) }

// conversation writes a finished turn with one good call and one bad one.
func conversation(d *fakeDaemon, id string) {
	d.open(id)
	d.emit(id, protocol.EventTurnStarted, protocol.TurnStarted{TurnID: "t1", Text: "conserta o teste"})
	d.emit(id, protocol.EventMessageDelta, protocol.MessageDelta{TurnID: "t1", Text: "Vou ler "})
	d.emit(id, protocol.EventMessageDelta, protocol.MessageDelta{TurnID: "t1", Text: "o arquivo."})
	call(d, id, "c1", "read", `{"path":"internal/session/store.go"}`)
	result(d, id, "c1", true, "um\ndois\ntrês\n")
	call(d, id, "c2", "bash", `{"command":"go test ./..."}`)
	result(d, id, "c2", false, "FAIL store_test.go:12\nexit status 1\n")
	d.emit(id, protocol.EventMessageDelta, protocol.MessageDelta{TurnID: "t1", Text: "O teste falhou."})
	d.emit(id, protocol.EventTurnCompleted, protocol.TurnCompleted{TurnID: "t1", Reason: protocol.ReasonDone})
}

func call(d *fakeDaemon, id, callID, tool, input string) {
	d.emit(id, protocol.EventToolRequested, protocol.ToolRequested{TurnID: "t1", ToolCallID: callID, Name: tool, Input: json.RawMessage(input)})
}

func result(d *fakeDaemon, id, callID string, ok bool, output string) {
	d.emit(id, protocol.EventToolCompleted, protocol.ToolCompleted{ToolCallID: callID, OK: ok, Output: output})
}

func startTurn(d *fakeDaemon, id, text string) {
	d.emit(id, protocol.EventTurnStarted, protocol.TurnStarted{TurnID: "t", Text: text})
}

func endTurn(d *fakeDaemon, id, reason string) {
	d.emit(id, protocol.EventTurnCompleted, protocol.TurnCompleted{TurnID: "t", Reason: reason})
}

var past = []protocol.Conversation{
	{ID: "a", Title: "conserta o teste", Turns: 1, LastActivity: clock.Add(-20 * time.Minute)},
	{ID: "b", Title: "por que o log de eventos duplica quando reabre", Turns: 4, LastActivity: clock.Add(-26 * time.Hour)},
	{ID: "c", Title: "", Turns: 0, LastActivity: clock},
}
