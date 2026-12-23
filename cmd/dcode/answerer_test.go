package main

import (
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/aguinelo/dcode/internal/sandbox"
)

func TestAnswerer(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		name  string
		vars  map[string]string
		model string
		says  string
	}{
		{"a key is enough", map[string]string{"DCODE_API_KEY": "k"}, "claude-opus-5-6", ""},
		{"another model", map[string]string{"DCODE_API_KEY": "k", "DCODE_MODEL": "claude-haiku-5-5"}, "claude-haiku-5-5", ""},
		{"no key", nil, "", "DCODE_API_KEY"},
		{"a model of nobody", map[string]string{"DCODE_API_KEY": "k", "DCODE_MODEL": "gpt-9"}, "", "DCODE_MODEL"},
		{"a workspace that is not one", map[string]string{"DCODE_API_KEY": "k", "DCODE_ANTHROPIC_WORKSPACE": "a b"}, "", "DCODE_ANTHROPIC_WORKSPACE"},
		{"no instructions", map[string]string{"DCODE_API_KEY": "k", "DCODE_BEHAVIOR_INSTRUCTIONS_ENABLED": "false"}, "claude-opus-5-6", ""},
		{"a switch that is not one", map[string]string{"DCODE_API_KEY": "k", "DCODE_BEHAVIOR_INSTRUCTIONS_ENABLED": "maybe"}, "", "DCODE_BEHAVIOR_INSTRUCTIONS_ENABLED"},
		{"no memory", map[string]string{"DCODE_API_KEY": "k", "DCODE_MEMORY_ENABLED": "false"}, "claude-opus-5-6", ""},
		{"a memory that is no switch", map[string]string{"DCODE_API_KEY": "k", "DCODE_MEMORY_ENABLED": "maybe"}, "", "DCODE_MEMORY_ENABLED"},
		{"a memory of no size", map[string]string{"DCODE_API_KEY": "k", "DCODE_MEMORY_MAX_ENTRIES": "0"}, "", "DCODE_MEMORY_MAX_ENTRIES"},
		{"no check", map[string]string{"DCODE_API_KEY": "k", "DCODE_DONE_ENABLED": "false"}, "claude-opus-5-6", ""},
		{"a check that is no switch", map[string]string{"DCODE_API_KEY": "k", "DCODE_DONE_ENABLED": "maybe"}, "", "DCODE_DONE_ENABLED"},
		{"an address in the clear", map[string]string{"DCODE_API_KEY": "k", "DCODE_BASE_URL": "http://example.com"}, "", "https"},
	} {
		getenv := func(name string) string {
			if name == "DCODE_CONFIG_DIR" {
				return dir
			}
			return c.vars[name]
		}
		model, r, err := answerer(getenv, "/tmp/x.sock", false, slog.New(slog.DiscardHandler))
		if errors.Is(err, sandbox.ErrUnavailable) {
			t.Skip(err) // where a sandbox runs the tests, there is none to be had
		}
		if model != c.model || (r == nil) != (c.says != "") || c.says != "" && (err == nil || !strings.Contains(err.Error(), c.says)) {
			t.Errorf("%s: %q, %v", c.name, model, err)
		}
	}
}
