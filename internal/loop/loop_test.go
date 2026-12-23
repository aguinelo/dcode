package loop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aguinelo/dcode/internal/contextengine"
	"github.com/aguinelo/dcode/internal/policy"
	"github.com/aguinelo/dcode/internal/protocol"
	"github.com/aguinelo/dcode/internal/provider"
	"github.com/aguinelo/dcode/internal/session"
)

const (
	model     = "claude-opus-5-6"
	waitLimit = 5 * time.Second
)

// script is a model that gives the next answer at each call.
type script struct {
	mu       sync.Mutex
	answers  [][]provider.StreamEvent
	requests []provider.Request
	hang     chan struct{} // closed when the last answer is out; then the stream stays open
}

func (s *script) Limits() provider.Limits { return provider.Limits{MaxIterations: 6} }

func (s *script) Stream(ctx context.Context, req provider.Request) (<-chan provider.StreamEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, req)
	if len(s.answers) == 0 {
		return nil, errors.New("the script has no more answers")
	}
	events, last := s.answers[0], len(s.answers) == 1
	if !last || s.hang != nil {
		s.answers = s.answers[1:]
	}
	out := make(chan provider.StreamEvent)
	go func() {
		defer close(out)
		for _, e := range events {
			out <- e
		}
		if last && s.hang != nil {
			close(s.hang)
			<-ctx.Done()
			out <- failed(provider.ErrClassCanceled, false)
		}
	}()
	return out, nil
}

func text(s string) provider.StreamEvent {
	return provider.StreamEvent{Type: provider.EventTextDelta, Text: s}
}

func calls(id, tool string, input any) provider.StreamEvent {
	raw, err := json.Marshal(input)
	if err != nil {
		panic(err)
	}
	return provider.StreamEvent{Type: provider.EventToolCall, ToolCall: &contextengine.ToolCall{ID: id, Name: tool, Input: raw}}
}

func done(raw string) provider.StreamEvent {
	return provider.StreamEvent{Type: provider.EventDone, Usage: &provider.Usage{}, Raw: json.RawMessage(`["` + raw + `"]`)}
}

func failed(class provider.ErrorClass, retry bool) provider.StreamEvent {
	return provider.StreamEvent{Type: provider.EventError, Err: &provider.ProviderError{Class: class, Message: "it says " + string(class), Retryable: retry}}
}

func answer(events ...provider.StreamEvent) []provider.StreamEvent { return events }

type in map[string]any

type bench struct {
	t         *testing.T
	workspace string
	script    *script
	store     *session.Store
	session   *session.Session
	read      int
}

func newBench(t *testing.T, s *script) *bench { t.Helper(); return newBenchWith(t, s, Config{}) }

// newBenchWith is a session in the mode that has the sandbox of cfg. With none,
// it is assist where nothing can hold a command, so only what a person allows
// to leave the sandbox runs.
func newBenchWith(t *testing.T, s *script, cfg Config) *bench {
	t.Helper()
	mode, _ := policy.Named("assist")
	if cfg.Mode == "" {
		cfg.Mode = policy.ModeFullAccess
	} else {
		mode.Sandbox = cfg.Mode
	}
	return newBenchIn(t, s, cfg, mode)
}

func newBenchIn(t *testing.T, s *script, cfg Config, mode policy.Pair) *bench {
	t.Helper()
	cfg.Model, cfg.Provider, cfg.Log = model, s, slog.New(slog.DiscardHandler)
	engine, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	engine.pause = func(context.Context, time.Duration) {}
	store, err := session.OpenStore(session.Config{Dir: t.TempDir(), Model: model, Mode: mode, Runner: engine, Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
		defer cancel()
		store.Close(ctx)
	})
	b := &bench{t: t, workspace: t.TempDir(), script: s, store: store}
	if b.session, err = store.Create(b.workspace); err != nil {
		t.Fatal(err)
	}
	return b
}

// another goes on in a new session on the same workspace.
func (b *bench) another() {
	b.t.Helper()
	var err error
	if b.session, err = b.store.Create(b.workspace); err != nil {
		b.t.Fatal(err)
	}
	b.read = 0
}

func (b *bench) write(name, content string) {
	b.t.Helper()
	if err := os.WriteFile(filepath.Join(b.workspace, name), []byte(content), 0o644); err != nil {
		b.t.Fatal(err)
	}
}

func (b *bench) submit(text string) {
	b.t.Helper()
	if _, err := b.session.Submit(text); err != nil {
		b.t.Fatal(err)
	}
}

