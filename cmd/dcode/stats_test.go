package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aguinelo/dcode/internal/protocol"
	"github.com/aguinelo/dcode/internal/session"
)

func TestStats(t *testing.T) {
	state, here := t.TempDir(), t.TempDir()
	t.Chdir(here)
	here, err := os.Getwd() // as dcode sees it
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DCODE_STATE_DIR", state)
	t.Setenv("DCODE_LANG", "pt-BR")
	now := time.Now()
	call := func(args ...string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := stats(args, now, &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}
	if code, out, _ := call(); code != 0 || !strings.Contains(out, "Nenhuma conversa") {
		t.Errorf("before any conversation: %d %q", code, out)
	}

	dir := filepath.Join(state, "sessions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	record := func(title string, at time.Time) string {
		id := session.NewID()
		var lines bytes.Buffer
		for i, e := range []struct {
			typ protocol.EventType
			v   any
		}{
			{protocol.EventSessionCreated, protocol.Session{ID: id, Workspace: here, Model: "claude-opus-5-6"}},
			{protocol.EventTurnStarted, protocol.TurnStarted{TurnID: "t", Text: title}},
			{protocol.EventModelCalled, protocol.ModelCalled{TurnID: "t", Model: "claude-opus-5-6", Usage: &protocol.Usage{InputTokens: 250_000}}},
			{protocol.EventTurnCompleted, protocol.TurnCompleted{TurnID: "t", Reason: protocol.ReasonDone}},
		} {
			raw, err := json.Marshal(e.v)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.NewEncoder(&lines).Encode(protocol.Event{Seq: uint64(i + 1), SessionID: id, Type: e.typ, At: at, Payload: raw}); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, id+".jsonl"), lines.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		return id
	}
	old := record("a antiga", now.AddDate(0, 0, -10))
	record("a nova", now.Add(-time.Hour))
	if err := os.WriteFile(filepath.Join(dir, session.NewID()+".jsonl"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		args []string
		code int
		out  string
		err  string
	}{
		{nil, 0, "a nova\n", "left out"},
		{[]string{old}, 0, "a antiga\n", ""},
		{[]string{"--days", "7"}, 0, "Últimos 7 dias, 1 conversa\n", "left out"},
		{[]string{"--days", "30"}, 0, "US$ 2,0000", "left out"},
		{[]string{"--days", "0"}, 2, "", "from 1"},
		{[]string{"--days", "7", old}, 2, "", "not both"},
		{[]string{"a", "b"}, 2, "", "not both"},
		{[]string{"--bogus"}, 2, "", "bogus"},
		{[]string{session.NewID()}, 1, "", "not found"},
	} {
		code, out, errs := call(c.args...)
		if code != c.code || !strings.Contains(out, c.out) || (c.err == "") != (errs == "") || !strings.Contains(errs, c.err) {
			t.Errorf("%v: %d\n%s\n%s", c.args, code, out, errs)
		}
	}
}
