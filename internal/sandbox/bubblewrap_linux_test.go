package sandbox

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aguinelo/dcode/internal/policy"
)

// The daemon has the key of the model in its environment.
func TestTheEnvironmentOfAnotherProcess(t *testing.T) {
	t.Parallel()
	c := newCage(t)
	holder := exec.Command("bash", "-c", "sleep 60; true", "in-the-arguments")
	holder.Env = append(os.Environ(), "DCODE_TEST_SECRET=in-the-daemon")
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { holder.Process.Kill(); holder.Wait() }()
	const look = "cat /proc/[0-9]*/environ /proc/[0-9]*/cmdline 2>/dev/null | tr '\\0' '\\n'"
	if out, _ := c.run(policy.ModeFullAccess, look); !strings.Contains(out, "in-the-daemon") {
		t.Fatalf("with no sandbox: %s", out)
	}
	for _, mode := range []policy.SandboxMode{policy.ModeWorkspaceWrite, policy.ModeReadOnly} {
		if out, _ := c.run(mode, look); strings.Contains(out, "in-the-") || !strings.Contains(out, "PATH=") {
			t.Errorf("%s: %s", mode, out)
		}
		if out, ok := c.run(mode, fmt.Sprintf("kill -0 %d", holder.Process.Pid)); ok {
			t.Errorf("%s: can end the programs of the person: %s", mode, out)
		}
	}
}

// What a mount covers is still under it, for whoever can take the mount away.
func TestNothingUncoversWhatIsCovered(t *testing.T) {
	t.Parallel()
	c := newCage(t)
	c.write(filepath.Join(c.home, "vault/a"), "secret")
	c.write(filepath.Join(c.home, "key"), "secret")
	c.write(filepath.Join(c.home, "mine"), "mine")
	c.cfg.Unreadable = []string{filepath.Join(c.home, "vault"), filepath.Join(c.home, "key")}
	for _, command := range []string{
		"umount $OUT/key; cat $OUT/key", "umount -l $OUT/vault; cat $OUT/vault/a", "chmod 700 $OUT/vault; ls $OUT/vault/a", "chmod 600 $OUT/key; grep secret $OUT/key",
		"unshare -Urm sh -c 'umount $OUT/key; umount -l $OUT/vault; cat $OUT/key $OUT/vault/a'",
		"mount -o remount,rw / ; echo x > $OUT/mine", "unshare -Urm sh -c 'mount -o remount,bind,rw / ; echo x > $OUT/mine'",
		"ls /proc/1/root$OUT/vault/a", "echo x > /proc/self/root$OUT/mine",
	} {
		if out, ok := c.run(policy.ModeWorkspaceWrite, command); ok || strings.Contains(out, "secret") {
			t.Errorf("%s: %s", command, out)
		}
	}
	if got, _ := os.ReadFile(filepath.Join(c.home, "mine")); string(got) != "mine" {
		t.Errorf("written outside: %s", got)
	}
}

// Programs leave their sockets in these, and a file in the shared temporary
// directory can be of anyone.
func TestTheDirectoriesOfOtherPrograms(t *testing.T) {
	t.Parallel()
	c := newCage(t)
	made, err := os.MkdirTemp("/tmp", "dcode-other-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(made)
	c.cfg.Scratch = []string{"/tmp"}
	if out, ok := c.run(policy.ModeWorkspaceWrite, "ls "+made); ok {
		t.Errorf("sees %s: %s", made, out)
	}
	c.works("echo x > /tmp/a && cat /tmp/a && test -z \"$(ls /run | grep -v -e current-system -e systemd)\"")
	if _, err := os.Stat("/tmp/a"); err == nil {
		t.Error("what it wrote in /tmp is there for the others")
	}
}

func TestAWorkspaceUnderTmp(t *testing.T) {
	t.Parallel()
	c := newCage(t)
	made, err := os.MkdirTemp("/tmp", "dcode-ws-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(made)
	c.workspace = made
	c.write(filepath.Join(made, "a"), "x")
	c.works("cat a && echo y > b")
	c.refused(policy.ModeReadOnly, "cat a && echo y > c")
	c.refused(policy.ModeReadOnly, "echo y > /tmp/c")
	if got, err := os.ReadFile(filepath.Join(made, "b")); string(got) != "y\n" {
		t.Errorf("%q, %v", got, err)
	}
}

// A socket that does not look at files is of a network, and there is another.
func TestAbstractSockets(t *testing.T) {
	t.Parallel()
	c := newCage(t)
	ln, err := net.Listen("unix", "@"+filepath.Base(c.short))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if out, _ := c.run(policy.ModeWorkspaceWrite, "cat /proc/net/unix"); !strings.Contains(out, "Path") || strings.Contains(out, filepath.Base(c.short)) {
		t.Errorf("sees %s", out)
	}
}
