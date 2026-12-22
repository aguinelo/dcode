package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func env(vars map[string]string) func(string) string {
	return func(name string) string { return vars[name] }
}

// with writes a config.toml and returns an environment that points to it.
func with(t *testing.T, content string, vars map[string]string) func(string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	all := map[string]string{"DCODE_CONFIG_DIR": dir}
	for k, v := range vars {
		all[k] = v
	}
	return env(all)
}

func TestLoadTakesTheStrongestLayer(t *testing.T) {
	const file = "# mine\n[model]\nname = \"claude-from-file\" # why\nbase_url = 'http://localhost:1'\n"
	for _, c := range []struct {
		name, key, want string
		source          Source
		getenv          func(string) string
	}{
		{"nothing set", ModelName, DefaultModel, SourceDefault, env(map[string]string{"DCODE_CONFIG_DIR": t.TempDir()})},
		{"file", ModelName, "claude-from-file", SourceUser, with(t, file, nil)},
		{"file, single quotes", ModelBaseURL, "http://localhost:1", SourceUser, with(t, file, nil)},
		{"file, language", UILang, "en", SourceUser, with(t, "[ui]\nlang = \"en\"\n", nil)},
		{"environment, language", UILang, "pt-BR", SourceEnv, with(t, "[ui]\nlang = \"en\"\n", map[string]string{"DCODE_LANG": "pt-BR"})},
		{"file, workspace", ModelAnthropicWorkspace, "wrkspc_1", SourceUser, with(t, "[model]\nanthropic_workspace = \"wrkspc_1\"\n", nil)},
		{"environment", ModelName, "claude-from-env", SourceEnv, with(t, file, map[string]string{"DCODE_MODEL": "claude-from-env"})},
		{"environment, address", ModelBaseURL, "http://localhost:2", SourceEnv, with(t, file, map[string]string{"DCODE_BASE_URL": "http://localhost:2"})},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, err := Load(c.getenv)
			if err != nil {
				t.Fatal(err)
			}
			v, ok := r.Get(c.key)
			if !ok || v.Value != c.want || v.Source != c.source || v.Origin == "" {
				t.Errorf("got %+v", v)
			}
			if got := r.String(c.key, "x"); got != c.want {
				t.Errorf("String gave %q", got)
			}
		})
	}
	if got := (Resolved{}).String("missing", "x"); got != "x" {
		t.Errorf("a missing key gave %q", got)
	}
}

func TestLoadRefusesTheFileItCannotTrust(t *testing.T) {
	for _, c := range []struct{ name, content, says string }{
		{"unknown key", "[model]\nnme = \"x\"", "model.nme"},
		{"unknown section", "[modle]\nname = \"x\"", "modle.name"},
		{"credential", "[model]\napi_key = \"sentinel\"", "DCODE_API_KEY"},
		{"credential in any section", "TOKEN = \"sentinel\"", "DCODE_API_KEY"},
		{"no value", "[model]\nname", "line 2"},
		{"empty value", "[model]\nname = \"\"", "line 2"},
		{"no quotes", "[model]\nname = claude", "line 2"},
		{"open quote", "[model]\nname = \"claude", "line 2"},
		{"text after", "[model]\nname = \"a\" \"b\"", "line 2"},
		{"bad section", "[model", "line 1"},
		{"twice", "[model]\nname = \"a\"\nname = \"b\"", "line 3"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := Load(with(t, c.content, nil))
			if err == nil || !strings.Contains(err.Error(), c.says) || !strings.Contains(err.Error(), "config.toml") {
				t.Errorf("got %v", err)
			}
			if err != nil && strings.Contains(err.Error(), "sentinel") {
				t.Errorf("the error shows the credential: %v", err)
			}
		})
	}
}

func TestLoadCannotReadTheFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "config.toml"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(env(map[string]string{"DCODE_CONFIG_DIR": dir})); err == nil {
		t.Error("a directory was read as a file")
	}
}

func TestParseEscapes(t *testing.T) {
	got, err := parse("[a]\nb = \"x \\\"y\\\" # z\"\nc = '\\n' # d\n\n")
	if want := map[string]string{"a.b": `x "y" # z`, "a.c": `\n`}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestCredential(t *testing.T) {
	if got, err := Credential(env(map[string]string{"DCODE_API_KEY": " key\n"})); err != nil || got != "key" {
		t.Errorf("got %q, %v", got, err)
	}
	for _, empty := range []string{"", "  "} {
		if _, err := Credential(env(map[string]string{"DCODE_API_KEY": empty})); err == nil || !strings.Contains(err.Error(), "DCODE_API_KEY") {
			t.Errorf("got %v", err)
		}
	}
	if _, err := Credential(env(map[string]string{"DCODE_API_KEY": "a\nb"})); err == nil || strings.Contains(err.Error(), "a\nb") {
		t.Errorf("got %v", err)
	}
}

func TestDir(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		system string
		vars   map[string]string
		want   string
	}{
		{"linux", map[string]string{"DCODE_CONFIG_DIR": "/c", "XDG_CONFIG_HOME": "/x"}, "/c"},
		{"linux", map[string]string{"XDG_CONFIG_HOME": "/x"}, "/x/dcode"},
		{"linux", nil, filepath.Join(home, ".config/dcode")},
		{"darwin", nil, filepath.Join(home, "Library/Application Support/dcode")},
	} {
		if got, err := dir(env(c.vars), c.system); err != nil || got != c.want {
			t.Errorf("%s %v: %q, %v", c.system, c.vars, got, err)
		}
	}
}
