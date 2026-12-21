package client

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aguinelo/dcode/internal/protocol"
	"github.com/aguinelo/dcode/internal/scripted"
	"github.com/aguinelo/dcode/internal/server"
)

const waitLimit = 10 * time.Second

// daemon runs a real daemon in dir and returns the function that stops it.
func daemon(t *testing.T, dir string, delay time.Duration) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	ready, done := make(chan struct{}), make(chan error, 1)
	go func() {
		done <- server.Run(ctx, server.Config{
			Socket: filepath.Join(dir, "s"), StateDir: dir, Model: scripted.Model, Runner: scripted.Runner{Delay: delay},
			Log: slog.New(slog.DiscardHandler), Ready: func() { close(ready) },
		})
	}()
	select {
	case <-ready:
	case err := <-done:
		cancel()
		t.Fatalf("daemon: %v", err)
	}
	stopped := false
	stop = func() {
		if !stopped {
			stopped = true
			cancel()
			if err := <-done; err != nil {
				t.Errorf("daemon: %v", err)
			}
		}
	}
	t.Cleanup(stop)
	return stop
}

func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "dcode-test-") // short enough for a socket path
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func testContext(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	t.Cleanup(cancel)
	return ctx
}

func TestClient_RunsATurn(t *testing.T) {
	dir, workspace := shortDir(t), t.TempDir()
	c, ctx := New(filepath.Join(dir, "s")), testContext(t)
	if c.Alive(ctx) {
		t.Fatal("Alive without a daemon")
	}
	daemon(t, dir, 0)
	if !c.Alive(ctx) {
		t.Fatal("not Alive with a daemon")
	}
	s, err := c.Create(ctx, workspace)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Submit(ctx, s.ID, "hello"); err != nil {
		t.Fatal(err)
	}
	if err := c.Interrupt(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	following, done := context.WithCancel(ctx)
	var seqs []uint64
	err = c.Follow(following, s.ID, 2, func(e protocol.Event) {
		seqs = append(seqs, e.Seq)
		if e.Type == protocol.EventTurnCompleted {
			done()
		}
	}, func(err error) {
		if err != nil {
			t.Errorf("connection: %v", err)
		}
	})
	if !errors.Is(err, context.Canceled) || len(seqs) < 2 || seqs[0] != 2 {
		t.Errorf("Follow = %v with events %v", err, seqs)
	}
	list, err := c.Conversations(ctx, workspace)
	if err != nil || len(list) != 1 || list[0].Title != "hello" {
		t.Errorf("Conversations = %+v, %v", list, err)
	}
}

func TestClient_FollowSurvivesARestart(t *testing.T) {
	dir := shortDir(t)
	c, ctx := New(filepath.Join(dir, "s")), testContext(t)
	stop := daemon(t, dir, 0)
	s, err := c.Create(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	following, cancel := context.WithCancel(ctx)
	events, lost, back := make(chan uint64, 100), make(chan struct{}, 100), make(chan struct{}, 100)
	done := make(chan error, 1)
	go func() {
		done <- c.Follow(following, s.ID, 1, func(e protocol.Event) { events <- e.Seq }, func(err error) {
			if err != nil {
				lost <- struct{}{}
			} else {
				back <- struct{}{}
			}
		})
	}()
	recv := func(what string, ch <-chan struct{}) {
		t.Helper()
		select {
		case <-ch:
		case <-ctx.Done():
			t.Fatalf("no %s", what)
		}
	}
	recv("first connection", back)
	stop()
	recv("loss", lost)
	daemon(t, dir, 0)
	recv("reconnection", back)
	if err := c.Submit(ctx, s.ID, "again"); err != nil {
		t.Fatal(err)
	}
	for want := uint64(1); want <= 5; want++ {
		select {
		case got := <-events:
			if got != want {
				t.Fatalf("event %d, want %d: each one exactly once", got, want)
			}
		case <-ctx.Done():
			t.Fatalf("no event %d", want)
		}
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("Follow = %v", err)
	}
}

func TestClient_SaysWhatTheDaemonRefused(t *testing.T) {
	dir := shortDir(t)
	daemon(t, dir, 0)
	c, ctx := New(filepath.Join(dir, "s")), testContext(t)

	_, relative := c.Create(ctx, "here")
	_, list := c.Conversations(ctx, "here")
	for name, tt := range map[string]struct {
		err  error
		code string
	}{
		"create":        {relative, protocol.CodeWorkspaceInvalid},
		"conversations": {list, protocol.CodeWorkspaceInvalid},
		"submit":        {c.Submit(ctx, "none", "x"), protocol.CodeSessionNotFound},
		"interrupt":     {c.Interrupt(ctx, "none"), protocol.CodeSessionNotFound},
		// A refusal will not change by asking again, so Follow must not retry.
		"follow": {c.Follow(ctx, "none", 1, func(protocol.Event) {}, func(error) {}), protocol.CodeSessionNotFound},
	} {
		var refused *Error
		if !errors.As(tt.err, &refused) || refused.Code != tt.code || refused.Error() == "" {
			t.Errorf("%s = %v, want %s", name, tt.err, tt.code)
		}
	}
}

func TestClient_AnswersThatAreNotTheProtocol(t *testing.T) {
	socket := filepath.Join(shortDir(t), "s")
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			w.WriteHeader(http.StatusBadGateway)
		}
		w.Write([]byte("data: hm\n\n"))
	})}
	go srv.Serve(ln)
	defer srv.Close()
	c, ctx := New(socket), testContext(t)

	if err := c.Submit(ctx, "x", "y"); err == nil || !strings.Contains(err.Error(), "502") {
		t.Errorf("Submit = %v, want the status", err)
	}
	if _, err := c.Conversations(ctx, ""); err == nil {
		t.Error("Conversations accepted text that is not JSON")
	}
	following, cancel := context.WithCancel(ctx)
	var lost error
	c.Follow(following, "x", 1, func(protocol.Event) { t.Error("made an event up") }, func(err error) {
		if err != nil {
			lost = err
			cancel()
		}
	})
	if lost == nil {
		t.Error("a broken stream was not reported")
	}
}

func TestClient_FollowBacksOffFromAStreamThatNeverWorks(t *testing.T) {
	socket := filepath.Join(shortDir(t), "s")
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("data: hm\n\n"))
	})}
	go srv.Serve(ln)
	defer srv.Close()

	ctx, cancel := context.WithCancel(testContext(t))
	start, lost := time.Now(), 0
	New(socket).Follow(ctx, "x", 1, func(protocol.Event) {}, func(err error) {
		if err != nil {
			if lost++; lost == 4 {
				cancel()
			}
		}
	})
	if waited := time.Since(start); waited < 600*time.Millisecond { // 100 + 200 + 400
		t.Errorf("four attempts in %v: the wait does not grow", waited)
	}
}
