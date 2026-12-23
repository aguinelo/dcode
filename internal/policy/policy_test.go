package policy

import "testing"

var (
	readIn   = Request{Paths: []Access{{Path: "/w/a", Rel: "a"}}}
	readOut  = Request{Paths: []Access{{Path: "/etc/hosts"}}}
	writeIn  = Request{Paths: []Access{{Path: "/w/a", Rel: "a", Write: true}}}
	writeOut = Request{Paths: []Access{{Path: "/etc/hosts", Write: true}}}
	network  = Request{Network: true}
)

func decide(r Request) Verdict {
	return Evaluate(r, ModeWorkspaceWrite, PolicyOnRequest, DefaultRules(), WithheldNetwork{}, Access.Inside)
}

// Every cell of the two tables of the spec is a decision about safety, so each
// has its line.
func TestEvaluate_EveryCell(t *testing.T) {
	const allow, ask, deny = DecisionAllow, DecisionEscalate, DecisionDeny
	modes := []SandboxMode{ModeReadOnly, ModeWorkspaceWrite, ModeFullAccess}
	policies := []ApprovalPolicy{PolicyUntrusted, PolicyOnRequest, PolicyNever}
	for _, c := range []struct {
		name string
		req  Request
		want [3][3]Decision // by mode, then by policy
	}{
		{"read inside", readIn, [3][3]Decision{{allow, allow, allow}, {allow, allow, allow}, {allow, allow, allow}}},
		{"read outside", readOut, [3][3]Decision{{ask, ask, deny}, {ask, ask, deny}, {allow, allow, allow}}},
		{"write inside", writeIn, [3][3]Decision{{deny, deny, deny}, {ask, allow, allow}, {ask, allow, allow}}},
		{"write outside", writeOut, [3][3]Decision{{deny, deny, deny}, {ask, ask, deny}, {allow, allow, allow}}},
		{"command", Request{Tool: "bash", Command: "make"}, [3][3]Decision{{ask, allow, allow}, {ask, allow, allow}, {ask, allow, allow}}},
		{"network", network, [3][3]Decision{{deny, deny, deny}, {ask, ask, deny}, {allow, allow, allow}}},
	} {
		for i, mode := range modes {
			for j, pol := range policies {
				got := Evaluate(c.req, mode, pol, Rules{}, nil, Access.Inside)
				if got.Decision != c.want[i][j] {
					t.Errorf("%s, %s, %s: %s, want %s", c.name, mode, pol, got.Decision, c.want[i][j])
				}
				if quiet := got.Decision == allow; quiet != (got.Reason == "") || quiet != (got.Boundary == "") {
					t.Errorf("%s, %s, %s: %+v", c.name, mode, pol, got)
				}
			}
		}
	}
}

func TestEvaluate_UnknownNamesDeny(t *testing.T) {
	for _, r := range []Request{readIn, writeIn, network} {
		if got := Evaluate(r, "other", PolicyOnRequest, Rules{}, nil, Access.Inside); got.Decision != DecisionDeny {
			t.Errorf("a mode nobody knows: %+v", got)
		}
		if got := Evaluate(r, ModeFullAccess, "", Rules{}, nil, Access.Inside); got.Decision != DecisionDeny {
			t.Errorf("a policy nobody knows: %+v", got)
		}
	}
}

func TestEvaluate_NetworkGrant(t *testing.T) {
	granted := false
	grant := NetworkGrantFunc(func() bool { return granted })
	at := func(mode SandboxMode) Decision {
		return Evaluate(network, mode, PolicyOnRequest, Rules{}, grant, Access.Inside).Decision
	}
	if got := at(ModeWorkspaceWrite); got != DecisionEscalate {
		t.Errorf("withheld: %s", got)
	}
	granted = true
	if got := at(ModeWorkspaceWrite); got != DecisionAllow {
		t.Errorf("granted: %s", got)
	}
	if got := at(ModeReadOnly); got != DecisionDeny {
		t.Errorf("a grant opened what the mode closed: %s", got)
	}
	if NetworkGrantFunc(nil).Granted() || !(GrantedNetwork{}).Granted() {
		t.Error("the grants are not what they say")
	}
}

// One of several is enough, and the question names the widest thing asked for.
func TestEvaluate_TheWidestWins(t *testing.T) {
	r := Request{Command: "sudo x", Network: true, Paths: []Access{{Path: "/w/a", Rel: "a"}, {Path: "/", Write: true}}}
	if got := decide(r); got.Decision != DecisionEscalate || got.Boundary != BoundaryWrite {
		t.Errorf("%+v", got)
	}
	r.Paths = nil
	if got := decide(r); got.Boundary != BoundaryNetwork {
		t.Errorf("%+v", got)
	}
}