// until returns the new events up to the first of a type.
func (b *bench) until(typ protocol.EventType) []protocol.Event {
	b.t.Helper()
	timeout := time.After(waitLimit)
	var got []protocol.Event
	for {
		events, more := b.session.Next(uint64(b.read + 1))
		for _, e := range events {
			b.read++
			got = append(got, e)
			if e.Type == typ {
				return got
			}
		}
		if len(events) > 0 {
			continue
		}
		select {
		case <-more:
		case <-timeout:
			b.t.Fatalf("no %s; got %s", typ, kinds(got))
		}
	}
}

func (b *bench) turn(text string) []protocol.Event {
	b.t.Helper()
	b.submit(text)
	return b.until(protocol.EventTurnCompleted)
}

func kinds(events []protocol.Event) string {
	var all []string
	for _, e := range events {
		all = append(all, string(e.Type))
	}
	return strings.Join(all, " ")
}

func payload[T any](t *testing.T, e protocol.Event) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(e.Payload, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func results(t *testing.T, events []protocol.Event) []protocol.ToolCompleted {
	var all []protocol.ToolCompleted
	for _, e := range events {
		if e.Type == protocol.EventToolCompleted {
			all = append(all, payload[protocol.ToolCompleted](t, e))
		}
	}
	return all
}

func reason(t *testing.T, events []protocol.Event) string {
	return payload[protocol.TurnCompleted](t, events[len(events)-1]).Reason
}

// The exit criterion of the loop: a task of two tools, from end to end.
func TestLoop_ReadsThenEdits(t *testing.T) {
	b := newBench(t, &script{answers: [][]provider.StreamEvent{
		answer(text("Let me "), text("look."), calls("c1", "read", in{"path": "a.txt"}), done("one")),
		answer(calls("c2", "edit", in{"path": "a.txt", "old_string": "blue", "new_string": "red"}), done("two")),
		answer(text("Done."), done("three")),
	}})
	b.write("a.txt", "the sky is blue\n")
	events := b.turn("make it red")

	const want = "session.created turn.started session.context message.delta message.delta model.called tool.requested message.ended tool.completed" +
		" model.called tool.requested message.ended tool.completed message.delta model.called message.ended turn.completed"
	if got := kinds(events); got != want {
		t.Errorf("events\n got %s\nwant %s", got, want)
	}
	for _, r := range results(t, events) {
		if !r.OK {
			t.Errorf("failed: %+v", r)
		}
	}
	if r := reason(t, events); r != protocol.ReasonDone {
		t.Errorf("reason %s", r)
	}
	if got, _ := os.ReadFile(filepath.Join(b.workspace, "a.txt")); string(got) != "the sky is red\n" {
		t.Errorf("the file has %q", got)
	}

	// Each call sends all that the one before did, unchanged, and more.
	reqs := b.script.requests
	if len(reqs) != 3 || reqs[0].Model != model || len(reqs[0].Tools) != 4 || reqs[0].Messages[0].Role != contextengine.RoleSystem {
		t.Fatalf("requests %+v", reqs)
	}
	for i := 1; i < len(reqs); i++ {
		before, after := encode(t, reqs[i-1]), encode(t, reqs[i])
		if len(after) <= len(before) || !slices.Equal(after[:len(before)], before) {
			t.Errorf("request %d changed what came before it", i)
		}
	}
	if raw := string(reqs[1].Messages[2].Raw); raw != `["one"]` {
		t.Errorf("raw %s", raw)
	}
}

func encode(t *testing.T, r provider.Request) []string {
	t.Helper()
	tools, err := json.Marshal(r.Tools)
	if err != nil {
		t.Fatal(err)
	}
	all := []string{string(tools)}
	for _, m := range r.Messages {
		data, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, string(data))
	}
	return all
}

func TestLoop_TheSecondTurnGoesOn(t *testing.T) {
	b := newBench(t, &script{answers: [][]provider.StreamEvent{
		answer(calls("c1", "read", in{"path": "a.txt"}), done("one")),
		answer(text("It is blue."), done("two")),
		// Read in the turn before, so it can be edited in this one.
		answer(calls("c2", "edit", in{"path": "a.txt", "old_string": "blue", "new_string": "red"}), done("three")),
		answer(done("four")),
	}})
	b.write("a.txt", "blue\n")
	b.turn("look")
	events := b.turn("change it")
	if strings.Contains(kinds(events), string(protocol.EventSessionContext)) {
		t.Error("the context was recorded twice")
	}
	if r := results(t, events); len(r) != 1 || !r[0].OK {
		t.Errorf("results %+v", r)
	}
	if n := len(b.script.requests[2].Messages); n != 6 {
		t.Errorf("the third request has %d messages", n)
	}
}

