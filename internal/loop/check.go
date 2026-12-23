package loop

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/aguinelo/dcode/internal/behavior"
	"github.com/aguinelo/dcode/internal/policy"
	"github.com/aguinelo/dcode/internal/protocol"
	"github.com/aguinelo/dcode/internal/session"
	"github.com/aguinelo/dcode/internal/tools"
	"github.com/aguinelo/dcode/internal/vcs"
)

// checkLimit is how long the check of a project can take.
const checkLimit = 10 * time.Minute

// Criterion is a condition of being done that can be checked: a command that
// has to exit with zero. The model never judges it.
type Criterion struct {
	Name    string
	Command string // empty if the person set none
}

// checking is what a turn knows about its checks.
type checking struct {
	cycle    int
	failed   bool // the last check did
	stall    int  // checks in a row that got no further
	reminded bool // that nothing could be checked

	// fresh is a run of the check by the model itself, while nothing ran or
	// changed after it. The person is not asked for the same run twice.
	fresh *tools.Checked
}

// check holds the one step that no turn can skip: one that changed files does
// not end before the project was checked. It reports whether the model has
// something to read, and so has to go on.
func (r *run) check(ctx context.Context) (more bool, err error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if !r.engine.cfg.Check || !r.state.Unchecked() {
		return false, nil
	}
	c, k := r.engine.cfg.Criterion, &r.checks
	if k.reminded { // it had its chance to say so
		r.state.SetUnchecked(false)
		return false, session.Stopped(protocol.ReasonUnverified)
	}
	result, why := tools.Checked{}, ""
	switch {
	case c.Command == "":
		why = "dcode has no command to check this project"
	case k.fresh != nil:
		result = *k.fresh
	default:
		if result, why, err = r.runCheck(ctx, c); err != nil {
			return false, err
		}
	}
	k.fresh = nil

	event := protocol.DoneChecked{Output: result.Output, Truncated: result.Cut}
	names := []string{c.Name}
	switch {
	case why != "":
		k.reminded = true
		if c.Command != "" {
			event.Unavailable = names
		}
		event.Reminder = behavior.NotChecked(why)
	case result.Passed:
		return false, r.passed(result)
	default:
		switch {
		case k.cycle == 0:
		case k.failed:
			k.stall++
			event.Moved = "stalled"
		default: // it had passed
			k.stall++
			event.Moved = "backward"
		}
		k.failed = true
		event.Unmet = names
		if k.stall < r.engine.cfg.Limits.MaxStallCycles {
			event.Reminder = behavior.CheckFailed(c.Command, result.Output)
		}
	}
	if err := r.recordCheck(event); err != nil {
		return false, err
	}
	if event.Reminder != "" {
		return true, nil
	}
	r.state.SetUnchecked(false)
	if event.Unmet != nil {
		return false, session.Stopped(protocol.ReasonIncomplete)
	}
	return false, nil
}

// passed records that the project is good as it is now.
func (r *run) passed(result tools.Checked) error {
	event := protocol.DoneChecked{Moved: "forward", Met: []string{r.engine.cfg.Criterion.Name}, Output: result.Output, Truncated: result.Cut}
	r.checks.failed, r.checks.stall, r.checks.fresh = false, 0, nil
	r.state.SetUnchecked(false)
	return r.recordCheck(event)
}

func (r *run) recordCheck(event protocol.DoneChecked) error {
	r.checks.cycle++
	if r.checks.cycle == 1 {
		event.Moved = "first"
	} else if event.Moved == "" { // it could not run any more
		event.Moved = "stalled"
	}
	event.TurnID, event.Cycle = r.turn.ID, r.checks.cycle
	event.Stall, event.StallLimit = r.checks.stall, r.engine.cfg.Limits.MaxStallCycles
	return r.emit(protocol.EventDoneChecked, event)
}

// runCheck runs the check if the person allows it, as with any command. When
// it did not run, why says the reason.
func (r *run) runCheck(ctx context.Context, c Criterion) (result tools.Checked, why string, err error) {
	no, err := r.permit(ctx, "", policy.Request{Tool: "bash", Command: c.Command})
	switch {
	case err != nil:
		return result, "", err
	case ctx.Err() != nil:
		return result, "", ctx.Err()
	case no != nil:
		return result, "the check of the project, " + c.Command + ", did not run: " + no.Output, nil
	}
	result = tools.Check(ctx, r.turn.Session.Workspace, c.Command, checkLimit, r.engine.cfg.Sandbox)
	if ctx.Err() != nil {
		return result, "", ctx.Err()
	}
	if !result.Ran {
		why = "the check of the project, " + c.Command + ", could not run: " + result.Output
	}
	return result, why, nil
}

// watched runs a call that was allowed, and notes what it means for the check.
func (r *run) watched(ctx context.Context, tool tools.Tool, input json.RawMessage) (tools.Result, error) {
	if !r.engine.cfg.Check {
		return tool.Execute(ctx, input, r.state)
	}
	if tool.Name() != "bash" {
		result, err := tool.Execute(ctx, input, r.state)
		if name := tool.Name(); err == nil && !result.IsError && (name == "write" || name == "edit") {
			r.state.SetUnchecked(true)
			r.checks.fresh = nil
		}
		return result, err
	}
	r.checks.fresh = nil
	var in tools.BashInput
	if want := strings.TrimSpace(r.engine.cfg.Criterion.Command); json.Unmarshal(input, &in) == nil && want != "" && strings.TrimSpace(in.Command) == want {
		result, err := tool.Execute(ctx, input, r.state)
		if err != nil || !r.state.Unchecked() || ctx.Err() != nil {
			return result, err
		}
		seen := tools.Checked{Passed: !result.IsError && result.Exit == 0, Ran: true, Output: result.Output, Cut: result.Truncated}
		r.checks.fresh = &seen
		return result, nil
	}
	if r.state.Unchecked() { // no change can make it more so
		return tool.Execute(ctx, input, r.state)
	}
	before := vcs.Look(ctx, r.turn.Session.Workspace)
	result, err := tool.Execute(ctx, input, r.state)
	// What an interrupted command had done stays done.
	if before.Changed(context.WithoutCancel(ctx)) {
		r.state.SetUnchecked(true)
	}
	return result, err
}
