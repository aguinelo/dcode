package main

import (
	"errors"
	"log/slog"
	"os"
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
		{"a sandbox that does not exist", map[string]string{"DCODE_API_KEY": "k", "DCODE_SANDBOX_MODE": "loose"}, "", "loose"},
		{"a policy that does not exist", map[string]string{"DCODE_API_KEY": "k", "DCODE_APPROVAL_POLICY": "sometimes"}, "", "sometimes"},
		{"what holds nothing", map[string]string{"DCODE_API_KEY": "k", "DCODE_SANDBOX_BACKEND": "none"}, "", "no sandbox"},
		{"and nobody has what holds", map[string]string{"DCODE_API_KEY": "k", "DCODE_SANDBOX_BACKEND": "docker"}, "", "docker"},
		{"no sandbox at all", map[string]string{"DCODE_API_KEY": "k", "DCODE_SANDBOX_BACKEND": "none", "DCODE_SANDBOX_MODE": "full-access"}, "claude-opus-5-6", ""},
		{"an address in the clear", map[string]string{"DCODE_API_KEY": "k", "DCODE_BASE_URL": "http://example.com"}, "", "https"},
	} {
		getenv := func(name string) string {
			if name == "DCODE_CONFIG_DIR" {
				return dir
			}
			return c.vars[name]
		}
		got, err := answerer(getenv, "/tmp/x.sock", false, slog.New(slog.DiscardHandler))
		if errors.Is(err, sandbox.ErrUnavailable) && os.Getenv("DCODE_TEST_SANDBOX") == "" && c.vars["DCODE_SANDBOX_BACKEND"] == "" {
			t.Skip(err) // where a sandbox runs the tests, there is none to be had
		}
		if got.model != c.model || (got.runner == nil) != (c.says != "") || c.says != "" && (err == nil || !strings.Contains(err.Error(), c.says)) {
			t.Errorf("%s: %q, %v", c.name, got.model, err)
		}
	}
}

func TestAnswerer_TheModeOfNewConversations(t *testing.T) {
	dir := t.TempDir()
	for want, vars := range map[string]map[string]string{
		"assist": {}, "auto": {"DCODE_SANDBOX_MODE": "full-access"}, "plan": {"DCODE_SANDBOX_MODE": "read-only", "DCODE_APPROVAL_POLICY": "never"},
		"": {"DCODE_SANDBOX_MODE": "read-only"},
	} {
		vars["DCODE_CONFIG_DIR"] = dir
		got, err := answerer(func(name string) string { return vars[name] }, "/tmp/x.sock", true, slog.New(slog.DiscardHandler))
		if err != nil || got.mode.Name() != want {
			t.Errorf("%v: %+v, %v", vars, got.mode, err)
		}
	}
}
