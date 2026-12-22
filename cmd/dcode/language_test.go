package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLanguage(t *testing.T) {
	for _, c := range []struct {
		name, file string
		vars       map[string]string
		want, says string
	}{
		{"nothing said", "", nil, "pt-BR", ""},
		{"the machine", "", map[string]string{"LANG": "en_US.UTF-8"}, "en", ""},
		{"the file over the machine", "[ui]\nlang = \"pt-BR\"", map[string]string{"LANG": "en_US.UTF-8", "LC_ALL": "en_US.UTF-8"}, "pt-BR", ""},
		{"the variable over the file", "[ui]\nlang = \"pt-BR\"", map[string]string{"DCODE_LANG": "en"}, "en", ""},
		{"a variable with no such language", "", map[string]string{"DCODE_LANG": "de", "LANG": "en"}, "pt-BR", ""},
		{"a file with no such language", "[ui]\nlang = \"klingon\"", nil, "", "klingon"},
		{"a file that cannot be read", "[ui", nil, "", "line 1"},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(c.file), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := language(func(name string) string {
			if name == "DCODE_CONFIG_DIR" {
				return dir
			}
			return c.vars[name]
		})
		if got != c.want || (err != nil) != (c.says != "") || err != nil && (!strings.Contains(err.Error(), c.says) || !strings.Contains(err.Error(), "config.toml")) {
			t.Errorf("%s: %q, %v", c.name, got, err)
		}
	}
}