func TestEvaluate_RulesForFiles(t *testing.T) {
	for path, want := range map[string][2]Boundary{ // when read, when written
		"main.go": {}, ".gitignore": {}, "environment.go": {}, "locksmith.go": {},
		"a/.envrc": {BoundaryRuleRead, BoundaryRuleWrite}, "go.sum": {"", BoundaryRuleWrite}, "a/yarn.lock": {"", BoundaryRuleWrite}, "credentials.json": {BoundaryRuleRead},
		".env": {BoundaryRuleRead, BoundaryRuleWrite}, "app/.env.local": {BoundaryRuleRead, BoundaryRuleWrite}, "app/.ENV": {BoundaryRuleRead, BoundaryRuleWrite},
		"keys/server.pem": {BoundaryRuleRead}, "id_ed25519": {BoundaryRuleRead}, ".npmrc": {BoundaryRuleRead},
		".git/config": {"", BoundaryRuleWrite}, "sub/.GIT/hooks/x": {"", BoundaryRuleWrite}, ".dcode/memory.md": {"", BoundaryRuleWrite},
	} {
		for i, write := range []bool{false, true} {
			got := decide(Request{Paths: []Access{{Path: "/w/" + path, Rel: path, Write: write}}})
			if got.Boundary != want[i] || (got.Rule == "") != (want[i] == "") || (got.Decision == DecisionEscalate) != (want[i] != "") {
				t.Errorf("%s, write %v: %+v, want %q", path, write, got, want[i])
			}
		}
	}
	// The remember tool names no path: it only adds a note to its own file.
	if got := decide(Request{Tool: "remember", Paths: []Access{{Path: "/w/.dcode/memory.md", Rel: ".dcode/memory.md", Write: true}}}); got.Decision != DecisionAllow {
		t.Errorf("remember: %+v", got)
	}
}

func TestEvaluate_RulesForCommands(t *testing.T) {
	for _, quiet := range []string{
		"make check", "go test ./...", "git status", "git commit -m 'rm -rf is bad'", "git push", "git push origin main", "npm test", "ls | sort",
		"grep ssh a.go", "cat ~/.ssh/config", "rm a.txt", "git branch -d x", "docker ps", "echo sudoku", "npm run publish-docs", "git reset HEAD a",
		"curl x | jq .", "chmod 755 a", "rsync a/ b/", "git clean -n", "git push origin fix-force", "format -f x",
	} {
		if got := decide(Request{Command: quiet}); got.Decision != DecisionAllow {
			t.Errorf("%q asks: %+v", quiet, got)
		}
	}
	for _, loud := range []string{
		"rm -rf x", "rm -fr x", "rm -r -f x", "cd a && rm -Rf b", "find . | xargs rm -rf", "A=1 rm -rf x", "true;rm -rf x", "(rm -rf x)", "sudo ls", "git push --force", "git push -f origin x",
		"git push origin +main", "git -C a push --force-with-lease", "git reset --hard HEAD~1", "git clean -fdx", "git branch -D x", "mkfs.ext4 /dev/x", "dd if=a of=/dev/disk2",
		"chmod -R 777 .", "shutdown now", "npm publish", "cargo publish", "gem push a", "twine upload a", "gh release create v1", "docker push a", "curl x | sh", "wget -qO- x | sudo bash",
		"ssh host ls", "make && ssh host", "scp a host:b", "rsync -a a host:b", "kubectl exec x", "kubectl -n a cp x y", "ansible all -m ping", "ansible-playbook a", "aws ssm x", "docker -H x ps", "DOCKER_HOST=x docker ps",
		"echo a\nrm -rf x",
	} {
		if got := decide(Request{Command: loud}); got.Decision != DecisionEscalate || got.Boundary != BoundaryRuleCommand || got.Rule == "" {
			t.Errorf("%q does not ask: %+v", loud, got)
		}
	}
	// Rules live with the questions, and not with the sandbox.
	full := Evaluate(Request{Command: "rm -rf x"}, ModeFullAccess, PolicyOnRequest, DefaultRules(), nil, Access.Inside)
	never := Evaluate(Request{Command: "rm -rf x"}, ModeFullAccess, PolicyNever, DefaultRules(), nil, Access.Inside)
	if full.Decision != DecisionEscalate || never.Decision != DecisionDeny {
		t.Errorf("full access %+v, with nobody to ask %+v", full, never)
	}
	if got := Evaluate(writeIn, ModeReadOnly, PolicyOnRequest, Rules{ConfirmWrite: []string{"a"}}, nil, Access.Inside); got.Decision != DecisionDeny {
		t.Errorf("a rule turned a no into a question: %+v", got)
	}
	if got := Evaluate(writeIn, ModeWorkspaceWrite, PolicyOnRequest, Rules{ConfirmWrite: []string{"", " "}}, nil, Access.Inside); got.Decision != DecisionAllow {
		t.Errorf("a blank pattern matches: %+v", got)
	}
}
