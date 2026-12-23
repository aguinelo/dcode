package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"time"

	"github.com/aguinelo/dcode/internal/policy"
	"github.com/aguinelo/dcode/internal/session"
)

// stopLimit is how long turns and clients have to end when the daemon stops.
const stopLimit = 10 * time.Second

// Config says how a daemon runs.
type Config struct {
	Socket   string
	StateDir string
	Model    string
	Runner   session.Runner
	Mode     policy.Pair  // of new sessions
	Log      *slog.Logger // slog.Default if nil
	Ready    func()       // called once the socket accepts connections; may be nil

	ApprovalTimeout time.Duration // session.DefaultApprovalTimeout if zero
}

// Run serves sessions until ctx ends, then interrupts the running turns,
// ends the event streams and removes the socket.
func Run(ctx context.Context, cfg Config) error {
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	// The store comes first: its lock settles which daemon owns the sessions
	// before either of them touches the socket.
	store, err := session.OpenStore(session.Config{
		Dir: filepath.Join(cfg.StateDir, "sessions"), Model: cfg.Model, Runner: cfg.Runner, Log: cfg.Log, Mode: cfg.Mode,
		ApprovalTimeout: cfg.ApprovalTimeout,
	})
	if err != nil {
		return err
	}
	ln, err := listen(cfg.Socket)
	if err != nil {
		return errors.Join(err, store.Close(ctx))
	}

	srv := &http.Server{
		Handler:           newHandler(store, pingInterval),
		ReadHeaderTimeout: 10 * time.Second,
		ErrorLog:          slog.NewLogLogger(cfg.Log.Handler(), slog.LevelError),
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()
	if cfg.Ready != nil {
		cfg.Ready()
	}

	var serveErr error
	select {
	case <-ctx.Done():
	case err := <-failed:
		serveErr = fmt.Errorf("serve %s: %w", cfg.Socket, err)
	}

	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopLimit)
	defer cancel()
	storeErr := store.Close(stopCtx) // ends the streams, so Shutdown can finish
	stopErr := srv.Shutdown(stopCtx)
	if stopErr != nil {
		stopErr = errors.Join(fmt.Errorf("a client did not disconnect in time: %w", stopErr), srv.Close())
	}
	if serveErr == nil {
		<-failed // Shutdown does not close a socket that Serve had not reached yet
	}
	return errors.Join(serveErr, storeErr, stopErr)
}
