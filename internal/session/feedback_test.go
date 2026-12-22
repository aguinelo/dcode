package session

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aguinelo/dcode/internal/protocol"
)

func TestReadAll(t *testing.T) {
	if logs, damaged, err := ReadAll(filepath.Join(t.TempDir(), "none")); logs != nil || damaged != nil || err != nil {
		t.Errorf("before any daemon: %v, %v, %v", logs, damaged, err)
	}
	dir := t.TempDir()
	s := openTestStore(t, dir, says)
	sess := createSession(t, s)
	submit(t, sess, "hi")
	follow(t, sess, protocol.EventTurnCompleted)
	if err := errors.Join(sess.Note("a note"), sess.Judge(protocol.VerdictSolved)); err != nil {
		t.Fatal(err)
	}
	id := sess.Info().ID
	path := filepath.Join(dir, id+".jsonl")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	bad := NewID()
	for name, content := range map[string]string{bad + ".jsonl": "{}\n", "notes.txt": "x"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	logs, damaged, err := ReadAll(dir) // while the daemon has it open
	if err != nil || len(logs) != 1 || damaged == nil || !strings.Contains(damaged.Error(), bad) {
		t.Fatalf("%d logs, damaged %v, %v", len(logs), damaged, err)
	}
	last := logs[0][len(logs[0])-1]
	if last.Type != protocol.EventSessionVerdict || string(last.Payload) != `{"verdict":"solved"}` {
		t.Errorf("the last event is %s %s", last.Type, last.Payload)
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Error("reading changed the record")
	}
	if events, err := Read(dir, id); err != nil || len(events) != len(logs[0]) {
		t.Errorf("one: %d events, %v", len(events), err)
	}
	if _, err := Read(dir, NewID()); !errors.Is(err, ErrNotFound) {
		t.Errorf("one that is not there: %v", err)
	}
	if _, err := Read(dir, "../x"); !errors.Is(err, ErrInvalidID) {
		t.Errorf("a path: %v", err)
	}
	if _, err := Read(dir, bad); err == nil {
		t.Error("a damaged one was read")
	}
	if _, _, err := ReadAll(path); err == nil {
		t.Error("a file was read as a directory")
	}
}
