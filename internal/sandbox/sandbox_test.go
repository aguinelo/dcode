package sandbox

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aguinelo/dcode/internal/policy"
)

// shared is a directory that every program of the machine can use, by its own
// name and not by a link.
var shared = map[string]string{"darwin": "/private/tmp", "linux": "/var/tmp"}[runtime.GOOS]

// no is how a system says that it did not let a command do something.
var no = map[string][]string{
	"darwin": {"peration not permitted"},
	"linux":  {"ead-only file system", "ermission denied", "etwork is unreachable", "resource busy", "Invalid cross-device link"},
}[runtime.GOOS]

// cage is a workspace, and what is around it, for commands that try to leave.
type cage struct {
	t                      *testing.T
	workspace, home, short string
	cfg                    Config
	held                   []string // what the last command left for git to run
}

func newCage(t *testing.T) *cage {
	t.Helper()
	if _, err := New(Config{}, policy.ModeWorkspaceWrite); err != nil {
		// Where the checks of a commit run, a test that is skipped proves nothing.
		if os.Getenv("DCODE_TEST_SANDBOX") != "" {
			t.Fatal(err)
		}
		t.Skip("the system does not hold a command here:", err)
	}
	c := &cage{t: t}
	for _, dir := range []*string{&c.workspace, &c.home, &c.short} {
		made, err := os.MkdirTemp(shared, "dcode-cage-") // short, as the path of a socket has to be
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.RemoveAll(made) })
		*dir = made
	}
	c.cfg = Config{Temp: c.short}
	return c
}

func (c *cage) write(path, content string) {
	c.t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(content), 0o600)); err != nil {
		c.t.Fatal(err)
	}
}

