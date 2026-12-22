package main

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/aguinelo/dcode/internal/config"
	"github.com/aguinelo/dcode/internal/loop"
	"github.com/aguinelo/dcode/internal/provider"
	"github.com/aguinelo/dcode/internal/scripted"
	"github.com/aguinelo/dcode/internal/session"
)

// scriptDelay is slow enough for a person to see the text arrive.
const scriptDelay = 60 * time.Millisecond

// answerer returns what answers the turns, and its name.
func answerer(getenv func(string) string, useScript bool, log *slog.Logger) (model string, r session.Runner, err error) {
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
	engine, err := loop.New(loop.Config{Model: chosen.Value, Provider: provider.New(family, transport), Log: log})
	if err != nil {
		return "", nil, err
	}
	return chosen.Value, engine, nil
}
