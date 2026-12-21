package server

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"syscall"
)

// ErrRunning reports a socket that another daemon answers.
var ErrRunning = errors.New("a daemon is already running")

// defaultSocket depends on nothing but the user, so a terminal, an SSH session
// and an app opened from the Dock all find the same daemon.
func defaultSocket() string {
	return fmt.Sprintf("/tmp/dcode-%d/dcode.sock", os.Getuid())
}

// SocketPath returns $DCODE_SOCKET, or the default path.
func SocketPath(getenv func(string) string) string {
	if path := getenv("DCODE_SOCKET"); path != "" {
		return path
	}
	return defaultSocket()
}

// StateDir returns $DCODE_STATE_DIR, or dcode's directory under the XDG state
// directory.
func StateDir(getenv func(string) string) (string, error) {
	if dir := getenv("DCODE_STATE_DIR"); dir != "" {
		return dir, nil
	}
	if dir := getenv("XDG_STATE_HOME"); dir != "" {
		return filepath.Join(dir, "dcode"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find the state directory (set DCODE_STATE_DIR to choose one): %w", err)
	}
	return filepath.Join(home, ".local", "state", "dcode"), nil
}

// listen opens the daemon's socket for its owner only. The socket is the trust
// boundary: whoever can connect can run turns. A path the user chose is taken
// as it is; the default one is in /tmp, so its directory is checked.
func listen(path string) (net.Listener, error) {
	if path == defaultSocket() {
		if err := privateDir(filepath.Dir(path)); err != nil {
			return nil, err
		}
	}
	if err := removeOrphan(path); err != nil {
		return nil, err
	}
	// The mode has to be right from the first instant, not after a chmod. The
	// umask is process-wide, and nothing else runs this early.
	old := syscall.Umask(0o077)
	ln, err := net.Listen("unix", path)
	syscall.Umask(old)
	if err != nil {
		return nil, fmt.Errorf("listen on %s: %w", path, err)
	}
	return ln, nil
}

// removeOrphan removes a socket left by a daemon that died. It fails if the
// socket is alive, or if path is anything else.
func removeOrphan(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("check socket: %w", err)
	}
	if info.Mode().Type() != fs.ModeSocket {
		return fmt.Errorf("%s exists and is not a socket", path)
	}
	conn, err := net.Dial("unix", path)
	if err == nil {
		conn.Close()
		return fmt.Errorf("%w on %s", ErrRunning, path)
	}
	// Only a refusal proves that nobody is listening.
	if !errors.Is(err, syscall.ECONNREFUSED) {
		return fmt.Errorf("check socket: %w", err)
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("remove orphan socket: %w", err)
	}
	return nil
}

// privateDir makes sure dir is a real directory that only this user can enter.
// In /tmp, anyone could have created it first.
func privateDir(dir string) error {
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("create socket directory: %w", err)
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("check socket directory: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("socket directory %s is not a directory", dir)
	}
	if owner, ok := info.Sys().(*syscall.Stat_t); !ok || int(owner.Uid) != os.Getuid() {
		return fmt.Errorf("socket directory %s belongs to another user", dir)
	}
	if perm := info.Mode().Perm(); perm&0o077 != 0 {
		return fmt.Errorf("socket directory %s is open to other users (mode %o); run chmod 700 on it", dir, perm)
	}
	return nil
}
