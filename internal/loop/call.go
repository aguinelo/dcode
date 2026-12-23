package loop

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/aguinelo/dcode/internal/contextengine"
	"github.com/aguinelo/dcode/internal/policy"
	"github.com/aguinelo/dcode/internal/protocol"
	"github.com/aguinelo/dcode/internal/session"
	"github.com/aguinelo/dcode/internal/tools"
)

const notRun = "This call did not run: the person interrupted the turn."

// runAll runs the calls of one answer, one at a time and in order, and records
// a result for each. After an interruption the rest do not run, and say so.
func (r *run) runAll(ctx context.Context, calls []contextengine.ToolCall) error {
	var stopped error
	for _, c := range calls {
		var result tools.Result
		r.made = append(r.made, c)
		n := r.engine.cfg.Limits.MaxIdenticalCalls
		switch {
		case stopped != nil:
			result = refusal("This call did not run: the turn had stopped.")
		case ctx.Err() != nil:
			result = refusal(notRun)
		case IsRepeat(r.made, n):
			stopped = session.Stopped(protocol.ReasonRepeatLoop)
			result = refusal(fmt.Sprintf("This call did not run: it is the same as the last %d, so the turn stopped. Take another approach.", n-1))
		default:
			var err error
			if result, err = r.call(ctx, c); err != nil {
				return err
			}
		}
		if err := r.emit(protocol.EventToolCompleted, protocol.ToolCompleted{
			ToolCallID: c.ID, OK: !result.IsError, Output: result.Output, Truncated: result.Truncated,
		}); err != nil {
			return err
		}
		if own := r.checks.fresh; own != nil && own.Passed {
			if err := r.passed(*own); err != nil {
				return err
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return stopped
}

// call takes one call through the policy and runs it. What goes wrong with the
// call is a result, for the model to read; an error means that the turn cannot
// be recorded.
func (r *run) call(ctx context.Context, c contextengine.ToolCall) (tools.Result, error) {
	tool := r.find(c.Name)
	if tool == nil {
		var names []string
		for _, t := range r.tools {
			names = append(names, t.Name())
		}
		return refusal(fmt.Sprintf("There is no tool %q. The tools are %s.", c.Name, strings.Join(names, ", "))), nil
	}
	request, err := tool.Declare(c.Input)
	if err != nil {
		return tools.Failed(err), nil
	}
	no, err := r.permit(ctx, c.ID, request)
	if err != nil {
		return tools.Result{}, err
	}
	if no != nil {
		return *no, nil
	}
	for _, a := range request.Paths {
		if tool.Name() != "bash" && !a.Inside() { // the policy, or the person, allowed this one
			r.state.Reach(a.Path)
			defer r.state.Reach("")
		}
	}
	result, err := r.watched(ctx, tool, c.Input)
	if err != nil {
		return tools.Failed(err), nil
	}
	return result, nil
}

// permit takes a request through the policy, and to the person if the policy
// says so. It returns nil if it can run, or the result that says why not. The
// check of the project is a request of no call.
func (r *run) permit(ctx context.Context, callID string, request policy.Request) (*tools.Result, error) {
	no := func(result tools.Result) (*tools.Result, error) { return &result, nil }
	verdict := r.judge(request)
	switch verdict.Decision {
	case policy.DecisionAllow:
		return nil, nil
	case policy.DecisionEscalate:
		question := protocol.ApprovalRequest{
			ToolCallID: callID, Tool: request.Tool, Command: request.Command, BoundaryCrossed: string(verdict.Boundary), Rule: verdict.Rule,
		}
		if request.Command == "" && len(request.Paths) > 0 {
			question.Path = request.Paths[0].Path
		}
		allowed, expired, err := r.turn.Ask(ctx, question)
		switch {
		case err != nil:
			return nil, err
		case ctx.Err() != nil:
			return no(refusal(notRun))
		case expired:
			return no(denied("Nobody answered in time, so this did not run"))
		case !allowed:
			return no(denied("The person did not allow this, so it did not run"))
		}
		return nil, nil
	}
	return no(denied(verdict.Reason))
}

// judge decides on a request. Where nothing holds a command, a person sees
// each one.
func (r *run) judge(request policy.Request) policy.Verdict {
	verdict := policy.Evaluate(request, policy.ModeWorkspaceWrite, policy.PolicyOnRequest, policy.DefaultRules(), policy.WithheldNetwork{}, policy.Access.Inside)
	if request.Command != "" && r.engine.cfg.Sandbox == nil && verdict.Decision != policy.DecisionDeny {
		return policy.Verdict{Decision: policy.DecisionEscalate, Boundary: policy.BoundaryCommand, Reason: "commands run without a sandbox"}
	}
	return verdict
}

func (r *run) find(name string) tools.Tool {
	for _, t := range r.tools {
		if t.Name() == name {
			return t
		}
	}
	return nil
}

func refusal(text string) tools.Result { return tools.Result{Output: text, IsError: true} }

func denied(reason string) tools.Result {
	return tools.Failed(&tools.ToolError{
		Code: tools.CodeDenied, Reason: reason, Hint: "Do not try to get the same effect another way; go on without it, or say what you need",
	})
}

// IsRepeat reports whether the last n calls are the same tool with the same
// input. The order of the fields and the space between them do not count.
func IsRepeat(history []contextengine.ToolCall, n int) bool {
	if n <= 0 || len(history) < n {
		return false
	}
	last := history[len(history)-n:]
	for _, c := range last[1:] {
		if c.Name != last[0].Name || canonical(c.Input) != canonical(last[0].Input) {
			return false
		}
	}
	return true
}

func canonical(input json.RawMessage) string {
	var v any
	if json.Unmarshal(input, &v) != nil {
		return string(input)
	}
	data, err := json.Marshal(v) // with the keys in order
	if err != nil {
		return string(input)
	}
	return string(data)
}
