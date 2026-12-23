package main

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/aguinelo/dcode/internal/behavior"
	"github.com/aguinelo/dcode/internal/config"
	"github.com/aguinelo/dcode/internal/loop"
	"github.com/aguinelo/dcode/internal/memory"
	"github.com/aguinelo/dcode/internal/provider"
	"github.com/aguinelo/dcode/internal/sandbox"
	"github.com/aguinelo/dcode/internal/scripted"
	"github.com/aguinelo/dcode/internal/server"
	"github.com/aguinelo/dcode/internal/session"
)

// scriptDelay is slow enough for a person to see the text arrive.
const scriptDelay = 60 * time.Millisecond

// answerer returns what answers the turns, and its name.
func answerer(getenv func(string) string, socket string, useScript bool, log *slog.Logger) (model string, r session.Runner, err error) {
	if useScript {
		return scripted.Model, scripted.Runner{Delay: scriptDelay}, nil
	}
	settings, err := config.Load(getenv)
	if err != nil {
		return "", nil, err
	}
	chosen, _ := settings.Get(config.ModelName)
	family, err := provider.FamilyFor(chosen.Value)
	if err != nil {
		return "", nil, fmt.Errorf("%w (set in %s)", err, chosen.Origin)
	}
	key, err := config.Credential(getenv)
	if err != nil {
		return "", nil, err
	}
	transport, err := provider.NewAnthropic(settings.String(config.ModelBaseURL, ""), key, settings.String(config.ModelAnthropicWorkspace, ""))
	if err != nil {
		return "", nil, err
	}
	cfg := loop.Config{Model: chosen.Value, Provider: provider.New(family, transport), Log: log}
	instructed, err := settings.Bool(config.BehaviorInstructions, true)
	if err != nil {
		return "", nil, err
	}
	if instructed {
		cfg.Instructions = func(workspace string) ([]behavior.Instruction, error) { return config.Instructions(getenv, workspace) }
	}
	remembers, err := settings.Bool(config.MemoryEnabled, true)
	if err != nil {
		return "", nil, err
	}
	entries, err := settings.Count(config.MemoryMaxEntries, memory.DefaultEntries)
	if err != nil {
		return "", nil, err
	}
	if remembers {
		cfg.MemoryEntries = entries
	}
	if cfg.Check, err = settings.Bool(config.DoneEnabled, true); err != nil {
		return "", nil, err
	}
	command := strings.TrimSpace(settings.String(config.VerifyCommand, ""))
	cfg.Criterion = loop.Criterion{Name: command, Command: command}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", nil, fmt.Errorf("find the home directory: %w", err)
	}
	if runtime.GOOS == "darwin" { // elsewhere, dcode asks before each command
		box := sandbox.Defaults(getenv, home)
		// Whoever reaches a daemon can run anything, so no command does.
		usual := server.SocketPath(func(string) string { return "" })
		box.Daemons = []string{filepath.Dir(usual), server.SocketPath(getenv), socket}
		cfg.Sandbox = &box
	}
	engine, err := loop.New(cfg)
	if err != nil {
		return "", nil, err
	}
	return chosen.Value, engine, nil
}
