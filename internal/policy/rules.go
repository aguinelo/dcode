package policy

import "regexp"

// Rules name what a person wants to see before it happens, though the sandbox
// would let it. They are attention and not a boundary: the same command can
// always be written in another way.
type Rules struct {
	ConfirmWrite   []string
	ConfirmRead    []string // reading sends the content to the model's provider
	ConfirmCommand []CommandRule
}

// CommandRule finds a kind of command.
type CommandRule struct {
	Name    string // what the person reads
	Pattern *regexp.Regexp
}

// DefaultRules names what differs in kind from a file of code or from the
// everyday work of a repository.
func DefaultRules() Rules {
	return Rules{
		// Git runs hooks later, outside the sandbox. A lock file says which code
		// of others runs.
		ConfirmWrite:   []string{".git/**", ".dcode/**", ".env*", "*.lock", "bun.lockb", "go.sum", "package-lock.json", "pnpm-lock.yaml"},
		ConfirmRead:    []string{".env*", "*.pem", "id_rsa", "id_ed25519", "id_ecdsa", "*_rsa", ".npmrc", ".pypirc", ".netrc", "credentials*"},
		ConfirmCommand: commands,
	}
}

func command(name, pattern string) CommandRule {
	// At the start of a command, after any variables it is given. In the
	// pattern, ~ is what can be inside one command.
	const start = `(?:^|[;&|(\n]|\bxargs |\bsudo )\s*(?:\w+=\S*\s+)*`
	return CommandRule{name, regexp.MustCompile(start + regexp.MustCompile(`~`).ReplaceAllLiteralString(pattern, `[^;&|\n]*`))}
}

var commands = []CommandRule{
	// What a repository cannot bring back.
	command("rm -rf", `rm\s(?:~\s)?(?:-\w*[rR]\w*f|-\w*f\w*[rR]|-[rR]\s~-\w*f|-f\s~-\w*[rR]|--recursive)`),
	command("sudo", `sudo\s`),
	command("git push --force", `git\s~\bpush\s(?:~\s)?(?:--force|-\w*f\b|\+)`),
	command("git reset --hard", `git\s~\breset\s~--hard`),
	command("git clean -f", `git\s~\bclean\s(?:~\s)?(?:-\w*f|--force)`),
	command("git branch -D", `git\s~\bbranch\s(?:~\s)?-\w*D`),
	command("mkfs", `mkfs`),
	command("dd to a device", `dd\s~of=/dev/`),
	command("chmod -R 777", `chmod\s~-R\s+0?777`),
	command("shutdown", `(?:shutdown|reboot|halt)\b`),
	// What the world cannot give back.
	command("publish", `(?:(?:npm|pnpm|yarn|cargo)\s+publish\b|gem\s+push\b|twine\s+upload\b|gh\s+release\s+create\b|docker\s+(?:image\s+)?push\b)`),
	command("run what was downloaded", `(?:curl|wget)\s~\|\s*(?:sudo\s+)?(?:ba|z|da)?sh\b`),
	// What happens on another machine, where no sandbox goes along.
	command("another machine", `(?:ssh\s|scp\s|rsync\s~\s[\w.@-]+:|kubectl\s~\b(?:exec|cp|port-forward)\b|ansible(?:-\w+)?\s|aws\s~\bssm\b|docker\s(?:~\s)?(?:-H|--host)\b)`),
	{"another machine", regexp.MustCompile(`\bDOCKER_HOST=`)},
}

// look returns the first rule that a request meets, writing before reading.
func (rules Rules) look(r Request, inWorkspace func(Access) bool) Verdict {
	for _, write := range []bool{true, false} {
		boundary, patterns := BoundaryRuleRead, rules.ConfirmRead
		if write {
			boundary, patterns = BoundaryRuleWrite, rules.ConfirmWrite
		}
		for _, a := range r.Paths {
			if a.Write != write || !inWorkspace(a) || r.Tool == "remember" {
				continue
			}
			for _, p := range patterns {
				if matches(p, a.Rel) || p == ".git/**" && a.Git {
					return Verdict{DecisionEscalate, boundary, "a rule asks about files like " + p, p}
				}
			}
		}
	}
	for _, c := range rules.ConfirmCommand {
		if r.Command != "" && c.Pattern.MatchString(r.Command) {
			return Verdict{DecisionEscalate, BoundaryRuleCommand, "a rule asks about commands like " + c.Name, c.Name}
		}
	}
	return Verdict{Decision: DecisionAllow}
}
