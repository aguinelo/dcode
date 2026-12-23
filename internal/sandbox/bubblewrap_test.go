package sandbox

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/aguinelo/dcode/internal/policy"
)

// machine is a directory with a /proc of its own, a bwrap that does what
// script says, and room for the path of a socket.
func machine(t *testing.T, script string) (b *bubblewrap, dir string) {
	t.Helper()
	base := "" // on Linux not /tmp, which no command sees
	if runtime.GOOS == "linux" {
		base = shared
	}
	dir, err := os.MkdirTemp(base, "bw")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		t.Fatal(err)
	}
	b = newBubblewrap(Config{})
	b.proc, b.program = filepath.Join(dir, "proc"), filepath.Join(dir, "bwrap")
	if err := errors.Join(
		os.MkdirAll(filepath.Join(b.proc, "net"), 0o755), os.Mkdir(filepath.Join(dir, "ws"), 0o755),
		os.WriteFile(filepath.Join(b.proc, "net/unix"), []byte("Num RefCount Protocol Flags Type St Inode Path\n0: 2 0 0 1 1 7 @abstract\n0: 2 0 0 1 1 8\n"), 0o644),
		os.WriteFile(b.program, []byte("#!/bin/sh\n"+script), 0o755),
	); err != nil {
		t.Fatal(err)
	}
	return b, dir
}

// Who reads this has just installed dcode, and has to know what to do.
func TestBubblewrapSaysWhatIsMissing(t *testing.T) {
	b, _ := machine(t, "exit 0")
	if err := b.Available(); err != nil {
		t.Error(err)
	}
	for want, set := range map[string][2]string{
		"apparmor_parser -r":               {"kernel/apparmor_restrict_unprivileged_userns", "1"},
		"unprivileged_userns_clone=1":      {"kernel/unprivileged_userns_clone", "0"},
		"max_user_namespaces=":             {"user/max_user_namespaces", "0"},
		"inside a container that does not": {"kernel/apparmor_restrict_unprivileged_userns", "0"},
	} {
		b, _ := machine(t, "echo 'setting up uid map: Permission denied' >&2; exit 1")
		file := filepath.Join(b.proc, "sys", set[0])
		if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o755), os.WriteFile(file, []byte(set[1]+"\n"), 0o644)); err != nil {
			t.Fatal(err)
		}
		if err := b.Available(); !errors.Is(err, ErrUnavailable) || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "uid map") {
			t.Errorf("no %q in %v", want, err)
		}
	}
	b.program = "dcode-has-no-such-program"
	if err := b.Available(); !errors.Is(err, ErrUnavailable) || !strings.Contains(err.Error(), "apt install bubblewrap") {
		t.Errorf("missing: %v", err)
	}
}

