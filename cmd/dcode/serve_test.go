package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestServe_ListensUntilStopped(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "dcode-test-") // short enough for a socket path
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	socket := filepath.Join(dir, "s")
	t.Setenv("DCODE_SOCKET", socket)
	t.Setenv("DCODE_STATE_DIR", filepath.Join(dir, "state"))

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	out, stdout := io.Pipe()
	var stderr bytes.Buffer
	code := make(chan int, 1)
	go func() {
		code <- run(ctx, []string{"serve", "--scripted"}, stdout, &stderr)
		stdout.Close()
	}()

	line := make([]byte, 512)
	n, err := out.Read(line)
	if err != nil {
		t.Fatalf("no output: %v; stderr: %s", err, stderr.String())
	}
	if said := string(line[:n]); !strings.Contains(said, socket) || !strings.Contains(said, "not a model") {
		t.Errorf("serve said %q, want the socket and that this is not a model", said)
	}
	conn, err := net.Dial("unix", socket)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	conn.Close()

	cancel()
	select {
	case got := <-code:
		if got != 0 || stderr.Len() != 0 {
			t.Errorf("exit code %d, stderr %q", got, stderr.String())
		}
	case <-time.After(15 * time.Second):
		t.Fatal("serve did not stop")
	}
}