func TestLoop_FailuresGoBackToTheModel(t *testing.T) {
	b := newBench(t, &script{answers: [][]provider.StreamEvent{
		answer(
			calls("c1", "read", in{"path": "none.txt"}),
			calls("c2", "fly", in{}),
			calls("c3", "read", in{"INVALID_JSON": "{"}),
			calls("c4", "write", in{"path": "../out.txt", "content": "x"}),
			done("one")),
		answer(text("Sorry."), done("two")),
	}})
	events := b.answering("go", false)
	got := results(t, events)
	if len(got) != 4 || reason(t, events) != protocol.ReasonDone {
		t.Fatalf("results %+v", got)
	}
	for i, says := range []string{"none.txt", "read, write, edit, bash", `"path"`, "did not allow"} {
		if got[i].OK || !strings.Contains(got[i].Output, says) || got[i].ToolCallID != fmt.Sprint("c", i+1) {
			t.Errorf("result %d: %+v", i, got[i])
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(b.workspace), "out.txt")); err == nil {
		t.Error("a file was written outside the workspace")
	}
}

// askAll asks before each command and holds none.
var askAll = policy.Pair{Sandbox: policy.ModeFullAccess, Approval: policy.PolicyUntrusted}

func bashScript() *script {
	return &script{answers: [][]provider.StreamEvent{
		answer(calls("c1", "bash", in{"command": "echo hi > made.txt"}), done("one")),
		answer(text("Ok."), done("two")),
	}}
}

func TestLoop_ACommandWaitsForAYes(t *testing.T) {
	for _, decision := range []protocol.ApprovalDecision{protocol.DecisionAllow, protocol.DecisionDeny} {
		b := newBenchIn(t, bashScript(), Config{Mode: policy.ModeFullAccess}, askAll)
		b.submit("go")
		asked := b.until(protocol.EventApprovalRequired)
		q := payload[protocol.ApprovalRequest](t, asked[len(asked)-1])
		if q.Command != "echo hi > made.txt" || q.Tool != "bash" || q.ToolCallID != "c1" || q.BoundaryCrossed != protocol.BoundaryCommand {
			t.Errorf("question %+v", q)
		}
		made := filepath.Join(b.workspace, "made.txt")
		if _, err := os.Stat(made); err == nil {
			t.Fatal("the command ran before the answer")
		}
		if err := b.session.Resolve(q.ApprovalID, decision); err != nil {
			t.Fatal(err)
		}
		events := b.until(protocol.EventTurnCompleted)
		r := results(t, events)
		_, err := os.Stat(made)
		if yes := decision == protocol.DecisionAllow; len(r) != 1 || r[0].OK != yes || (err == nil) != yes || reason(t, events) != protocol.ReasonDone {
			t.Errorf("%s: results %+v, file %v", decision, r, err)
		}
		if decision == protocol.DecisionDeny && !strings.Contains(r[0].Output, "did not allow") {
			t.Errorf("the model reads %q", r[0].Output)
		}
	}
}

func TestLoop_InterruptedWhileAsking(t *testing.T) {
	s := bashScript()
	s.answers[0] = slices.Insert(s.answers[0], 1, calls("c2", "write", in{"path": "b.txt", "content": "x"}))
	b := newBenchIn(t, s, Config{Mode: policy.ModeFullAccess}, askAll)
	b.submit("go")
	b.until(protocol.EventApprovalRequired)
	b.session.Interrupt()
	events := b.until(protocol.EventTurnCompleted)
	r := results(t, events)
	if len(r) != 2 || r[0].OK || r[1].OK || !strings.Contains(r[1].Output, "did not run") || reason(t, events) != protocol.ReasonInterrupted {
		t.Errorf("results %+v", r)
	}
	if _, err := os.Stat(filepath.Join(b.workspace, "b.txt")); err == nil {
		t.Error("a call ran after the interruption")
	}
}

func TestLoop_InterruptedWhileAnswering(t *testing.T) {
	s := &script{hang: make(chan struct{}), answers: [][]provider.StreamEvent{answer(text("I was sa"))}}
	b := newBench(t, s)
	b.submit("go")
	<-s.hang
	b.until(protocol.EventMessageDelta)
	b.session.Interrupt()
	if events := b.until(protocol.EventTurnCompleted); kinds(events) != "model.called turn.completed" || reason(t, events) != protocol.ReasonInterrupted {
		t.Errorf("events %s", kinds(events))
	}
	s.mu.Lock()
	s.hang, s.answers = nil, [][]provider.StreamEvent{answer(text("Ok."), done("x"))}
	s.mu.Unlock()
	b.turn("go on")
	if got := b.script.requests[1].Messages[2]; got.Text != "I was sa" || got.Raw != nil {
		t.Errorf("the model reads %+v", got)
	}
}