func TestBubblewrapView(t *testing.T) {
	b, dir := machine(t, "")
	at := func(name string) string { return filepath.Join(dir, name) }
	for _, name := range []string{"scratch", "temp", "vault", "daemons", "ws/.git/hooks"} {
		if err := os.MkdirAll(at(name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"key", "ws/.git/config"} {
		if err := os.WriteFile(at(name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	table := "Num\n"
	for _, name := range []string{"s ock", "ws/own", "temp/own"} {
		ln, err := net.Listen("unix", at(name))
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		table += "0000: 00000002 00000000 00010000 0001 01 123 " + at(name) + "\n"
	}
	if err := os.WriteFile(filepath.Join(b.proc, "net/unix"), []byte(table+"0: 2 0 0 1 1 9 "+at("gone")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	b.cfg = Config{Scratch: []string{at("scratch"), at("none"), "/tmp"}, Temp: at("temp"), Unreadable: []string{at("vault"), at("nothing")}, Keys: []string{at("key")}, Daemons: []string{at("daemons")}}
	cmd, err := b.Wrap(t.Context(), at("ws"), "x", policy.ModeWorkspaceWrite)
	if err != nil {
		t.Fatal(err)
	}
	line := strings.Join(cmd.Args, "\n")
	last := -1
	for _, want := range [][]string{ // each goes over the ones before
		{"--ro-bind", "/", "/"},
		{"--bind", at("scratch"), at("scratch")}, {"--bind", at("ws"), at("ws")}, {"--bind", at("temp"), at("temp")},
		{"--bind", at("ws/.git"), at("ws/.git")}, {"--ro-bind", at("ws/.git/config"), at("ws/.git/config")},
		{"--perms", "0000", "--tmpfs", at("vault")}, {"--perms", "0000", "--ro-bind-data", "3", at("key")}, {"--perms", "0000", "--tmpfs", at("daemons")},
		{"--perms", "0000", "--ro-bind-data", "4", at("s ock")},
		{"--chdir", at("ws"), "bash", "-c", "x"},
	} {
		i := strings.Index(line, strings.Join(want, "\n"))
		if i <= last {
			t.Errorf("%q is missing or too early in %q", want, cmd.Args)
		}
		last = i
	}
	for _, not := range []string{"--share-net", at("none"), at("nothing"), at("ws/own"), at("temp/own"), at("gone"), "--bind\n/tmp\n"} {
		if strings.Contains(line, not) {
			t.Errorf("%q is in %q", not, cmd.Args)
		}
	}
	if len(cmd.ExtraFiles) != 2 {
		t.Errorf("%d files", len(cmd.ExtraFiles))
	}
	if held, err := b.Settle(); err != nil || held != nil {
		t.Errorf("%q, %v", held, err)
	}

	b.cfg.Network = true
	if cmd, err = b.Wrap(t.Context(), at("ws"), "x", policy.ModeWorkspaceWrite); err != nil || !slices.Contains(cmd.Args, "--share-net") || slices.Contains(cmd.Args, at("key")) {
		t.Errorf("with the network: %v, %v", cmd, err)
	}
	b = newBubblewrap(b.cfg)
	b.proc = at("proc")
	if cmd, err = b.Wrap(t.Context(), at("ws"), "x", policy.ModeReadOnly); err != nil || slices.Contains(cmd.Args, "--share-net") || slices.Contains(cmd.Args, "--bind") || !slices.Contains(cmd.Args, at("key")) {
		t.Errorf("to read only: %v, %v", cmd, err)
	}
	if held, err := b.Settle(); err != nil || held != nil {
		t.Errorf("%q, %v", held, err)
	}
}

func TestBubblewrapWrapFails(t *testing.T) {
	b, dir := machine(t, "")
	ws, loop := filepath.Join(dir, "ws"), filepath.Join(dir, "loop")
	if err := os.Symlink("loop", loop); err != nil {
		t.Fatal(err)
	}
	try := func(name string, cfg Config, workdir string, mode policy.SandboxMode) {
		t.Helper()
		b.cfg = cfg
		if _, err := b.Wrap(t.Context(), workdir, "true", mode); err == nil {
			t.Errorf("%s: left out in silence", name)
		}
	}
	try("scratch", Config{Scratch: []string{loop}}, ws, policy.ModeWorkspaceWrite)
	try("temp", Config{Temp: loop}, ws, policy.ModeWorkspaceWrite)
	try("hidden", Config{Unreadable: []string{loop}}, ws, policy.ModeWorkspaceWrite)
	try("daemon", Config{Daemons: []string{loop}}, ws, policy.ModeReadOnly)
	try("mode", Config{}, ws, "other")
	try("workspace", Config{}, filepath.Join(dir, "none"), policy.ModeReadOnly)
	try("all of the machine", Config{}, "/", policy.ModeWorkspaceWrite)
	b.proc = filepath.Join(dir, "none")
	try("sockets", Config{}, ws, policy.ModeWorkspaceWrite)
	if cmd, err := b.Wrap(t.Context(), ws, "x", policy.ModeFullAccess); err != nil || !slices.Equal(cmd.Args, []string{"bash", "-c", "x"}) || b.Name() != BackendBubblewrap {
		t.Errorf("%v, %v", cmd, err)
	}
}
