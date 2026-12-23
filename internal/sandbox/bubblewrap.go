package sandbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/aguinelo/dcode/internal/policy"
)

// bubblewrap is the sandbox of Linux: a command gets a view of the machine
// made for it, in which only some places can be written. It is of one command.
type bubblewrap struct {
	cfg     Config
	program string
	proc    string // where the system tells about itself

	guard *guard   // nil if the command writes nowhere
	empty *os.File // what covers a file; open until the command ends
}

func newBubblewrap(cfg Config) *bubblewrap {
	return &bubblewrap{cfg: cfg, program: "bwrap", proc: "/proc"}
}

func (*bubblewrap) Name() string { return BackendBubblewrap }

// bare is a machine that can be read and not written, with no other process
// and no network but one of its own. The commands of a terminal are not in it:
// the session is new.
var bare = []string{
	"--unshare-all", "--die-with-parent", "--new-session",
	"--ro-bind", "/", "/", "--dev", "/dev", "--proc", "/proc",
}

func (b *bubblewrap) Available() error {
	if _, err := exec.LookPath(b.program); err != nil {
		return fmt.Errorf("%w: %s is not installed. Install the package bubblewrap: apt install bubblewrap, dnf install bubblewrap or pacman -S bubblewrap", ErrUnavailable, b.program)
	}
	out, err := exec.Command(b.program, append(slices.Clone(bare), "true")...).CombinedOutput()
	if err == nil {
		return nil
	}
	is := func(name, value string) bool {
		data, err := os.ReadFile(filepath.Join(b.proc, "sys", name))
		return err == nil && strings.TrimSpace(string(data)) == value
	}
	why := "this happens inside a container that does not let programs make namespaces"
	switch {
	case is("kernel/apparmor_restrict_unprivileged_userns", "1"):
		why = "AppArmor does not let it make namespaces, as Ubuntu sets since 23.10. Ubuntu has the profile that lets it: sudo apt install apparmor-profiles && sudo cp /usr/share/apparmor/extra-profiles/bwrap-userns-restrict /etc/apparmor.d/ && sudo apparmor_parser -r /etc/apparmor.d/bwrap-userns-restrict"
	case is("kernel/unprivileged_userns_clone", "0"):
		why = "this system lets only root make namespaces: sudo sysctl -w kernel.unprivileged_userns_clone=1"
	case is("user/max_user_namespaces", "0"):
		why = "this system lets nobody make namespaces: sudo sysctl -w user.max_user_namespaces=15000"
	}
	return fmt.Errorf("%w: %s does not work here (%s); %s", ErrUnavailable, b.program, strings.TrimSpace(string(out)+" "+err.Error()), why)
}

func (b *bubblewrap) Wrap(ctx context.Context, workdir, command string, mode policy.SandboxMode) (*exec.Cmd, error) {
	if mode == policy.ModeFullAccess {
		return none{}.Wrap(ctx, workdir, command, mode)
	}
	if mode != policy.ModeReadOnly && mode != policy.ModeWorkspaceWrite {
		return nil, fmt.Errorf("there is no sandbox mode %q", mode)
	}
	v := &view{args: slices.Clone(bare), workdir: workdir}
	root := v.real(".")
	v.build(b, root, mode)
	if v.err != nil {
		return nil, fmt.Errorf("prepare the sandbox: %w", v.err)
	}
	if mode == policy.ModeWorkspaceWrite {
		var err error
		if b.guard, err = newGuard(root); err != nil {
			return nil, err
		}
		v.keep(b.guard)
	}
	if v.err = v.close(b, root, mode); v.err != nil {
		return nil, fmt.Errorf("prepare the sandbox: %w", v.err)
	}
	cmd := exec.CommandContext(ctx, b.program, append(v.args, "--chdir", root, "bash", "-c", command)...)
	cmd.Dir = workdir
	for range v.files { // each is read to its end, which is where it starts
		if b.empty == nil {
			var err error
			if b.empty, err = os.Open(os.DevNull); err != nil {
				return nil, fmt.Errorf("prepare the sandbox: %w", err)
			}
		}
		cmd.ExtraFiles = append(cmd.ExtraFiles, b.empty)
	}
	return cmd, nil
}

func (b *bubblewrap) Settle() ([]string, error) {
	if b.empty != nil {
		_ = b.empty.Close() // nothing was written to it
		b.empty = nil
	}
	if b.guard == nil {
		return nil, nil
	}
	return b.guard.settle()
}

// view is what a command sees, as arguments for bubblewrap. They are applied
// in order, and each covers what the ones before put in the same place.
type view struct {
	args    []string
	workdir string
	hidden  []string // directories that are empty in the view
	open    []string // what was put back in them, or can be written
	files   []string // covered by an empty file of nobody
	err     error    // the first that happened
}

func (v *view) add(args ...string) { v.args = append(v.args, args...) }

// real follows the links of a path: a mount cannot be made through one.
func (v *view) real(path string) string {
	a, err := policy.Resolve(v.workdir, path)
	if err != nil && v.err == nil {
		v.err = err
	}
	return a.Path
}

