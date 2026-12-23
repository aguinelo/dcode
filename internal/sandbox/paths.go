package sandbox

import (
	"os"
	"path/filepath"
	"strings"
)

// Defaults returns what a session on this machine opens and closes, from its
// environment. A variable that is not set opens nothing but the usual place.
func Defaults(getenv func(string) string, home string) Config {
	under := func(parts ...string) string { return filepath.Join(append([]string{home}, parts...)...) }
	or := func(name string, usual string) string {
		if v := getenv(name); v != "" {
			return v
		}
		return usual
	}
	gopath := filepath.SplitList(or("GOPATH", under("go")))
	cargo := or("CARGO_HOME", under(".cargo"))
	scratch := []string{
		"/tmp", "/var/tmp", or("TMPDIR", "/tmp"), os.TempDir(),
		or("GOCACHE", under("Library", "Caches", "go-build")),
		or("GOMODCACHE", filepath.Join(append(gopath, "")[0], "pkg", "mod")),
		filepath.Join(cargo, "registry"), filepath.Join(cargo, "git"), // not its bin, which is in the PATH
		or("npm_config_cache", under(".npm")),
		or("XDG_CACHE_HOME", under(".cache")),
		under("Library", "Caches", "pip"), under("Library", "Caches", "Yarn"),
		under(".gradle", "caches"), under(".m2", "repository"),
	}
	c := Config{Keys: []string{under(".ssh")}}
	for _, path := range scratch {
		if narrow(path, home) {
			c.Scratch = append(c.Scratch, path)
		}
	}
	for _, name := range []string{
		".aws", ".gnupg", ".kube", ".config/gcloud", ".azure",
		".netrc", ".git-credentials", ".config/git/credentials", ".npmrc", ".pypirc", ".docker/config.json",
	} {
		c.Unreadable = append(c.Unreadable, under(name))
	}
	return c
}

// narrow reports whether a path can be opened to writing: never all of a
// person's home, nor what holds it.
func narrow(path, home string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	rel, err := filepath.Rel(path, home)
	return err != nil || rel == ".." || strings.HasPrefix(rel, "../")
}
