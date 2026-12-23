package sandbox

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/aguinelo/dcode/internal/policy"
)

// seatbelt is the sandbox of macOS, by way of its own command.
type seatbelt struct {
	cfg     Config
	program string
}

func (seatbelt) Name() string { return BackendSeatbelt }

// Settle has nothing to do: the system refuses by name what is not there yet.
func (seatbelt) Settle() ([]string, error) { return nil, nil }

func (s seatbelt) Available() error {
	out, err := exec.Command(s.program, "-p", "(version 1)(allow default)", "/usr/bin/true").CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s does not work here, which is what happens when dcode itself runs inside a sandbox: %s", ErrUnavailable, s.program, strings.TrimSpace(string(out)+" "+err.Error()))
	}
	return nil
}

func (s seatbelt) Wrap(ctx context.Context, workdir, command string, mode policy.SandboxMode) (*exec.Cmd, error) {
	if mode == policy.ModeFullAccess {
		return none{}.Wrap(ctx, workdir, command, mode)
	}
	profile, err := s.profile(workdir, mode)
	if err != nil {
		return nil, err
	}
	args := []string{"-p", profile.text()}
	for i, path := range profile.paths {
		args = append(args, "-D", fmt.Sprintf("P%d=%s", i, path))
	}
	cmd := exec.CommandContext(ctx, s.program, append(args, "bash", "-c", command)...)
	cmd.Dir = workdir
	return cmd, nil
}

// profile is a set of Seatbelt rules. Paths go as parameters, so that no name
// of a directory can be read as a rule.
type profile struct {
	rules []string
	paths []string
}

func (p *profile) add(rule string) { p.rules = append(p.rules, rule) }

// path returns how a rule names a path.
func (p *profile) path(path string) string {
	p.paths = append(p.paths, path)
	return fmt.Sprintf(`(param "P%d")`, len(p.paths)-1)
}

func (p *profile) text() string { return strings.Join(p.rules, "\n") }

// base lets a program start and talk to itself. The services in it answer
// questions; none of them opens a program or a document, which would then be
// outside the sandbox. Reading is open, or no interpreter would load.
//
// The environment of another process can hold a key, dcode's own among them.
// Two rules open it, process-info and sysctl, and the default closes neither:
// each has to be denied by name.
const base = `(version 1)
(deny default)
(allow process-exec)
(allow process-fork)
(allow signal (target same-sandbox))
(deny process-info*)
(allow process-info* (target same-sandbox))
(allow sysctl-read)
(deny sysctl-read (sysctl-name-prefix "kern.procargs"))
(allow ipc-posix-sem)
(allow user-preference-read)
(allow mach-lookup
	(global-name "com.apple.system.opendirectoryd.libinfo")
	(global-name "com.apple.system.opendirectoryd.membership")
	(global-name "com.apple.system.logger")
	(global-name "com.apple.system.notification_center")
	(global-name "com.apple.bsd.dirhelper")
	(global-name "com.apple.FSEvents"))
(allow file-read*)
(allow file-write* file-ioctl (literal "/dev/null") (literal "/dev/zero") (literal "/dev/dtracehelper"))
(allow pseudo-tty)
(allow file-write* file-ioctl (literal "/dev/ptmx"))
(deny file-read-data (literal "/dev/tty") (regex #"^/dev/ttys[0-9]+$"))
(allow file-read* file-write* file-ioctl (require-all (regex #"^/dev/ttys[0-9]+$") (extension "com.apple.sandbox.pty")))`

// local is the network of this machine alone: a test that opens a server
// needs it.
const local = `(allow network-bind network-inbound (local ip "localhost:*"))
(allow network-outbound (remote ip "localhost:*"))`

// anywhere is the network, the resolver of names and the checking of
// certificates. Sockets of programs are not in it.
const anywhere = `(allow network-bind network-inbound (local ip))
(allow network-outbound (remote ip))
(allow network-outbound (literal "/private/var/run/mDNSResponder"))
(allow system-socket)
(allow mach-lookup
	(global-name "com.apple.trustd")
	(global-name "com.apple.trustd.agent")
	(global-name "com.apple.SystemConfiguration.configd")
	(global-name "com.apple.SystemConfiguration.DNSConfiguration")
	(global-name "com.apple.networkd"))`

