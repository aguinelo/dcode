// Package scripted answers turns from a fixed script, so the daemon and its
// clients can be used before there is a model.
package scripted

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/aguinelo/dcode/internal/protocol"
	"github.com/aguinelo/dcode/internal/session"
)

// Model is the model name of a scripted session. Clients show it, so nobody
// takes the script for a model.
const Model = protocol.ScriptedModel

const (
	opening = "This is a fixed script, not a model. It will pretend to call one tool."
	closing = "That is the end of the script. No file was read and nothing was changed."
)

// Runner plays the same answer to every turn. It touches no file.
type Runner struct {
	Delay time.Duration // after each event
}

// Run emits text in pieces, one tool call with its result, and more text.
func (r Runner) Run(ctx context.Context, turn session.Turn, emit session.Emit) error {
	if m := turn.Session.Model; m != Model {
		return fmt.Errorf("this conversation was made with %s; start dcode without --scripted to go on with it", m)
	}
	if err := r.say(ctx, turn, opening, emit); err != nil {
		return err
	}
	call := turn.ID + "-1"
	if err := emit(protocol.EventToolRequested, protocol.ToolRequested{
		TurnID: turn.ID, ToolCallID: call, Name: "read", Input: json.RawMessage(`{"path":"README.md"}`),
	}); err != nil {
		return err
	}
	if err := r.wait(ctx); err != nil {
		return err
	}
	if err := emit(protocol.EventToolCompleted, protocol.ToolCompleted{
		ToolCallID: call, OK: true, Output: "(scripted output)",
	}); err != nil {
		return err
	}
	if err := r.wait(ctx); err != nil {
		return err
	}
	return r.say(ctx, turn, closing, emit)
}

func (r Runner) say(ctx context.Context, turn session.Turn, text string, emit session.Emit) error {
	for word := range strings.SplitAfterSeq(text, " ") {
		if err := emit(protocol.EventMessageDelta, protocol.MessageDelta{TurnID: turn.ID, Text: word}); err != nil {
			return err
		}
		if err := r.wait(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (r Runner) wait(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(r.Delay):
		return ctx.Err() // both may be ready, and select picks either
	}
}
