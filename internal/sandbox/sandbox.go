// Package sandbox runs a command so that the operating system holds it: what
// it may write, and whether it reaches the network, does not depend on what
// the command is or on who wrote it.
package sandbox

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"

	"github.com/aguinelo/dcode/internal/policy"
)

// The backends.
const (
	BackendAuto       = "auto"
	BackendSeatbelt   = "seatbelt"
	BackendBubblewrap = "bubblewrap"
	BackendNone       = "none"
)

// ErrUnavailable reports that this machine cannot hold a command. Nothing runs
// without the boundary in that case.
var ErrUnavailable = errors.New("the sandbox cannot be used")

// Sandbox holds commands in one way.
type Sandbox interface {
	Name() string

	// Available proves that a boundary can be set here, or says what is wrong.
	Available() error

	// Wrap returns the command that runs command with bash in workdir, held as
	// mode says. Workdir is the workspace.
	Wrap(ctx context.Context, workdir, command string, mode policy.SandboxMode) (*exec.Cmd, error)

	// Settle is for when the command of Wrap has ended. Where the system could
	// not stop it from leaving something for git to run, that gets another
	// name. It returns the names it had.
	Settle() (held []string, err error)
}

// Config is what a boundary leaves open and what it closes.
type Config struct {
	Backend string // empty is auto

	Network    bool     // the command may leave this machine
	Temp       string   // a directory for this command alone, where it can also have sockets
	Scratch    []string // written by toolchains, outside every workspace
	Unreadable []string // where credentials are kept
	Keys       []string // unreadable too, unless there is a network to use them on
	Daemons    []string // sockets, or their directories, that would run anything asked
}

// New returns the sandbox of this system for one command, once it proved to
// work.
func New(cfg Config, mode policy.SandboxMode) (Sandbox, error) {
	backend := cfg.Backend
	if backend == "" || backend == BackendAuto {
		backend = map[string]string{"darwin": BackendSeatbelt, "linux": BackendBubblewrap}[runtime.GOOS]
	}
	if mode == policy.ModeFullAccess { // nothing is promised, so nothing has to work
		return none{}, nil
	}
	switch backend {
	case BackendNone:
		return nil, fmt.Errorf("%w: no sandbox was chosen, and that goes only with %s", ErrUnavailable, policy.ModeFullAccess)
	case BackendSeatbelt:
		s := seatbelt{cfg: cfg, program: "/usr/bin/sandbox-exec"}
		return s, s.Available()
	case BackendBubblewrap:
		b := newBubblewrap(cfg)
		return b, b.Available()
	}
	return nil, fmt.Errorf("%w: dcode has none for %s", ErrUnavailable, runtime.GOOS)
}

type none struct{}

func (none) Name() string     { return BackendNone }
func (none) Available() error { return nil }

func (none) Settle() ([]string, error) { return nil, nil }

func (none) Wrap(ctx context.Context, workdir, command string, mode policy.SandboxMode) (*exec.Cmd, error) {
	if mode != policy.ModeFullAccess {
		return nil, fmt.Errorf("%w: nothing would hold the command", ErrUnavailable)
	}
	cmd := exec.CommandContext(ctx, "bash", "-c", command)
	cmd.Dir = workdir
	return cmd, nil
}