func exists(path string) bool { _, err := os.Lstat(path); return err == nil }

// build puts in place what can be seen and written.
func (v *view) build(b *bubblewrap, root string, mode policy.SandboxMode) {
	// Programs leave their sockets here, and some run whatever they are told.
	// Looking at a socket is enough to reach it: that is not writing.
	temp := v.real("/tmp")
	for _, dir := range []string{temp, v.real("/run"), v.real("/var/run")} {
		if exists(dir) && !slices.Contains(v.hidden, dir) {
			v.hidden = append(v.hidden, dir)
			v.add("--tmpfs", dir)
		}
		if v.err == nil && within(root, dir) {
			v.err = fmt.Errorf("the workspace has %s in it; open dcode in the directory of a project", dir)
		}
	}
	// The names of the network, and the programs of NixOS, are there too.
	for _, path := range []string{v.real("/etc/resolv.conf"), "/run/current-system"} {
		if exists(path) && v.covered(path) {
			v.add("--ro-bind", path, path)
		}
	}
	if mode == policy.ModeReadOnly {
		v.add("--ro-bind", root, root)
		v.open = append(v.open, root)
		return
	}
	writable := []string{}
	for _, path := range b.cfg.Scratch {
		// The /tmp of the machine is of everyone; this command has its own.
		if path := v.real(path); path != temp {
			writable = append(writable, path)
		}
	}
	writable = append(writable, root)
	if b.cfg.Temp != "" {
		writable = append(writable, v.real(b.cfg.Temp))
	}
	for _, path := range writable {
		if v.err == nil && exists(path) { // where there is nothing, nothing can be put
			v.add("--bind", path, path)
			v.open = append(v.open, path)
		}
	}
}

// keep closes to writing what git runs. The directory is a mount too, so that
// no other can take its name.
func (v *view) keep(g *guard) {
	for _, dir := range g.dirs {
		v.add("--bind", dir, dir)
	}
	for _, path := range g.paths {
		info, err := os.Lstat(path)
		if err != nil || info.Mode()&fs.ModeSymlink != 0 || slices.Contains(g.dirs, path) {
			continue // a link cannot be a mount, and settle sees that it changed
		}
		v.add("--ro-bind", path, path)
	}
}

// covered reports whether a path of the machine is out of the view, because it
// is in an empty directory and nothing put it back.
func (v *view) covered(path string) bool {
	in := func(dirs []string) (longest int) {
		for _, dir := range dirs {
			if within(dir, path) {
				longest = max(longest, len(dir))
			}
		}
		return longest
	}
	return in(v.hidden) > in(v.open)
}

// close takes away what is never open, over all the rest.
func (v *view) close(b *bubblewrap, root string, mode policy.SandboxMode) error {
	secrets := b.cfg.Unreadable
	if !b.cfg.Network || mode == policy.ModeReadOnly {
		secrets = slices.Concat(secrets, b.cfg.Keys)
	}
	for _, path := range slices.Concat(secrets, b.cfg.Daemons) {
		if err := v.cover(v.real(path)); err != nil {
			return err
		}
	}
	inUse, err := sockets(filepath.Join(b.proc, "net", "unix"))
	if err != nil {
		return err
	}
	own := []string{root}
	if b.cfg.Temp != "" {
		own = append(own, v.real(b.cfg.Temp))
	}
	for _, path := range inUse {
		path := v.real(path)
		if slices.ContainsFunc(own, func(dir string) bool { return within(dir, path) }) {
			continue
		}
		if err := v.cover(path); err != nil {
			return err
		}
	}
	if b.cfg.Network && mode != policy.ModeReadOnly {
		v.add("--share-net")
	}
	if mode == policy.ModeReadOnly {
		for _, dir := range v.hidden {
			v.add("--remount-ro", dir)
		}
	}
	return v.err
}

// cover leaves nothing of a path in the view, not even to who owns it.
func (v *view) cover(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
		return nil // nothing there, or out of reach already
	}
	if err != nil {
		return err
	}
	switch {
	case v.covered(path):
	case info.IsDir():
		v.add("--perms", "0000", "--tmpfs", path)
		v.hidden = append(v.hidden, path)
	default:
		v.files = append(v.files, path)
		v.add("--perms", "0000", "--ro-bind-data", fmt.Sprint(2+len(v.files)), path) // 3 is the first after the usual ones
	}
	return nil
}

// sockets returns where the programs of this machine listen, wherever it is.
func sockets(table string) (paths []string, err error) {
	data, err := os.ReadFile(table)
	if err != nil {
		return nil, fmt.Errorf("find the sockets of other programs: %w", err)
	}
	for line := range bytes.Lines(data) {
		// Seven fields and a name, which can have spaces and can be missing.
		if at := bytes.Index(line, []byte(" /")); at >= 0 {
			path := strings.TrimRight(string(line[at+1:]), "\n")
			if info, err := os.Lstat(path); err == nil && info.Mode()&fs.ModeSocket != 0 && !slices.Contains(paths, path) {
				paths = append(paths, path)
			}
		}
	}
	return paths, nil
}
