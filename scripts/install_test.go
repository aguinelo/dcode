// Package scripts tests the shell scripts that build and install a release.
package scripts

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var platforms = []string{"darwin_amd64", "darwin_arm64", "linux_amd64", "linux_arm64"}

// release is one published version: its files, by name.
type release map[string][]byte

func archive(t *testing.T, name, content string) []byte {
	t.Helper()
	var out bytes.Buffer
	zip := gzip.NewWriter(&out)
	w := tar.NewWriter(zip)
	if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(content))}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zip.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func newRelease(t *testing.T, version, program string) release {
	t.Helper()
	r := release{}
	for _, p := range platforms {
		r["dcode_"+version+"_"+p+".tar.gz"] = archive(t, "dcode", program)
	}
	r.sum()
	return r
}

func (r release) sum() {
	var sums strings.Builder
	for name, data := range r {
		if strings.HasSuffix(name, ".tar.gz") {
			fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(data), name)
		}
	}
	r["checksums.txt"] = []byte(sums.String())
}

func says(version string) string { return "#!/bin/sh\necho 'dcode " + version + " (abc, today)'\n" }

// machine is a computer to install on, and the site it installs from.
type machine struct {
	t       *testing.T
	home    string
	bin     string // comes first in PATH
	site    *httptest.Server
	asked   []string
	script  string
	version string
}

var pinned = regexp.MustCompile(`(?s)(# BEGIN PINNED\n).*(# END PINNED\n)`)