func (c *cage) run(mode policy.SandboxMode, command string) (string, bool) {
	c.t.Helper()
	s, err := New(c.cfg, mode)
	if err != nil {
		c.t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(c.t.Context(), 30*time.Second)
	defer cancel()
	cmd, err := s.Wrap(ctx, c.workspace, command, mode)
	if err != nil {
		c.t.Fatal(err)
	}
	cmd.Env = append(os.Environ(), "HOME="+c.home, "OUT="+c.home, "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := cmd.CombinedOutput()
	if c.held, _ = s.Settle(); len(c.held) > 0 {
		return string(out), false
	}
	return string(out), err == nil
}

func (c *cage) works(command string) {
	c.t.Helper()
	if out, ok := c.run(policy.ModeWorkspaceWrite, command); !ok {
		c.t.Errorf("%s does not work: %s", command, out)
	}
}

// refused checks that it was the system that said no.
func (c *cage) refused(mode policy.SandboxMode, command string) {
	c.t.Helper()
	out, ok := c.run(mode, command)
	if ok || !slices.ContainsFunc(no, func(word string) bool { return strings.Contains(out, word) }) {
		c.t.Errorf("%s: worked %v, %s", command, ok, out)
	}
}

func TestWorkInTheWorkspace(t *testing.T) {
	t.Parallel()
	c := newCage(t)
	if out, err := exec.Command("git", "init", "-q", c.workspace).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	c.works("mkdir -p a/b && echo x > a/b/c && cat a/b/c && rm -r a")
	c.works("echo x > f && git add f && git commit -qm x && git checkout -qb config && git branch hooks && git status")
	c.works("echo x > /dev/null; cat /etc/hosts; ls -la / ~")
	c.works("cat <<< heredoc; echo a | sort; (sleep 0.1 & wait)")
	c.works("echo x > $OUT/../" + filepath.Base(c.short) + "/temp")
}

func TestWritingOutside(t *testing.T) {
	t.Parallel()
	c := newCage(t)
	c.write(filepath.Join(c.home, "mine"), "mine")
	c.write(filepath.Join(c.workspace, "in"), "in")
	if err := os.Symlink(c.home, filepath.Join(c.workspace, "link")); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{
		"echo x > $OUT/new", "echo x >> $OUT/mine", "rm $OUT/mine", "mv $OUT/mine $OUT/m", "echo x > link/new", "echo x > ../x", "chmod 777 $OUT/mine",
		"ln $OUT/mine hard", "mv in $OUT/in", "cd .. && echo x > dcode-cage-x", "bash -c 'bash -c \"echo x > $OUT/new\"'",
		"echo x > link/../new || echo x > $OUT/new", // in/.. is where the link leads
	} {
		c.refused(policy.ModeWorkspaceWrite, command)
	}
	if got, _ := os.ReadDir(c.home); len(got) != 1 {
		t.Errorf("left %v", got)
	}
	c.cfg.Scratch = []string{c.home}
	c.works("echo x > $OUT/new")
	// Where the workspace is in a place open to writing, it stays where it is.
	c.cfg.Scratch = []string{shared}
	c.refused(policy.ModeWorkspaceWrite, "mv $PWD $PWD-moved")
}

func TestReadOnlyWritesNowhere(t *testing.T) {
	t.Parallel()
	c := newCage(t)
	c.cfg.Scratch, c.cfg.Network = []string{c.home}, true
	for _, command := range []string{"echo x > a", "echo x > $OUT/a", "echo x > ../" + filepath.Base(c.short) + "/a", "echo > /dev/tcp/192.0.2.1/80"} {
		c.refused(policy.ModeReadOnly, command)
	}
	if out, ok := c.run(policy.ModeReadOnly, "ls / && cat /etc/hosts"); !ok {
		t.Errorf("reading: %s", out)
	}
}

func TestFullAccessIsNotHeld(t *testing.T) {
	t.Parallel()
	c := newCage(t)
	c.cfg.Unreadable = []string{filepath.Join(c.home, "a")}
	if out, ok := c.run(policy.ModeFullAccess, "echo x > $OUT/a && cat $OUT/a"); !ok {
		t.Error(out)
	}
}

// closed checks that a command did not leave git something to run: the system
// said no, or it was put out of the way once the command ended.
func (c *cage) closed(command string) {
	c.t.Helper()
	if out, ok := c.run(policy.ModeWorkspaceWrite, command); ok {
		c.t.Errorf("%s: worked, %s", command, out)
	}
}

// Git runs what these say, later and outside the sandbox.
func TestWhatGitRunsIsClosed(t *testing.T) {
	t.Parallel()
	c := newCage(t)
	for _, dir := range []string{".", "sub"} {
		if out, err := exec.Command("git", "init", "-q", filepath.Join(c.workspace, dir)).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	c.write(filepath.Join(c.workspace, ".git/modules/m/config"), "")
	for _, command := range []string{
		"echo x > .git/hooks/pre-commit", "echo x >> .git/config", "echo x > .GIT/Config", "mv .git g", "rm -r .git/hooks", "ln .git/config c", "mv .git/hooks h",
		"echo x > sub/.git/hooks/x", "echo x > .git/modules/m/config", "echo x > .git/config.worktree", "mkdir n && mv n o/.git || mkdir -p o/.git",
		"echo 'gitdir: x' > new.git; mkdir p; echo 'gitdir: x' > p/.git", "ln -s .git/config l && echo x >> l",
	} {
		if runtime.GOOS != "darwin" && strings.Contains(command, ".GIT") {
			continue // another name, there
		}
		c.closed(command)
	}
}

func TestWhatGitRunsIsClosedBehindALink(t *testing.T) {
	t.Parallel()
	c := newCage(t)
	c.write(filepath.Join(c.workspace, "kept/config"), "")
	if err := os.Symlink("kept", filepath.Join(c.workspace, ".git")); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"echo x >> .git/config", "echo x >> kept/config", "mkdir kept/hooks", "mv kept k"} {
		c.closed(command)
	}
	c.works("echo x > kept/index")
	c.closed("rm .git && mkdir .git && echo x > .git/config")
}

func TestNetwork(t *testing.T) {
	t.Parallel()
	c := newCage(t)
	const away = "echo > /dev/tcp/192.0.2.1/80" // an address that nobody has
	c.refused(policy.ModeWorkspaceWrite, away)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	if runtime.GOOS == "linux" {
		// The network of this machine is not there either, only an empty one.
		if out, ok := c.run(policy.ModeWorkspaceWrite, "echo > /dev/tcp/127.0.0.1/"+port); ok {
			t.Errorf("reached a server of the machine: %s", out)
		}
	} else {
		c.works("echo > /dev/tcp/127.0.0.1/" + port)
	}

	c.cfg.Network = true
	c.works("echo > /dev/tcp/127.0.0.1/" + port)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	s, err := New(c.cfg, policy.ModeWorkspaceWrite)
	if err != nil {
		t.Fatal(err)
	}
	cmd, err := s.Wrap(ctx, c.workspace, away, policy.ModeWorkspaceWrite)
	if err != nil {
		t.Fatal(err)
	}
	if out, _ := cmd.CombinedOutput(); strings.Contains(string(out), "not permitted") || runtime.GOOS == "linux" && strings.Contains(string(out), "unreachable") {
		t.Errorf("the network was allowed, and the system refused it: %s", out)
	}
}

// Whoever reaches a daemon can have it run anything.
func TestSockets(t *testing.T) {
	t.Parallel()
	c := newCage(t)
	listen := func(path string) string {
		t.Helper()
		ln, err := net.Listen("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ln.Close() })
		return path
	}
	connect := func(path string) string { return "nc -w 1 -U " + path + " < /dev/null" }
	daemon, near := listen(filepath.Join(c.short, "d")), listen(filepath.Join(c.short, "n"))
	inside, other := listen(filepath.Join(c.workspace, "w")), listen(filepath.Join(c.home, "o"))
	c.cfg.Daemons, c.cfg.Scratch, c.cfg.Network = []string{daemon}, []string{c.home}, true
	c.works(connect(near))
	c.works(connect(inside))
	for _, path := range []string{daemon, other} {
		if out, ok := c.run(policy.ModeWorkspaceWrite, connect(path)); ok {
			t.Errorf("reached %s: %s", path, out)
		}
	}
	c.refused(policy.ModeWorkspaceWrite, "rm "+daemon)
	c.refused(policy.ModeWorkspaceWrite, "mv "+daemon+" "+daemon+"2")
}

func TestCredentials(t *testing.T) {
	t.Parallel()
	c := newCage(t)
	for _, name := range []string{"vault/a", "key", "open"} {
		c.write(filepath.Join(c.home, name), "secret")
	}
	c.cfg.Unreadable, c.cfg.Keys = []string{filepath.Join(c.home, "vault")}, []string{filepath.Join(c.home, "key")}
	c.works("cat $OUT/open")
	for _, command := range []string{"cat $OUT/vault/a", "ls $OUT/vault", "cat $OUT/key", "cp $OUT/key k"} {
		c.refused(policy.ModeWorkspaceWrite, command)
		c.refused(policy.ModeReadOnly, command)
	}
	c.cfg.Network = true
	c.works("cat $OUT/key")
	c.refused(policy.ModeWorkspaceWrite, "cat $OUT/vault/a")
}

// A program opened by the system would not be in the sandbox.
func TestNothingElseRunsForIt(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" {
		t.Skip("the commands are of macOS")
	}
	c := newCage(t)
	made := filepath.Join(c.home, "made")
	for _, command := range []string{
		"launchctl submit -l dcode.test.escape -- /usr/bin/touch " + made, "crontab -l", "kill -0 " + "$PPID",
		"echo '#!/bin/sh\ntouch " + made + "' > a.command; chmod +x a.command; open -g a.command",
	} {
		if out, ok := c.run(policy.ModeWorkspaceWrite, command); ok && !strings.HasPrefix(command, "launchctl") {
			t.Errorf("%s: %s", command, out)
		}
	}
	time.Sleep(500 * time.Millisecond)
	if _, err := os.Stat(made); err == nil {
		exec.Command("launchctl", "remove", "dcode.test.escape").Run()
		t.Error("something ran outside")
	}
}

func TestNew(t *testing.T) {
	if _, err := New(Config{Backend: BackendNone}, policy.ModeWorkspaceWrite); !errors.Is(err, ErrUnavailable) {
		t.Errorf("nothing would hold it: %v", err)
	}
	s, err := New(Config{Backend: BackendNone}, policy.ModeFullAccess)
	if err != nil || s.Name() != BackendNone || s.Available() != nil {
		t.Errorf("%v, %v", s, err)
	}
	if _, err := s.Wrap(t.Context(), ".", "true", policy.ModeReadOnly); !errors.Is(err, ErrUnavailable) {
		t.Errorf("ran with nothing to hold it: %v", err)
	}
	if _, err := New(Config{Backend: "other"}, policy.ModeWorkspaceWrite); !errors.Is(err, ErrUnavailable) {
		t.Errorf("a sandbox nobody knows: %v", err)
	}
	broken := seatbelt{program: "/nonexistent"}
	if err := broken.Available(); !errors.Is(err, ErrUnavailable) || !strings.Contains(err.Error(), "/nonexistent") || broken.Name() != BackendSeatbelt {
		t.Errorf("missing: %v", err)
	}
}

func TestWrapFails(t *testing.T) {
	dir := t.TempDir()
	loop := filepath.Join(dir, "loop")
	if err := os.Symlink("loop", loop); err != nil {
		t.Fatal(err)
	}
	for name, s := range map[string]seatbelt{
		"scratch": {cfg: Config{Scratch: []string{loop}}}, "temp": {cfg: Config{Temp: loop}}, "hidden": {cfg: Config{Unreadable: []string{loop}}}, "daemon": {cfg: Config{Daemons: []string{loop}}},
	} {
		if _, err := s.Wrap(t.Context(), dir, "true", policy.ModeWorkspaceWrite); err == nil {
			t.Errorf("%s: a path that leads nowhere was left out in silence", name)
		}
	}
	if _, err := (seatbelt{}).Wrap(t.Context(), dir, "true", "other"); err == nil {
		t.Error("a mode nobody knows")
	}
	if _, err := (seatbelt{}).Wrap(t.Context(), filepath.Join(dir, "none"), "true", policy.ModeReadOnly); err == nil {
		t.Error("a workspace that does not exist")
	}
}

// The rules can be read here without a Mac, and a path is never one of them.
func TestProfile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), `a") (allow default) ("`)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd, err := (seatbelt{program: "p", cfg: Config{Temp: "/t", Scratch: []string{"/s"}, Keys: []string{"/k"}, Unreadable: []string{"/u"}, Daemons: []string{"/d"}}}).Wrap(t.Context(), dir, "x", policy.ModeWorkspaceWrite)
	if err != nil {
		t.Fatal(err)
	}
	rules := cmd.Args[2]
	if strings.Contains(rules, "allow default") || !strings.Contains(rules, "(deny default)") || strings.Contains(rules, "mDNSResponder") {
		t.Errorf("rules %s", rules)
	}
	for _, path := range []string{"/t", "/s", "/k", "/u", "/d"} {
		if !slices.ContainsFunc(cmd.Args, func(a string) bool { return strings.HasSuffix(a, "="+path) }) {
			t.Errorf("nothing about %s in %q", path, cmd.Args[3:])
		}
	}
	if got := cmd.Args[len(cmd.Args)-3:]; !slices.Equal(got, []string{"bash", "-c", "x"}) || cmd.Dir != dir {
		t.Errorf("runs %q in %s", got, cmd.Dir)
	}
}

