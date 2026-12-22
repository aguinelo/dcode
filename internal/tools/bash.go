package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/aguinelo/dcode/internal/policy"
)

// credential is the variable no command gets to see.
const credential = "DCODE_API_KEY"

// drain is how long to wait for the output of a command that has ended.
const drain = time.Second

type bashTool struct {
	workspace string
	lim       Limits
}

// BashInput is the input of bash.
type BashInput struct {
	Command string `json:"command"`
	Timeout int    `json:"timeout_seconds,omitempty"`
}

func (bashTool) Name() string { return "bash" }

func (t bashTool) Description() string {
	return fmt.Sprintf("Run a bash command in the workspace and return its output, standard error included. A person approves each command before it runs. Every call starts a new shell, with no input and nothing kept from the one before, and what it leaves in the background is ended. It stops after %d seconds unless timeout_seconds says otherwise.", int(t.lim.CommandTimeout.Seconds()))
}

func (t bashTool) Schema() json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"type":"object","properties":{"command":{"type":"string","description":"The command, as bash reads it"},"timeout_seconds":{"type":"integer","description":"When to stop it, up to %d"}},"required":["command"],"additionalProperties":false}`, int(t.lim.MaxTimeout.Seconds())))
}

func (t bashTool) input(raw json.RawMessage) (BashInput, error) {
	var in BashInput
	if err := decode("bash", raw, &in, "command"); err != nil {
		return in, err
	}
	bad := func(reason string) (BashInput, error) {
		return in, &ToolError{Tool: "bash", Code: CodeBadInput, Reason: reason}
	}
	if strings.TrimSpace(in.Command) == "" {
		return bad("command is empty")
	}
	if strings.ContainsRune(in.Command, 0) {
		return bad("command has a NUL character")
	}
	if most := int(t.lim.MaxTimeout.Seconds()); in.Timeout < 0 || in.Timeout > most {
		return bad(fmt.Sprintf("timeout_seconds has to be from 1 to %d", most))
	}
	return in, nil
}

func (t bashTool) Declare(input json.RawMessage) (policy.Request, error) {
	in, err := t.input(input)
	if err != nil {
		return policy.Request{}, err
	}
	return policy.Request{Tool: "bash", Command: in.Command}, nil
}

func (t bashTool) Execute(ctx context.Context, input json.RawMessage, _ *State) (Result, error) {
	in, err := t.input(input)
	if err != nil {
		return Failed(err), nil
	}
	limit := t.lim.CommandTimeout
	if in.Timeout > 0 {
		limit = time.Duration(in.Timeout) * time.Second
	}
	timed, cancel := context.WithTimeout(ctx, limit)
	defer cancel()

	out := &head{max: t.lim.MaxToolOutput}
	cmd := exec.CommandContext(timed, "bash", "-c", in.Command)
	cmd.Dir = t.workspace
	cmd.Env = environment()
	cmd.Stdout, cmd.Stderr = out, out
	// A group of its own, so that ending it reaches what the command started.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = drain
	if err := cmd.Start(); err != nil {
		return Failed(fmt.Errorf("start bash: %w", withoutPath(err))), nil
	}
	err = cmd.Wait()
	// Fails when nothing is left, which is the usual case.
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)

	res := out.result()
	add := func(note string) {
		if res.Output != "" {
			res.Output += "\n"
		}
		res.Output += note
	}
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		res.IsError = true
		add("[interrupted by the user before it ended; what it had done stays done]")
	case timed.Err() != nil:
		res.IsError, res.Code = true, CodeTimeout
		add(fmt.Sprintf("[stopped after %s; set timeout_seconds higher if it needs longer]", limit))
	case errors.As(err, &exit):
		if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			add("ended by signal: " + status.Signal().String())
		} else {
			add(fmt.Sprintf("exit code %d", exit.ExitCode()))
		}
	case err != nil && !errors.Is(err, exec.ErrWaitDelay):
		res.IsError = true
		add("run bash: " + withoutPath(err).Error())
	case res.Output == "":
		res.Output = "(no output)"
	}
	return res, nil
}

// environment is this process's, without the credential of the provider.
func environment() []string {
	var env []string
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, credential+"=") {
			env = append(env, v)
		}
	}
	return env
}

// head keeps the first max bytes written to it and counts the others.
type head struct {
	mu   sync.Mutex
	max  int
	kept []byte
	all  int
}

func (h *head) Write(p []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.all += len(p)
	h.kept = append(h.kept, p[:min(len(p), h.max+1-len(h.kept))]...) // one more, to see where a character ends
	return len(p), nil
}

func (h *head) result() Result {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.all <= h.max {
		return Result{Output: strings.TrimRight(strings.ToValidUTF8(string(h.kept), "\uFFFD"), "\n")}
	}
	kept := whole(string(h.kept), h.max)
	left := h.all - len(kept)
	return Result{
		Output:    fmt.Sprintf("%s\n[%d more bytes dropped, keeping the first %d]", strings.ToValidUTF8(kept, "\uFFFD"), left, len(kept)),
		Truncated: true, Remaining: left,
	}
}
