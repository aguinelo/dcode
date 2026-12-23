package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/aguinelo/dcode/internal/policy"
	"github.com/aguinelo/dcode/internal/sandbox"
)

// credential is the variable no command gets to see.
const credential = "DCODE_API_KEY"

// drain is how long to wait for the output of a command that has ended.
const drain = time.Second

type bashTool struct {
	workspace string
	lim       Limits
	cage      *sandbox.Config
}

// BashInput is the input of bash.
type BashInput struct {
	Command string `json:"command"`
	Timeout int    `json:"timeout_seconds,omitempty"`
	Access  Access `json:"access,omitempty"`
}

// Access is how far a command reaches. More than the workspace is for a person
// to allow.
type Access string

const (
	AccessWorkspace Access = "workspace" // the same as saying nothing
	AccessNetwork   Access = "network"   // and the network
	AccessFull      Access = "full"      // no sandbox at all
)

func (bashTool) Name() string { return "bash" }

func (t bashTool) Description() string {
	who := "A person approves each command before it runs."
	if t.cage != nil {
		who = "It runs in a sandbox: it can read most files, write only in the workspace, in temporary directories and in the caches of toolchains, and reach only servers on this machine. For the network set access to network, and to write anywhere else set it to full; a person is then asked, so do it only when the command needs it."
	}
	return fmt.Sprintf("Run a bash command in the workspace and return its output, standard error included. %s Every call starts a new shell, with no input and nothing kept from the one before, and what it leaves in the background is ended. It stops after %d seconds unless timeout_seconds says otherwise.", who, int(t.lim.CommandTimeout.Seconds()))
}

func (t bashTool) Schema() json.RawMessage {
	access := ""
	if t.cage != nil {
		access = `,"access":{"type":"string","enum":["workspace","network","full"],"description":"What it needs besides the workspace; leave it out if nothing"}`
	}
	return json.RawMessage(fmt.Sprintf(`{"type":"object","properties":{"command":{"type":"string","description":"The command, as bash reads it"},"timeout_seconds":{"type":"integer","description":"When to stop it, up to %d"}%s},"required":["command"],"additionalProperties":false}`, int(t.lim.MaxTimeout.Seconds()), access))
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
	switch in.Access {
	case "", AccessWorkspace, AccessNetwork, AccessFull:
	default:
		return bad("access has to be workspace, network or full")
	}
	return in, nil
}

func (t bashTool) Declare(input json.RawMessage) (policy.Request, error) {
	in, err := t.input(input)
	if err != nil {
		return policy.Request{}, err
	}
	r := policy.Request{Tool: "bash", Command: in.Command, Network: in.Access == AccessNetwork || in.Access == AccessFull}
	if in.Access == AccessFull { // nothing says where, so it is anywhere
		r.Paths = []policy.Access{{Path: "/", Write: true}}
	}
	return r, nil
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
	out := &head{max: t.lim.MaxToolOutput}
	end := runBash(ctx, bashCall{t.workspace, in.Command, in.Access, t.cage}, limit, out)
	res := out.result()
	res.IsError, res.Code, res.Exit = end.stopped, end.code, end.exit
	if end.code == CodeTimeout {
		end.note = strings.TrimSuffix(end.note, "]") + "; set timeout_seconds higher if it needs longer]"
	}
	res.Output = withNote(res.Output, end.note)
	return res, nil
}

// bashCall is a command and what holds it.
type bashCall struct {
	workspace, command string
	access             Access
	cage               *sandbox.Config // nil if nothing does
}

// prepare returns the command to run, and what cleans up after it.
func (c bashCall) prepare(ctx context.Context) (*exec.Cmd, func(), error) {
	if c.cage == nil || c.access == AccessFull {
		cmd := exec.CommandContext(ctx, "bash", "-c", c.command)
		cmd.Dir, cmd.Env = c.workspace, environment()
		return cmd, func() {}, nil
	}
	// Under /tmp because the path of a socket has to be short.
	temp, err := os.MkdirTemp("/tmp", "dcode-run-")
	if err != nil {
		return nil, nil, withoutPath(err)
	}
	clean := func() { _ = os.RemoveAll(temp) } // what is left is in /tmp, for the system to clean
	cfg := *c.cage
	cfg.Temp, cfg.Network = temp, c.access == AccessNetwork
	box, err := sandbox.New(cfg, policy.ModeWorkspaceWrite)
	var cmd *exec.Cmd
	if err == nil {
		cmd, err = box.Wrap(ctx, c.workspace, c.command, policy.ModeWorkspaceWrite)
	}
	if err != nil {
		clean()
		return nil, nil, err
	}
	cmd.Env = append(environment(), "TMPDIR="+temp)
	return cmd, clean, nil
}

// held is what a command says when the sandbox stopped it.
var held = []string{"peration not permitted", "ould not resolve host", "no such host", "ENOTFOUND", "EPERM", "ame or service not known", "nodename nor servname"}

const heldNote = "\n[if the sandbox is what stopped this, run it again with access set to network, for the network, or to full, to write outside the workspace or in what git runs; the person is asked then]"

// output is where a command writes.
type output interface {
	io.Writer
	has(words ...string) bool
}

func mentions(text []byte, words []string) bool {
	return slices.ContainsFunc(words, func(w string) bool { return bytes.Contains(text, []byte(w)) })
}

// runBash runs a command, sends what it prints to out and waits for its end.
func runBash(ctx context.Context, call bashCall, limit time.Duration, out output) ending {
	end := call.run(ctx, limit, out)
	if call.cage != nil && call.access != AccessFull && !end.stopped && end.note != "" && out.has(held...) {
		end.note += heldNote
	}
	return end
}

func (c bashCall) run(ctx context.Context, limit time.Duration, out output) ending {
	timed, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	cmd, clean, err := c.prepare(timed)
	if err != nil {
		return ending{stopped: true, note: "the command did not run: " + err.Error()}
	}
	defer clean()
	cmd.Stdout, cmd.Stderr = out, out
	// A session of its own, so that ending it reaches what the command
	// started, and so that it has no way to the person's terminal.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = drain
	if err := cmd.Start(); err != nil {
		return ending{stopped: true, note: "start bash: " + withoutPath(err).Error()}
	}
	err = cmd.Wait()
	// Fails when nothing is left, which is the usual case.
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)

	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return ending{stopped: true, note: "[interrupted by the user before it ended; what it had done stays done]"}
	case timed.Err() != nil:
		return ending{stopped: true, code: CodeTimeout, note: fmt.Sprintf("[stopped after %s]", limit)}
	case errors.As(err, &exit):
		if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			return ending{exit: exit.ExitCode(), note: "ended by signal: " + status.Signal().String()}
		}
		return ending{exit: exit.ExitCode(), note: fmt.Sprintf("exit code %d", exit.ExitCode())}
	case err != nil && !errors.Is(err, exec.ErrWaitDelay):
		return ending{stopped: true, note: "run bash: " + withoutPath(err).Error()}
	}
	return ending{}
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

func (h *head) has(words ...string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return mentions(h.kept, words)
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