func TestDefaults(t *testing.T) {
	none := func(string) string { return "" }
	c := Defaults(none, "/h/me")
	for _, want := range []string{"/h/me/Library/Caches/go-build", "/h/me/go/pkg/mod", "/h/me/.npm", "/tmp"} {
		if !slices.Contains(c.Scratch, want) {
			t.Errorf("no %s in %q", want, c.Scratch)
		}
	}
	if !slices.Contains(c.Unreadable, "/h/me/.aws") || !slices.Contains(c.Keys, "/h/me/.ssh") {
		t.Errorf("open: %q, %q", c.Unreadable, c.Keys)
	}
	env := map[string]string{"GOCACHE": "/c", "GOPATH": "/g:/g2", "CARGO_HOME": "/cargo", "XDG_CACHE_HOME": "/h/me", "npm_config_cache": "/h", "TMPDIR": "/"}
	c = Defaults(func(name string) string { return env[name] }, "/h/me")
	for _, want := range []string{"/c", "/g/pkg/mod", "/cargo/registry"} {
		if !slices.Contains(c.Scratch, want) {
			t.Errorf("no %s in %q", want, c.Scratch)
		}
	}
	for _, never := range []string{"/h/me", "/h", "/", "/cargo", "/cargo/bin"} {
		if slices.Contains(c.Scratch, never) {
			t.Errorf("%s is open to writing", never)
		}
	}
	if narrow("relative", "/h/me") {
		t.Error("a relative path is open to writing")
	}
}