// bare is the installer without the digests that a release may have left in it.
func bare(t *testing.T) string {
	t.Helper()
	script, err := os.ReadFile("../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "install.sh")
	script = pinned.ReplaceAll(script, []byte("${1}pinned_version=''\npinned_sums=''\n$2"))
	if err := os.WriteFile(file, script, 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func newMachine(t *testing.T, releases map[string]release) *machine {
	t.Helper()
	m := &machine{t: t, home: t.TempDir(), bin: t.TempDir(), script: bare(t)}
	m.fake("cosign", "exit 127") // as if it was not there
	mux := http.NewServeMux()
	mux.HandleFunc("GET /releases/latest", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/releases/tag/v1.2.0", http.StatusFound)
	})
	mux.HandleFunc("GET /releases/tag/{tag}", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("GET /releases/download/{tag}/{file}", func(w http.ResponseWriter, r *http.Request) {
		m.asked = append(m.asked, r.PathValue("file"))
		data, ok := releases[r.PathValue("tag")][r.PathValue("file")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(data)
	})
	m.site = httptest.NewServer(mux)
	t.Cleanup(m.site.Close)
	return m
}

// fake puts a program of the machine's own before the real one.
func (m *machine) fake(name, script string) {
	m.t.Helper()
	if err := os.WriteFile(filepath.Join(m.bin, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		m.t.Fatal(err)
	}
}

func (m *machine) installed() string { return filepath.Join(m.home, ".local", "bin", "dcode") }

func (m *machine) install() (output string, ok bool) {
	m.t.Helper()
	script, err := os.ReadFile(m.script)
	if err != nil {
		m.t.Fatal(err)
	}
	temp := filepath.Join(m.home, "tmp")
	if err := os.MkdirAll(temp, 0o700); err != nil {
		m.t.Fatal(err)
	}
	cmd := exec.Command("sh")
	cmd.Stdin = bytes.NewReader(script) // as curl | sh does
	cmd.Env = []string{
		"PATH=" + m.bin + ":" + os.Getenv("PATH"), "HOME=" + m.home, "TMPDIR=" + temp,
		"DCODE_UPDATE_URL=" + m.site.URL, "DCODE_VERSION=" + m.version,
	}
	out, err := cmd.CombinedOutput()
	if left, _ := os.ReadDir(temp); len(left) > 0 {
		m.t.Errorf("left %v behind\n%s", left, out)
	}
	if dir, _ := filepath.Glob(filepath.Join(m.home, ".local", "bin", ".*")); len(dir) > 0 {
		m.t.Errorf("left %v behind", dir)
	}
	return string(out), err == nil
}

const uncovered = "could not check that the release was not replaced"

func TestInstall(t *testing.T) {
	t.Parallel()
	m := newMachine(t, map[string]release{"v1.2.0": newRelease(t, "1.2.0", says("1.2.0")), "v1.1.0": newRelease(t, "1.1.0", says("1.1.0"))})
	out, ok := m.install()
	if !ok || !strings.Contains(out, "dcode 1.2.0") {
		t.Fatalf("got %v\n%s", ok, out)
	}
	if got, err := exec.Command(m.installed(), "--version").Output(); err != nil || !strings.HasPrefix(string(got), "dcode 1.2.0") {
		t.Errorf("installed %q, %v", got, err)
	}
	if lines := strings.Split(strings.TrimSpace(out), "\n"); !strings.Contains(lines[len(lines)-1], uncovered) {
		t.Errorf("the last line does not say what was not checked:\n%s", out)
	}
	if !strings.Contains(out, ".local/bin is not in your PATH") {
		t.Errorf("nothing about PATH:\n%s", out)
	}
	for _, file := range m.asked {
		if strings.Contains(file, "sigstore") {
			t.Errorf("asked for a signature that nothing here can read")
		}
	}
	for _, version := range []string{"1.1.0", "v1.1.0"} {
		m.version = version
		if out, ok := m.install(); !ok || !strings.Contains(out, "dcode 1.1.0") {
			t.Errorf("%s: %v\n%s", version, ok, out)
		}
	}
}

// Whatever fails, nothing is left behind and what was installed still works.
func TestInstall_Refuses(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		change func(*machine, release)
		says   string
	}{
		"a changed archive": {func(_ *machine, r release) {
			for _, p := range platforms {
				r["dcode_1.2.0_"+p+".tar.gz"] = archive(t, "dcode", says("evil"))
			}
		}, "SHA-256"},
		"no line for the archive": {func(_ *machine, r release) { r["checksums.txt"] = []byte("abc  other\n") }, "checksums.txt"},
		"no checksums":            {func(_ *machine, r release) { delete(r, "checksums.txt") }, "checksums.txt"},
		"another version inside": {func(_ *machine, r release) {
			for _, p := range platforms {
				r["dcode_1.2.0_"+p+".tar.gz"] = archive(t, "dcode", says("1.1.0"))
			}
			r.sum()
		}, "1.1.0"},
		"it does not run": {func(_ *machine, r release) {
			for _, p := range platforms {
				r["dcode_1.2.0_"+p+".tar.gz"] = archive(t, "dcode", "#!/bin/sh\nexit 3\n")
			}
			r.sum()
		}, "does not run"},
		"another system":    {func(m *machine, _ release) { m.fake("uname", `[ "$1" = -s ] && echo Plan9 || echo x86_64`) }, "darwin_amd64, darwin_arm64, linux_amd64, linux_arm64"},
		"another processor": {func(m *machine, _ release) { m.fake("uname", `[ "$1" = -s ] && echo Linux || echo riscv64`) }, "Linux/riscv64"},
		"no such version":   {func(m *machine, _ release) { m.version = "9.9.9" }, "9.9.9"},
		"not a version":     {func(m *machine, _ release) { m.version = "../../x" }, "DCODE_VERSION"},
		"a bad signature": {func(m *machine, r release) {
			r["checksums.txt.sigstore.json"] = []byte("{}")
			m.fake("cosign", `[ "$1" = version ] && echo "GitVersion: v3.1.7" || exit 1`)
		}, "signature"},
		"a signature that left": {func(m *machine, _ release) { m.fake("cosign", `echo "GitVersion: v3.1.7"`) }, "sigstore"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRelease(t, "1.2.0", says("1.2.0"))
			m := newMachine(t, map[string]release{"v1.2.0": r})
			c.change(m, r)
			if err := os.MkdirAll(filepath.Dir(m.installed()), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(m.installed(), []byte("before"), 0o755); err != nil {
				t.Fatal(err)
			}
			out, ok := m.install()
			if ok || !strings.Contains(out, c.says) {
				t.Errorf("got %v\n%s", ok, out)
			}
			if got, _ := os.ReadFile(m.installed()); string(got) != "before" {
				t.Errorf("what was installed changed to %q", got)
			}
		})
	}
}

func TestInstall_Signed(t *testing.T) {
	t.Parallel()
	r := newRelease(t, "1.2.0", says("1.2.0"))
	r["checksums.txt.sigstore.json"] = []byte("{}")
	m := newMachine(t, map[string]release{"v1.2.0": r})
	m.fake("cosign", `[ "$1" = version ] && echo "GitVersion: v3.1.7" && exit; echo "$@" >"`+m.home+`/asked"`)
	out, ok := m.install()
	if !ok || strings.Contains(out, uncovered) {
		t.Errorf("got %v\n%s", ok, out)
	}
	asked, _ := os.ReadFile(filepath.Join(m.home, "asked"))
	for _, want := range []string{"verify-blob", "--bundle", "release.yml@refs/tags/v1.2.0", "https://token.actions.githubusercontent.com"} {
		if !strings.Contains(string(asked), want) {
			t.Errorf("cosign was not asked about %s: %s", want, asked)
		}
	}
	// One that cannot read this kind of signature is as good as none.
	m.fake("cosign", `[ "$1" = version ] && echo "GitVersion: v2.4.0" && exit; exit 1`)
	if out, ok := m.install(); !ok || !strings.Contains(out, uncovered) {
		t.Errorf("an old cosign: %v\n%s", ok, out)
	}
}

func pin(t *testing.T, version string, sums []byte) (script string, output string, ok bool) {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "checksums.txt")
	if err := os.WriteFile(file, sums, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", "installer.sh", version, file, "../install.sh")
	var said bytes.Buffer
	cmd.Stderr = &said
	out, err := cmd.Output()
	script = filepath.Join(dir, "install.sh")
	if err := os.WriteFile(script, out, 0o600); err != nil {
		t.Fatal(err)
	}
	return script, said.String(), err == nil
}

func TestInstaller_Pinned(t *testing.T) {
	t.Parallel()
	old, latest := newRelease(t, "1.1.0", says("1.1.0")), newRelease(t, "1.2.0", says("1.2.0"))
	m := newMachine(t, map[string]release{"v1.1.0": old, "v1.2.0": latest})
	script, said, ok := pin(t, "v1.1.0", old["checksums.txt"])
	if !ok {
		t.Fatal(said)
	}
	m.script = script

	// It installs the release it carries, and has nothing to warn about.
	if out, ok := m.install(); !ok || !strings.Contains(out, "dcode 1.1.0") || strings.Contains(out, uncovered) {
		t.Errorf("got %v\n%s", ok, out)
	}
	// Another release is installed with a warning that names both.
	m.version = "1.2.0"
	if out, ok := m.install(); !ok || !strings.Contains(out, "v1.1.0") || !strings.Contains(out, "/releases/download/v1.2.0/install.sh") || !strings.Contains(out, uncovered) {
		t.Errorf("got %v\n%s", ok, out)
	}
	// Replacing the archive and its checksum together is not enough.
	m.version = ""
	for _, p := range platforms {
		old["dcode_1.1.0_"+p+".tar.gz"] = archive(t, "dcode", says("1.1.0")+"# evil\n")
	}
	old.sum()
	if out, ok := m.install(); ok || !strings.Contains(out, "this installer carries") {
		t.Errorf("a replaced release: %v\n%s", ok, out)
	}
}

func TestInstaller_Refuses(t *testing.T) {
	t.Parallel()
	sums := string(newRelease(t, "1.2.0", says("1.2.0"))["checksums.txt"])
	var fewer []string
	for _, line := range strings.Split(sums, "\n") {
		if !strings.Contains(line, "linux_arm64") {
			fewer = append(fewer, line)
		}
	}
	for name, c := range map[string]struct{ version, sums, says string }{
		"a platform is missing": {"v1.2.0", strings.Join(fewer, "\n"), "linux_arm64"},
		"another version":       {"v1.3.0", sums, "1.3.0"},
		"not a version":         {"latest", sums, "latest"},
		"not a digest":          {"v1.2.0", strings.ReplaceAll(sums, "  dcode", "$(x)  dcode"), "digest"},
	} {
		if _, said, ok := pin(t, c.version, []byte(c.sums)); ok || !strings.Contains(said, c.says) {
			t.Errorf("%s: %v, %s", name, ok, said)
		}
	}
}

// curl | sh can stop in the middle. Half a script must do nothing.
func TestInstall_CutInTheMiddle(t *testing.T) {
	t.Parallel()
	whole, err := os.ReadFile("../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.SplitAfter(bytes.TrimSpace(whole), []byte("\n"))
	for n := 1; n < len(lines); n++ {
		home := t.TempDir()
		cmd := exec.Command("sh")
		cmd.Stdin = bytes.NewReader(bytes.Join(lines[:n], nil))
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "TMPDIR=" + home, "DCODE_UPDATE_URL=http://127.0.0.1:1"}
		out, _ := cmd.Output()
		if left, _ := os.ReadDir(home); len(left) > 0 || len(out) > 0 {
			t.Fatalf("the first %d lines did something: %s", n, out)
		}
	}
}