func TestLoop_StopsAModelThatDoesNot(t *testing.T) {
	same := answer(calls("c", "read", in{"path": "a.txt"}), done("x"))
	t.Run("same call", func(t *testing.T) {
		b := newBench(t, &script{answers: [][]provider.StreamEvent{same}})
		b.write("a.txt", "x\n")
		events := b.turn("go")
		r := results(t, events)
		if reason(t, events) != protocol.ReasonRepeatLoop || len(r) != 5 || r[4].OK || !r[3].OK {
			t.Errorf("reason %s, results %+v", reason(t, events), r)
		}
	})
	t.Run("too many rounds", func(t *testing.T) {
		var all [][]provider.StreamEvent
		for i := range 7 {
			all = append(all, answer(calls(fmt.Sprint("c", i), "read", in{"path": "a.txt", "offset": i + 1}), done("x")))
		}
		b := newBench(t, &script{answers: all})
		b.write("a.txt", strings.Repeat("x\n", 9))
		if events := b.turn("go"); reason(t, events) != protocol.ReasonMaxIterations || len(b.script.requests) != 6 {
			t.Errorf("reason %s after %d calls", reason(t, events), len(b.script.requests))
		}
	})
}

func TestLoop_ProviderEndings(t *testing.T) {
	ok := answer(text("Ok."), done("x"))
	overloaded := answer(failed(provider.ErrClassProvider, true))
	for _, c := range []struct {
		name    string
		answers [][]provider.StreamEvent
		calls   int
		reason  string
		code    string // of session.error
	}{
		{"works after two failures", [][]provider.StreamEvent{overloaded, overloaded, ok}, 3, protocol.ReasonDone, ""},
		{"never works", [][]provider.StreamEvent{overloaded}, 5, protocol.ReasonError, protocol.CodeInternal},
		{"not worth repeating", [][]provider.StreamEvent{answer(failed(provider.ErrClassAuth, false))}, 1, protocol.ReasonError, protocol.CodeInternal},
		// The person already read part of it, and a second try would say it twice.
		{"broke half way", [][]provider.StreamEvent{answer(text("Hal"), failed(provider.ErrClassTransport, true))}, 1, protocol.ReasonError, protocol.CodeInternal},
		{"refused", [][]provider.StreamEvent{answer(failed(provider.ErrClassRefused, false))}, 1, protocol.ReasonRefused, protocol.CodeRefused},
		{"cut", [][]provider.StreamEvent{answer(text("Lon"), provider.StreamEvent{Type: provider.EventDone, Truncated: true})}, 1, protocol.ReasonMaxTokens, ""},
		{"too long", [][]provider.StreamEvent{answer(failed(provider.ErrClassContextSize, false))}, 1, protocol.ReasonError, protocol.CodeInternal},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newBench(t, &script{answers: c.answers})
			events := b.turn("go")
			code, says := "", ""
			for _, e := range events {
				if e.Type == protocol.EventSessionError {
					p := payload[protocol.Error](t, e)
					code, says = p.Code, p.Message
				}
			}
			if len(b.script.requests) != c.calls || reason(t, events) != c.reason || code != c.code {
				t.Errorf("%d calls, reason %s, code %q: %s", len(b.script.requests), reason(t, events), code, says)
			}
			if c.name == "not worth repeating" && !strings.Contains(says, "DCODE_API_KEY") {
				t.Errorf("the person reads %q", says)
			}
			if c.name == "too long" && !strings.Contains(says, "new conversation") {
				t.Errorf("the person reads %q", says)
			}
		})
	}
}

func TestLoop_RefusesAConversationOfAnotherKind(t *testing.T) {
	b := newBench(t, &script{})
	engine, err := New(Config{Model: model, Provider: b.script, Mode: policy.ModeFullAccess})
	if err != nil {
		t.Fatal(err)
	}
	err = engine.Run(t.Context(), session.Turn{Session: protocol.Session{Model: protocol.ScriptedModel}}, nil)
	if err == nil || !strings.Contains(err.Error(), "scripted") || len(b.script.requests) != 0 {
		t.Errorf("got %v", err)
	}
	if _, err := New(Config{Model: "gpt-9", Provider: b.script}); err == nil {
		t.Error("an unknown model was accepted")
	}
}
