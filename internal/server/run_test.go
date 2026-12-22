package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aguinelo/dcode/internal/protocol"
	"github.com/aguinelo/dcode/internal/session"
)

// serve runs a whole daemon and returns a client and a function that stops it.
func serve(t *testing.T, socket, state string, r session.Runner) (*daemon, func() error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	ready, done := make(chan struct{}), make(chan error, 1)
	go func() {
		done <- Run(ctx, Config{
			Socket: socket, StateDir: state, Model: "test-model", Runner: r,
			Log: slog.New(slog.DiscardHandler), Ready: func() { close(ready) },
		})
	}()
	select {
	case <-ready:
	case err := <-done:
		cancel()
		t.Fatalf("Run ended before it was ready: %v", err)
	case <-time.After(waitLimit):
		cancel()
		t.Fatal("daemon did not start")
	}
	client := unixClient(socket)
	stopped := false
	stop := func() error {
		if stopped {
			return nil
		}
		stopped = true
		cancel()
		select {
		case err := <-done:
			client.CloseIdleConnections()
			return err
		case <-time.After(waitLimit):
			return errors.New("daemon did not stop")
		}
	}
	t.Cleanup(func() { stop() })
	return &daemon{t: t, client: client}, stop
}

func TestRun_StopsCleanlyAndResumesAfterARestart(t *testing.T) {
	dir := shortDir(t)
	socket, state := filepath.Join(dir, "s"), filepath.Join(dir, "state")

	d, stop := serve(t, socket, state, hangs)
	id := d.create().ID
	d.submit(id)
	attached := d.attach(id, "")
	if err := stop(); err != nil {
		t.Fatalf("stop: %v", err)
	}
	before := attached.until(protocol.EventTurnCompleted)
	if _, err := attached.lines.ReadByte(); err != io.EOF {
		t.Errorf("stream after shutdown: %v, want a clean end", err)
	}
	if done := parse[protocol.TurnCompleted](t, string(before[len(before)-1].Payload)); done.Reason != protocol.ReasonInterrupted {
		t.Errorf("reason = %q, want interrupted", done.Reason)
	}
	if _, err := os.Lstat(socket); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("socket was left behind: %v", err)
	}

	d, _ = serve(t, socket, state, says(1, "back"))
	if again := d.attach(id, "").until(protocol.EventTurnCompleted); !reflect.DeepEqual(again, before) {
		t.Error("the session changed across the restart")
	}
	d.submit(id)
	d.attach(id, "?from="+strconv.Itoa(len(before)+1)).until(protocol.EventTurnCompleted)
}

func TestRun_RefusesASecondDaemon(t *testing.T) {
	dir := shortDir(t)
	socket, state := filepath.Join(dir, "s"), filepath.Join(dir, "state")
	d, _ := serve(t, socket, state, says(1, "ok"))

	cfg := Config{Socket: socket, StateDir: filepath.Join(dir, "other"), Runner: hangs}
	if err := Run(context.Background(), cfg); !errors.Is(err, ErrRunning) || !strings.Contains(err.Error(), socket) {
		t.Errorf("same socket: %v, want ErrRunning naming it", err)
	}
	cfg = Config{Socket: filepath.Join(dir, "s2"), StateDir: state, Runner: hangs}
	if err := Run(context.Background(), cfg); !errors.Is(err, session.ErrInUse) {
		t.Errorf("same sessions: %v, want ErrInUse", err)
	}
	if _, err := os.Lstat(cfg.Socket); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the refused daemon left its socket: %v", err)
	}
	d.create() // the first one still works
}

func TestListen_SocketIsForTheOwnerOnly(t *testing.T) {
	path := filepath.Join(shortDir(t), "s")
	ln, err := listen(path)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o700 {
		t.Errorf("socket mode = %o, want 700", perm)
	}
}

func TestListen_ReplacesASocketNobodyAnswers(t *testing.T) {
	path := filepath.Join(shortDir(t), "s")
	old, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	old.SetUnlinkOnClose(false)
	old.Close()

	ln, err := listen(path)
	if err != nil {
		t.Fatalf("listen over an orphan: %v", err)
	}
	ln.Close()
}

func TestListen_NeverRemovesAFileThatIsNotASocket(t *testing.T) {
	path := filepath.Join(shortDir(t), "notes.txt")
	if err := os.WriteFile(path, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := listen(path); err == nil {
		t.Fatal("listen accepted a regular file")
	}
	if data, _ := os.ReadFile(path); string(data) != "mine" {
		t.Errorf("file is now %q", data)
	}
}

func TestListen_SaysWhenItCannotListen(t *testing.T) {
	path := filepath.Join(shortDir(t), "missing", "s")
	if _, err := listen(path); err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("listen = %v, want an error naming %s", err, path)
	}
}

func TestPrivateDir(t *testing.T) {
	base := t.TempDir()
	open, link, file := filepath.Join(base, "open"), filepath.Join(base, "link"), filepath.Join(base, "file")
	mine := filepath.Join(base, "mine")
	for _, err := range []error{
		os.Mkdir(open, 0o700), os.Chmod(open, 0o755), os.Symlink(base, link), os.WriteFile(file, nil, 0o600),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	for range 2 { // creates it, then accepts it
		if err := privateDir(mine); err != nil {
			t.Fatalf("privateDir: %v", err)
		}
	}
	if info, _ := os.Stat(mine); info.Mode().Perm() != 0o700 {
		t.Errorf("mode = %o, want 700", info.Mode().Perm())
	}
	for _, path := range []string{open, link, file, "/", filepath.Join(base, "no", "parent")} {
		if err := privateDir(path); err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("privateDir(%s) = %v, want a refusal naming it", path, err)
		}
	}
}

func TestPaths(t *testing.T) {
	t.Setenv("HOME", "/home/me")
	env := func(kv ...string) func(string) string {
		return func(k string) string {
			for i := 0; i < len(kv); i += 2 {
				if kv[i] == k {
					return kv[i+1]
				}
			}
			return ""
		}
	}
	if got, want := SocketPath(env()), "/tmp/dcode-"+strconv.Itoa(os.Getuid())+"/dcode.sock"; got != want {
		t.Errorf("default socket = %s, want %s", got, want)
	}
	if got := SocketPath(env("DCODE_SOCKET", "/x/s")); got != "/x/s" {
		t.Errorf("DCODE_SOCKET gave %s", got)
	}
	for want, getenv := range map[string]func(string) string{
		"/home/me/.local/state/dcode": env(),
		"/xdg/dcode":                  env("XDG_STATE_HOME", "/xdg"),
		"/chosen":                     env("XDG_STATE_HOME", "/xdg", "DCODE_STATE_DIR", "/chosen"),
	} {
		if got, err := StateDir(getenv); err != nil || got != want {
			t.Errorf("StateDir = %s, %v; want %s", got, err, want)
		}
	}
	t.Setenv("HOME", "")
	if _, err := StateDir(env()); err == nil {
		t.Error("StateDir without a home did not fail")
	}
}

func TestRun_LeavesNoSocketBehind(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1)) // so that serving starts late
	dir := shortDir(t)
	socket := filepath.Join(dir, "s")
	for range 50 {
		ctx, cancel := context.WithCancel(context.Background())
		err := Run(ctx, Config{Socket: socket, StateDir: filepath.Join(dir, "state"), Runner: hangs, Log: slog.New(slog.DiscardHandler), Ready: cancel})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(socket); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("Run returned with the socket still open: %v", err)
		}
	}
}
