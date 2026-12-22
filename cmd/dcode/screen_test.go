package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConnect(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "dcode-test-") // short enough for a socket path
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	socket := filepath.Join(dir, "s")
	t.Setenv("DCODE_STATE_DIR", filepath.Join(dir, "state"))
	t.Setenv("DCODE_CONFIG_DIR", t.TempDir())
	t.Setenv("DCODE_API_KEY", "")

	if _, err := connect(t.Context(), socket, false); err == nil || !strings.Contains(err.Error(), "DCODE_API_KEY") {
		t.Errorf("without a daemon or a key: %v", err)
	}
	inside, err := connect(t.Context(), socket, true)
	if err != nil {
		t.Fatal(err)
	}
	other, err := connect(t.Context(), socket, false) // finds the one running
	if err != nil {
		t.Fatal(err)
	}
	if inside.gone == nil || other.gone != nil {
		t.Error("only the daemon inside the program can take it down")
	}
	if err := other.stop(); err != nil || !inside.client.Alive(t.Context()) {
		t.Errorf("leaving stopped a daemon that is not ours: %v", err)
	}
	if _, err := connect(t.Context(), filepath.Join(dir, "s2"), true); err == nil || !strings.Contains(err.Error(), "another daemon") {
		t.Errorf("a second daemon on the same sessions: %v", err)
	}
	if err := inside.stop(); err != nil || inside.client.Alive(t.Context()) {
		t.Errorf("stop = %v", err)
	}
}

func TestPlace(t *testing.T) {
	t.Setenv("HOME", "/home/ana")
	for path, want := range map[string]string{"/home/ana/x/y": "~/x/y", "/home/anabel": "/home/anabel", "/srv": "/srv"} {
		if got := place(path); got != want {
			t.Errorf("place(%q) = %q, want %q", path, got, want)
		}
	}
}
