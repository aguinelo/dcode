// Package config finds what the user chose, and where they said it.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// The keys v0 has.
const (
	ModelName    = "model.name"
	ModelBaseURL = "model.base_url"

	UILang = "ui.lang"

	// BehaviorInstructions turns off the reading of instruction files.
	BehaviorInstructions = "behavior.instructions_enabled"

	DoneEnabled   = "done.enabled"   // check the project before a turn that changed files ends
	VerifyCommand = "verify.command" // what checks it

	MemoryEnabled    = "memory.enabled"
	MemoryMaxEntries = "memory.max_entries" // how many notes the prompt shows

	SandboxMode    = "sandbox.mode"            // what is possible in a new conversation
	ApprovalPolicy = "sandbox.approval_policy" // when a person is asked
	SandboxBackend = "sandbox.backend"         // what holds the commands

	// ModelAnthropicWorkspace is for a key that belongs to no workspace.
	ModelAnthropicWorkspace = "model.anthropic_workspace"
)

// DefaultModel answers when nobody chose another.
const DefaultModel = "claude-opus-5-6"

// variables are the keys that an environment variable can set.
var variables = map[string]string{
	ModelName:               "DCODE_MODEL",
	ModelBaseURL:            "DCODE_BASE_URL",
	ModelAnthropicWorkspace: "DCODE_ANTHROPIC_WORKSPACE",
	UILang:                  "DCODE_LANG",
	BehaviorInstructions:    "DCODE_BEHAVIOR_INSTRUCTIONS_ENABLED",
	DoneEnabled:             "DCODE_DONE_ENABLED",
	VerifyCommand:           "DCODE_VERIFY_COMMAND",
	SandboxMode:             "DCODE_SANDBOX_MODE",
	ApprovalPolicy:          "DCODE_APPROVAL_POLICY",
	SandboxBackend:          "DCODE_SANDBOX_BACKEND",
	MemoryEnabled:           "DCODE_MEMORY_ENABLED",
	MemoryMaxEntries:        "DCODE_MEMORY_MAX_ENTRIES",
}

const credentialVariable = "DCODE_API_KEY"

// Source is where a value came from.
type Source string

const (
	SourceEnv     Source = "env"
	SourceUser    Source = "user"
	SourceDefault Source = "default"
)

// Value is a choice and who made it.
type Value struct {
	Key    string
	Value  string
	Source Source
	Origin string // the file, the variable or "built-in"
}

// Layer is all that one place says.
type Layer struct {
	Source Source
	Origin func(key string) string
	Values map[string]string
}

// Resolved holds the value that won for each key.
type Resolved struct{ values map[string]Value }

// Get returns the value of a key.
func (r Resolved) Get(key string) (Value, bool) {
	v, ok := r.values[key]
	return v, ok
}

// String returns the text of a key, or def if it has none.
func (r Resolved) String(key, def string) string {
	if v, ok := r.values[key]; ok {
		return v.Value
	}
	return def
}

// Bool returns a switch, or def if nobody set it.
func (r Resolved) Bool(key string, def bool) (bool, error) {
	v, ok := r.values[key]
	if !ok {
		return def, nil
	}
	on, err := strconv.ParseBool(v.Value)
	if err != nil {
		return def, fmt.Errorf("%s is %q, and it has to be true or false (set in %s)", key, v.Value, v.Origin)
	}
	return on, nil
}

// Count returns a number that is at least one, or def if nobody set it.
func (r Resolved) Count(key string, def int) (int, error) {
	v, ok := r.values[key]
	if !ok {
		return def, nil
	}
	n, err := strconv.Atoi(v.Value)
	if err != nil || n < 1 {
		return def, fmt.Errorf("%s is %q, and it has to be a whole number from 1 up (set in %s)", key, v.Value, v.Origin)
	}
	return n, nil
}

// Resolve merges layers, the weakest first. It is pure.
func Resolve(layers []Layer) Resolved {
	r := Resolved{map[string]Value{}}
	for _, l := range layers {
		for key, value := range l.Values {
			r.values[key] = Value{key, value, l.Source, l.Origin(key)}
		}
	}
	return r
}

