package main

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/aguinelo/dcode/internal/behavior"
	"github.com/aguinelo/dcode/internal/config"
	"github.com/aguinelo/dcode/internal/loop"
	"github.com/aguinelo/dcode/internal/memory"
	"github.com/aguinelo/dcode/internal/policy"
	"github.com/aguinelo/dcode/internal/provider"
	"github.com/aguinelo/dcode/internal/sandbox"
	"github.com/aguinelo/dcode/internal/scripted"
	"github.com/aguinelo/dcode/internal/server"
	"github.com/aguinelo/dcode/internal/session"
)

// scriptDelay is slow enough for a person to see the text arrive.
const scriptDelay = 60 * time.Millisecond

// answers is what answers the turns, and what new conversations can do.
type answers struct {
	model  string
	runner session.Runner
	mode   policy.Pair
}

// answerer reads the settings and makes what answers the turns.
func answerer(getenv func(string) string, socket string, useScript bool, log *slog.Logger) (a answers, err error) {
	settings, err := config.Load(getenv)
	if err != nil {
		return a, err
	}
	mode, err := startMode(settings)
	if err != nil {
		return a, err
	}
	if useScript {
		return answers{scripted.Model, scripted.Runner{Delay: scriptDelay}, mode}, nil
	}
	chosen, _ := settings.Get(config.ModelName)
	family, err := provider.FamilyFor(chosen.Value)
	if err != nil {
		return a, fmt.Errorf("%w (set in %s)", err, chosen.Origin)
	}
	key, err := config.Credential(getenv)
	if err != nil {
		return a, err
	}
	place, _ := settings.Get(config.ModelAnthropicWorkspace)
	transport, err := provider.NewAnthropic(settings.String(config.ModelBaseURL, ""), key, provider.Workspace{ID: place.Value, From: place.Origin})
	if err != nil {
		return a, err
	}
	cfg := loop.Config{Model: chosen.Value, Provider: provider.New(family, transport), Log: log}
	instructed, err := settings.Bool(config.BehaviorInstructions, true)
	if err != nil {
		return a, err
	}
	if instructed {
		cfg.Instructions = func(workspace string) ([]behavior.Instruction, error) { return config.Instructions(getenv, workspace) }
	}
	remembers, err := settings.Bool(config.MemoryEnabled, true)
	if err != nil {
		return a, err
	}
	entries, err := settings.Count(config.MemoryMaxEntries, memory.DefaultEntries)
	if err != nil {
		return a, err
	}
	if remembers {
		cfg.MemoryEntries = entries
	}
	if cfg.Check, err = settings.Bool(config.DoneEnabled, true); err != nil {
		return a, err
	}
	command := strings.TrimSpace(settings.String(config.VerifyCommand, ""))
	cfg.Criterion = loop.Criterion{Name: command, Command: command}
	home, err := os.UserHomeDir()
	if err != nil {
		return a, fmt.Errorf("find the home directory: %w", err)
	}
	cfg.Mode, cfg.Sandbox = mode.Sandbox, sandbox.Defaults(getenv, home)
	// Whoever reaches a daemon can run anything, so no command does.
	usual := server.SocketPath(func(string) string { return "" })
	cfg.Sandbox.Daemons = []string{filepath.Dir(usual), server.SocketPath(getenv), socket}
	if cfg.Sandbox.Backend, err = backend(settings); err != nil {
		return a, err
	}
	if mode.Sandbox == policy.ModeFullAccess && mode.Approval == policy.PolicyNever {
		log.Warn("new conversations have no sandbox and never ask: nothing stops a command")
	}
	engine, err := loop.New(cfg)
	if err != nil {
		return a, err
	}
	return answers{chosen.Value, engine, mode}, nil
}

// startMode returns what new conversations can do. A name that does not exist
// is an error: the nearest one could be wider than what was meant.
func startMode(settings config.Resolved) (policy.Pair, error) {
	pair, _ := policy.Named("assist")
	pair.Sandbox = policy.SandboxMode(settings.String(config.SandboxMode, string(pair.Sandbox)))
	pair.Approval = policy.ApprovalPolicy(settings.String(config.ApprovalPolicy, string(pair.Approval)))
	if !pair.Valid() {
		return pair, fmt.Errorf("DCODE_SANDBOX_MODE is read-only, workspace-write or full-access, and DCODE_APPROVAL_POLICY is untrusted, on-request or never, not %q and %q", pair.Sandbox, pair.Approval)
	}
	return pair, nil
}

func backend(settings config.Resolved) (string, error) {
	name := settings.String(config.SandboxBackend, sandbox.BackendAuto)
	if known := []string{sandbox.BackendAuto, sandbox.BackendSeatbelt, sandbox.BackendBubblewrap, sandbox.BackendNone}; !slices.Contains(known, name) {
		return "", fmt.Errorf("DCODE_SANDBOX_BACKEND is one of %s, not %q", strings.Join(known, ", "), name)
	}
	return name, nil
}
