// Package loop runs a turn: it asks the model, does what the model asks for,
// and shows it the results, until the model has nothing more to ask for.
package loop

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/aguinelo/dcode/internal/behavior"
	"github.com/aguinelo/dcode/internal/contextengine"
	"github.com/aguinelo/dcode/internal/memory"
	"github.com/aguinelo/dcode/internal/policy"
	"github.com/aguinelo/dcode/internal/protocol"
	"github.com/aguinelo/dcode/internal/provider"
	"github.com/aguinelo/dcode/internal/sandbox"
	"github.com/aguinelo/dcode/internal/session"
	"github.com/aguinelo/dcode/internal/tools"
)

const (
	maxRetries = 4
	firstWait  = time.Second // before a retry, doubled each time
	maxWait    = time.Minute // a provider that asks for more has failed
)

// Provider makes model calls. See provider.Provider.
type Provider interface {
	Stream(ctx context.Context, req provider.Request) (<-chan provider.StreamEvent, error)
	Limits() provider.Limits
}

// Limits says when a turn has gone on for too long.
type Limits struct {
	MaxIterations     int // model calls in a turn; zero is what the model's family sets
	MaxIdenticalCalls int // in a row; zero is 5
	MaxStallCycles    int // failed checks in a row, after the first; zero is 2
}

// Config says how an Engine works.
type Config struct {
	Model    string
	Provider Provider
	Limits   Limits
	Log      *slog.Logger // slog.Default if nil

	// Instructions finds the instruction files for a workspace. Nil is none.
	Instructions func(workspace string) ([]behavior.Instruction, error)

	// MemoryEntries is how many notes of earlier sessions a new one starts
	// with, at most. Zero turns memory off, the tool that takes notes too.
	MemoryEntries int

	// Check makes a turn that changed files end only after Criterion was
	// checked. Without a command, it ends saying that nothing was.
	Check     bool
	Criterion Criterion

	// Sandbox holds every command, as the mode of the session says. Mode is the
	// one that new sessions start with.
	Sandbox sandbox.Config
	Mode    policy.SandboxMode
}

// Engine runs the turns of every session.
type Engine struct {
	cfg    Config
	family string
	rules  policy.Rules
	pause  func(context.Context, time.Duration)

	mu     sync.Mutex
	states map[string]*tools.State // by session
}

// New returns an engine for cfg.Model, or fails if there is no family for it.
func New(cfg Config) (*Engine, error) {
	family, err := provider.FamilyFor(cfg.Model)
	if err != nil {
		return nil, err
	}
	if cfg.Limits.MaxIterations == 0 {
		cfg.Limits.MaxIterations = cfg.Provider.Limits().MaxIterations
	}
	if cfg.Limits.MaxIdenticalCalls == 0 {
		cfg.Limits.MaxIdenticalCalls = 5
	}
	if cfg.Limits.MaxStallCycles == 0 {
		cfg.Limits.MaxStallCycles = 2
	}
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	// Better no session than one that only seems to be held.
	if _, err := sandbox.New(cfg.Sandbox, cfg.Mode); err != nil {
		return nil, err
	}
	return &Engine{cfg: cfg, rules: policy.DefaultRules(), family: family.Name(), pause: pause, states: map[string]*tools.State{}}, nil
}

// Run answers one turn.
func (e *Engine) Run(ctx context.Context, turn session.Turn, emit session.Emit) error {
	// The conversation goes on with the model that started it: another one
	// could not read its reasoning, and would not be the one on the screen.
	if f, err := provider.FamilyFor(turn.Session.Model); err != nil || f.Name() != e.family {
		return fmt.Errorf("this conversation was made with %q, which cannot answer now; start a new conversation", turn.Session.Model)
	}
	r := &run{
		engine: e, turn: turn, emit: emit,
		state: e.stateOf(turn.Session.ID),
	}
	r.tools = tools.New(turn.Session.Workspace, tools.DefaultLimits(), r.hold())
	if e.cfg.MemoryEntries > 0 {
		r.tools = append(r.tools, tools.NewRemember(turn.Session.Workspace, time.Now))
	}
	for range e.cfg.Limits.MaxIterations {
		more, err := r.step(ctx)
		if err == nil && !more {
			more, err = r.check(ctx)
		}
		if err != nil || !more {
			return err
		}
	}
	return session.Stopped(protocol.ReasonMaxIterations)
}

func (e *Engine) stateOf(id string) *tools.State {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.states[id] == nil {
		e.states[id] = tools.NewState()
	}
	return e.states[id]
}

// run is one turn being answered.
type run struct {
	engine *Engine
	turn   session.Turn
	emit   session.Emit
	tools  []tools.Tool
	state  *tools.State
	made   []contextengine.ToolCall // the calls of this turn
	checks checking
}

// mode is what the session can do at this moment. Nobody saying so is a no.
func (r *run) mode() policy.Pair {
	if r.turn.Mode == nil {
		return policy.Pair{Sandbox: policy.ModeReadOnly, Approval: policy.PolicyNever}
	}
	return r.turn.Mode()
}

func (r *run) hold() tools.Hold {
	return tools.Hold{Sandbox: r.engine.cfg.Sandbox, Mode: func() policy.SandboxMode { return r.mode().Sandbox }}
}

// step makes one model call and does what it asks for. It reports whether the
// model has results to read.
//
// What the model reads always comes from the log and from nowhere else, so
// going on with a conversation later sends the same as going on now.
func (r *run) step(ctx context.Context) (more bool, err error) {
	sess, err := r.context(ctx)
	if err != nil {
		return false, err
	}
	messages, err := contextengine.Assemble(sess)
	if err != nil {
		return false, err
	}
	calls, err := r.ask(ctx, provider.Request{Model: r.turn.Session.Model, Messages: messages, Tools: sess.Tools})
	if err != nil || len(calls) == 0 {
		return false, err
	}
	r.state.AtMessage(len(sess.History))
	r.state.AtCommit(sess.Commit)
	return true, r.runAll(ctx, calls)
}

