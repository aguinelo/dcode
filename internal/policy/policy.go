// Package policy decides what a tool call may do before it runs. The sandbox
// is what holds a command; this says when a person has to be asked.
package policy

import (
	"path"
	"slices"
	"strings"
)

// Request is what a tool call would touch, as the tool declares it.
type Request struct {
	Tool    string
	Paths   []Access // already resolved
	Network bool     // it wants to leave this machine
	Command string   // as it would run, when there is one
}

// Access is one file a call would touch.
type Access struct {
	Path  string // absolute, with links resolved
	Write bool
	Rel   string // relative to the workspace; empty outside it
	Git   bool   // it belongs to git, by the name it was given or by where it is
}

// Inside reports whether Resolve found the file in the workspace.
func (a Access) Inside() bool { return a.Rel != "" }

// SandboxMode is what is possible, whatever anyone answers.
type SandboxMode string

const (
	ModeReadOnly       SandboxMode = "read-only"
	ModeWorkspaceWrite SandboxMode = "workspace-write"
	ModeFullAccess     SandboxMode = "full-access"
)

// ApprovalPolicy is what needs a person's yes.
type ApprovalPolicy string

const (
	PolicyUntrusted ApprovalPolicy = "untrusted"  // asks about all but reading in the workspace
	PolicyOnRequest ApprovalPolicy = "on-request" // asks when the boundary would be crossed
	PolicyNever     ApprovalPolicy = "never"      // never asks, and denies what it would ask
)

// Decision is what happens to a request.
type Decision string

const (
	DecisionAllow    Decision = "allow"
	DecisionEscalate Decision = "escalate" // a person has to say yes
	DecisionDeny     Decision = "deny"
)

// Boundary is what a request would cross.
type Boundary string

const (
	BoundaryNetwork Boundary = "network"
	BoundaryWrite   Boundary = "workspace_write"
	BoundaryRead    Boundary = "filesystem_read"
	BoundaryCommand Boundary = "command" // any command, where the session asks about each

	// These ask for attention and hold nothing back.
	BoundaryRuleWrite   Boundary = "rule:write"
	BoundaryRuleRead    Boundary = "rule:read"
	BoundaryRuleCommand Boundary = "rule:command"
)

// Verdict is a decision and, unless it allows, why.
type Verdict struct {
	Decision Decision
	Boundary Boundary
	Reason   string // English, for people and for the model
	Rule     string // the rule that asked, if it was one
}

// NetworkGrant says whether leaving the machine is already allowed. It is
// asked each time, because the answer can change during a session.
type NetworkGrant interface{ Granted() bool }

type GrantedNetwork struct{}

func (GrantedNetwork) Granted() bool { return true }

type WithheldNetwork struct{}

func (WithheldNetwork) Granted() bool { return false }

// NetworkGrantFunc is a grant that a function answers. Nil is a no.
type NetworkGrantFunc func() bool

func (f NetworkGrantFunc) Granted() bool { return f != nil && f() }

// Evaluate decides on a request. It is pure: Resolve did the looking.
func Evaluate(r Request, mode SandboxMode, pol ApprovalPolicy, rules Rules, net NetworkGrant, inWorkspace func(Access) bool) Verdict {
	if !slices.Contains([]SandboxMode{ModeReadOnly, ModeWorkspaceWrite, ModeFullAccess}, mode) {
		return Verdict{DecisionDeny, BoundaryCommand, "there is no sandbox mode " + string(mode), ""}
	}
	if !slices.Contains([]ApprovalPolicy{PolicyUntrusted, PolicyOnRequest, PolicyNever}, pol) {
		return Verdict{DecisionDeny, BoundaryCommand, "there is no approval policy " + string(pol), ""}
	}
	v := contained(r, mode, net, inWorkspace)
	if v.Decision == DecisionAllow {
		v = rules.look(r, inWorkspace)
	}
	if v.Decision == DecisionAllow && pol == PolicyUntrusted {
		v = distrust(r, inWorkspace)
	}
	if v.Decision == DecisionEscalate && pol == PolicyNever {
		v.Decision = DecisionDeny
		v.Reason += ", and this session has nobody to ask"
	}
	return v
}

// distrust asks about what changes the workspace. What a command does cannot be
// told from its text, so each one asks.
func distrust(r Request, inWorkspace func(Access) bool) Verdict {
	switch {
	case r.Command != "":
		return Verdict{DecisionEscalate, BoundaryCommand, "this session asks before each command", ""}
	case slices.ContainsFunc(r.Paths, func(a Access) bool { return a.Write && inWorkspace(a) }):
		return Verdict{DecisionEscalate, BoundaryWrite, "this session asks before each change", ""}
	}
	return Verdict{Decision: DecisionAllow}
}

// contained is the table of the modes. The widest crossing is the one named.
func contained(r Request, mode SandboxMode, net NetworkGrant, inWorkspace func(Access) bool) Verdict {
	if mode == ModeFullAccess {
		return Verdict{Decision: DecisionAllow}
	}
	var in, write, read bool
	for _, a := range r.Paths {
		inside := inWorkspace(a)
		in = in || a.Write && inside
		write = write || a.Write && !inside
		read = read || !a.Write && !inside
	}
	switch {
	case mode == ModeReadOnly && (in || write):
		return Verdict{DecisionDeny, BoundaryWrite, "this session only reads", ""}
	case mode == ModeReadOnly && r.Network:
		return Verdict{DecisionDeny, BoundaryNetwork, "this session only reads, with no network", ""}
	case write:
		return Verdict{DecisionEscalate, BoundaryWrite, "it would write outside the workspace", ""}
	case r.Network && (net == nil || !net.Granted()):
		return Verdict{DecisionEscalate, BoundaryNetwork, "it would use the network", ""}
	case read:
		return Verdict{DecisionEscalate, BoundaryRead, "it would read outside the workspace", ""}
	}
	return Verdict{Decision: DecisionAllow}
}

// inGit reports whether a path goes through the directory of a repository,
// which can be one inside another.
func inGit(rel string) bool { return goesThrough(rel, ".git") }

func goesThrough(rel, dir string) bool {
	return slices.ContainsFunc(strings.Split(rel, "/"), func(part string) bool { return strings.EqualFold(part, dir) })
}

// matches reports whether a file is one of a pattern: dir/** is all under a
// directory of that name, and anything else is the name of a file, wherever it
// is. Case does not count, as it does not on a Mac's disk.
func matches(pattern, rel string) bool {
	pattern = strings.TrimSpace(pattern)
	if dir, ok := strings.CutSuffix(pattern, "/**"); ok {
		return goesThrough(rel, dir)
	}
	ok, err := path.Match(strings.ToLower(pattern), strings.ToLower(path.Base(rel)))
	return ok && err == nil
}