// What git reads to know what to run: written now, it would run later, with
// nothing holding it.
const (
	gitItself = `#"/\.[gG][iI][tT]$"`
	gitRuns   = `#"/\.[gG][iI][tT]/(modules/.+/|worktrees/[^/]+/)?([hH][oO][oO][kK][sS]|[cC][oO][nN][fF][iI][gG](\.[wW][oO][rR][kK][tT][rR][eE][eE])?|[cC][oO][mM][mM][oO][nN][dD][iI][rR]|[gG][iI][tT][dD][iI][rR])(/|$)"`
)

func (s seatbelt) profile(workdir string, mode policy.SandboxMode) (*profile, error) {
	if mode != policy.ModeReadOnly && mode != policy.ModeWorkspaceWrite {
		return nil, fmt.Errorf("there is no sandbox mode %q", mode)
	}
	root, err := policy.Resolve(workdir, ".")
	if err != nil {
		return nil, err
	}
	real := func(paths []string) (found []string, err error) {
		for _, path := range paths {
			a, err := policy.Resolve(workdir, path)
			if err != nil {
				return nil, fmt.Errorf("prepare the sandbox: %w", err)
			}
			found = append(found, a.Path)
		}
		return found, nil
	}

	p := &profile{rules: []string{base}}
	if mode == policy.ModeWorkspaceWrite {
		scratch, err := real(s.cfg.Scratch)
		if err != nil {
			return nil, err
		}
		own := []string{root.Path}
		if s.cfg.Temp != "" {
			temp, err := real([]string{s.cfg.Temp})
			if err != nil {
				return nil, err
			}
			own = append(own, temp...)
		}
		for _, path := range append(scratch, own...) {
			p.add("(allow file-write* (subpath " + p.path(path) + "))")
		}
		// Only in directories of its own: a shared one has the sockets of other
		// programs, and some of those run whatever they are told.
		for _, path := range own {
			in := "(subpath " + p.path(path) + ")"
			p.add("(allow network-bind (local unix-socket " + in + "))")
			p.add("(allow network-outbound (remote unix-socket " + in + "))")
		}
		p.add(local)
		if s.cfg.Network {
			p.add(anywhere)
		}
		workspace := "(subpath " + p.path(root.Path) + ")"
		for _, names := range []string{gitItself, gitRuns} {
			p.add("(deny file-write* (require-all " + workspace + " (regex " + names + ")))")
		}
		// Moved to another name, where writing is open, it would not be the
		// workspace of the rules above.
		for path := root.Path; path != filepath.Dir(path); path = filepath.Dir(path) {
			p.add("(deny file-write-unlink (literal " + p.path(path) + "))")
		}
		// The directory of git can have another name, behind a link.
		git, err := policy.Resolve(workdir, ".git")
		if err != nil {
			return nil, err
		}
		p.add("(deny file-write* (literal " + p.path(git.Path) + "))")
		for _, name := range []string{"hooks", "config", "config.worktree"} {
			p.add("(deny file-write* (subpath " + p.path(filepath.Join(git.Path, name)) + "))")
		}
	}

	// The last rule that matches wins, so what is never open comes at the end.
	hidden := s.cfg.Unreadable
	if !s.cfg.Network {
		hidden = append(append([]string{}, hidden...), s.cfg.Keys...)
	}
	hidden, err = real(hidden)
	if err != nil {
		return nil, err
	}
	for _, path := range hidden {
		p.add("(deny file-read-data file-write* (subpath " + p.path(path) + "))")
	}
	daemons, err := real(s.cfg.Daemons)
	if err != nil {
		return nil, err
	}
	for _, path := range daemons {
		in := "(subpath " + p.path(path) + ")"
		p.add("(deny file-write* " + in + ")")
		p.add("(deny network-bind (local unix-socket " + in + "))")
		p.add("(deny network-outbound (remote unix-socket " + in + "))")
	}
	return p, nil
}
