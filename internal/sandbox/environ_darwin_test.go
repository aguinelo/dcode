package sandbox

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/aguinelo/dcode/internal/policy"
)

// TestMain is also the program that the test below runs in the sandbox.
func TestMain(m *testing.M) {
	if pid, err := strconv.Atoi(os.Getenv("DCODE_TEST_LOOK_AT")); err == nil {
		raw, err := unix.SysctlRaw("kern.procargs2", pid)
		switch {
		case err != nil:
			os.Stdout.WriteString("no: " + err.Error())
		case strings.Contains(string(raw), "DCODE_TEST_SECRET="):
			os.Stdout.WriteString("found")
		default:
			os.Stdout.WriteString("nothing")
		}
		os.Exit(0)
	}
	if os.Getenv("DCODE_TEST_SECRET") != "" {
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// The daemon has the key of the model in its environment.
func TestTheEnvironmentOfAnotherProcess(t *testing.T) {
	t.Parallel()
	c := newCage(t)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	holder := exec.Command(self)
	holder.Env = append(os.Environ(), "DCODE_TEST_SECRET=x")
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { holder.Process.Kill(); holder.Wait() }()
	look := "DCODE_TEST_LOOK_AT=" + strconv.Itoa(holder.Process.Pid) + " '" + self + "'"
	if out, _ := c.run(policy.ModeFullAccess, look); out != "found" {
		t.Fatalf("with no sandbox: %s", out)
	}
	for _, mode := range []policy.SandboxMode{policy.ModeWorkspaceWrite, policy.ModeReadOnly} {
		if out, _ := c.run(mode, look); !strings.HasPrefix(out, "no: ") {
			t.Errorf("%s: %s", mode, out)
		}
	}
	c.works("DCODE_TEST_LOOK_AT=$$ '" + self + "'") // its own is not a secret
}