// context reads the conversation from the log. The first time, it records what
// every call of the session will start with.
func (r *run) context(ctx context.Context) (contextengine.Session, error) {
	sess, err := contextengine.Fold(r.turn.Events())
	if err != nil || sess.Instructions != "" {
		return sess, err
	}
	prompt := behavior.Prompt{Doctrine: behavior.Default(), Boundary: behavior.Boundary(string(r.mode().Sandbox))}
	if find := r.engine.cfg.Instructions; find != nil {
		if prompt.Instructions, err = find(r.turn.Session.Workspace); err != nil {
			return sess, err
		}
	}
	fixed := protocol.SessionContext{}
	if n := r.engine.cfg.MemoryEntries; n > 0 {
		var notes string
		if notes, fixed.Commit, err = memory.Load(ctx, r.turn.Session.Workspace, n); err != nil {
			return sess, err
		}
		if notes != "" {
			prompt.Instructions = append(prompt.Instructions, behavior.Instruction{Source: behavior.SourceLearned, File: "memory.md", Text: notes})
		}
	}
	fixed.Instructions, err = behavior.Build(prompt, behavior.FormulationFor(r.engine.family))
	if err != nil {
		return sess, err
	}
	for _, t := range r.tools {
		fixed.Tools = append(fixed.Tools, protocol.ToolDefinition{Name: t.Name(), Description: t.Description(), Schema: t.Schema()})
	}
	if err := r.emit(protocol.EventSessionContext, fixed); err != nil {
		return sess, err
	}
	return contextengine.Fold(r.turn.Events())
}

// ask makes a model call, again if it failed in a way that can pass, and
// returns the tool calls of the answer.
func (r *run) ask(ctx context.Context, req provider.Request) ([]contextengine.ToolCall, error) {
	wait := firstWait
	for try := 0; ; try++ {
		calls, said, err := r.listen(ctx, req)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var failure *provider.ProviderError
		if !errors.As(err, &failure) {
			return calls, err
		}
		delay := max(wait, failure.RetryAfter)
		// Part of the answer is already on the screen and in the log, so
		// another try would say it twice.
		if failure.Retryable && !said && try < maxRetries && delay <= maxWait {
			r.engine.cfg.Log.Warn("model call failed; trying again", "session", r.turn.Session.ID, "error", failure, "wait", delay)
			r.engine.pause(ctx, delay)
			wait *= 2
			continue
		}
		switch failure.Class {
		case provider.ErrClassRefused:
			if err := r.emit(protocol.EventSessionError, protocol.Error{Code: protocol.CodeRefused, Message: failure.Message}); err != nil {
				return nil, err
			}
			return nil, session.Stopped(protocol.ReasonRefused)
		case provider.ErrClassAuth:
			return nil, fmt.Errorf("%w; check the key in DCODE_API_KEY and start dcode again", failure)
		case provider.ErrClassContextSize:
			return nil, fmt.Errorf("this conversation no longer fits in what the model can read; start a new conversation: %w", failure)
		}
		return nil, failure
	}
}

// listen makes one model call and records the answer as it arrives. It reports
// whether any text of it was recorded.
func (r *run) listen(ctx context.Context, req provider.Request) (calls []contextengine.ToolCall, said bool, err error) {
	ctx, cancel := context.WithCancel(ctx) // so that leaving early ends the stream
	defer cancel()
	events, err := r.engine.cfg.Provider.Stream(ctx, req)
	if err != nil {
		return nil, false, err
	}
	for e := range events {
		switch e.Type {
		case provider.EventTextDelta:
			said = true
			if err := r.emit(protocol.EventMessageDelta, protocol.MessageDelta{TurnID: r.turn.ID, Text: e.Text}); err != nil {
				return nil, said, err
			}
		case provider.EventToolCall:
			calls = append(calls, *e.ToolCall)
		case provider.EventError:
			if !e.Err.Uncharged {
				if err := r.recordUse(req.Model, e.Usage); err != nil {
					return nil, said, err
				}
			}
			return nil, said, e.Err
		case provider.EventDone:
			if err := r.recordUse(req.Model, e.Usage); err != nil {
				return nil, said, err
			}
			if e.Truncated {
				return nil, said, session.Stopped(protocol.ReasonMaxTokens)
			}
			return calls, said, r.recordAnswer(calls, e)
		}
	}
	if err := r.recordUse(req.Model, nil); err != nil {
		return nil, said, err
	}
	return nil, said, errors.New("the model's answer stopped without an end")
}

// recordUse records what a call used. It comes before anything else about how
// the call ended, so nothing that fails later can hide a cost.
func (r *run) recordUse(model string, u *provider.Usage) error {
	called := protocol.ModelCalled{TurnID: r.turn.ID, Model: model}
	if u != nil {
		used := protocol.Usage(*u)
		called.Usage = &used
	}
	return r.emit(protocol.EventModelCalled, called)
}

// recordAnswer puts the calls before the end of the message: if the daemon
// dies in between, no call is known only to the provider.
func (r *run) recordAnswer(calls []contextengine.ToolCall, done provider.StreamEvent) error {
	for _, c := range calls {
		if err := r.emit(protocol.EventToolRequested, protocol.ToolRequested{TurnID: r.turn.ID, ToolCallID: c.ID, Name: c.Name, Input: c.Input}); err != nil {
			return err
		}
	}
	return r.emit(protocol.EventMessageEnded, protocol.MessageEnded{TurnID: r.turn.ID, Raw: done.Raw})
}

func pause(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