// Load reads the user's file and the environment. A file inside a workspace is
// not read: whoever wrote the repository would choose where the credential
// goes.
func Load(getenv func(string) string) (Resolved, error) {
	folder, err := dir(getenv, runtime.GOOS)
	if err != nil {
		return Resolved{}, err
	}
	path := filepath.Join(folder, "config.toml")
	user, err := readFile(path)
	if err != nil {
		return Resolved{}, fmt.Errorf("read %s: %w", path, err)
	}
	env := map[string]string{}
	for key, name := range variables {
		if v := getenv(name); v != "" {
			env[key] = v
		}
	}
	return Resolve([]Layer{
		{SourceDefault, func(string) string { return "built-in" }, map[string]string{ModelName: DefaultModel}},
		{SourceUser, func(string) string { return path }, user},
		{SourceEnv, func(key string) string { return variables[key] }, env},
	}), nil
}

// Credential returns the provider's key. It comes only from the environment,
// so it is never in a file that gets copied, shown or committed.
func Credential(getenv func(string) string) (string, error) {
	key := strings.TrimSpace(getenv(credentialVariable))
	if key == "" {
		return "", errors.New("there is no key to reach the model with. Create one at https://platform.claude.com and set it in " + credentialVariable)
	}
	if strings.ContainsFunc(key, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return "", errors.New(credentialVariable + " is not a key: it has spaces or line breaks inside")
	}
	return key, nil
}

func dir(getenv func(string) string, system string) (string, error) {
	if d := getenv("DCODE_CONFIG_DIR"); d != "" {
		return d, nil
	}
	if d := getenv("XDG_CONFIG_HOME"); d != "" {
		return filepath.Join(d, "dcode"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find the configuration directory (set DCODE_CONFIG_DIR to choose one): %w", err)
	}
	if system == "darwin" {
		return filepath.Join(home, "Library", "Application Support", "dcode"), nil
	}
	return filepath.Join(home, ".config", "dcode"), nil
}

var secret = regexp.MustCompile(`(?i)(api[_-]?key|token|secret|password|credential)`)

func readFile(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	values, err := parse(string(data))
	if err != nil {
		return nil, err
	}
	for key := range values {
		if secret.MatchString(key) {
			return nil, fmt.Errorf("%s looks like a credential, and a credential does not belong in this file: remove it and set %s", key, credentialVariable)
		}
	}
	for key := range values {
		if _, known := variables[key]; !known {
			return nil, fmt.Errorf("there is no setting %s; there are %s", key, strings.Join(slices.Sorted(maps.Keys(variables)), ", "))
		}
	}
	return values, nil
}

var (
	section    = regexp.MustCompile(`^\[([A-Za-z0-9_-]+)\]\s*(?:#.*)?$`)
	assignment = regexp.MustCompile(`^([A-Za-z0-9_-]+)\s*=\s*(?:"((?:[^"\\]|\\["\\])*)"|'([^']*)'|(true|false|[0-9]+))\s*(?:#.*)?$`)
)

// parse reads the part of TOML the settings need: sections, and keys with text
// in quotes, true, false or a number. Anything else is an error, never skipped, and the error does not
// repeat the line: it can hold a secret.
func parse(text string) (map[string]string, error) {
	values, prefix := map[string]string{}, ""
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		if m := section.FindStringSubmatch(line); m != nil {
			prefix = m[1] + "."
			continue
		}
		m := assignment.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("line %d is neither a [section] nor a key = \"value\"", i+1)
		}
		key, value := prefix+m[1], strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(m[2])+m[3]+m[4]
		if value == "" {
			return nil, fmt.Errorf("line %d: %s has no value", i+1, key)
		}
		if _, twice := values[key]; twice {
			return nil, fmt.Errorf("line %d: %s is already set above", i+1, key)
		}
		values[key] = value
	}
	return values, nil
}
