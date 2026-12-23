package policy

import "slices"

// Pair is what is possible and when a person is asked. The two change
// together: one without the other would be a limit that nobody chose.
type Pair struct {
	Sandbox  SandboxMode
	Approval ApprovalPolicy
}

// modes are the names a person uses, from the least freedom to the most.
var modes = []struct {
	name string
	pair Pair
}{
	{"plan", Pair{ModeReadOnly, PolicyNever}},
	{"assist", Pair{ModeWorkspaceWrite, PolicyOnRequest}},
	{"auto", Pair{ModeFullAccess, PolicyOnRequest}},
}

// Modes returns the names there are, from the least freedom to the most.
func Modes() []string {
	var names []string
	for _, m := range modes {
		names = append(names, m.name)
	}
	return names
}

// Named returns what a name stands for.
func Named(name string) (Pair, bool) {
	for _, m := range modes {
		if m.name == name {
			return m.pair, true
		}
	}
	return Pair{}, false
}

// Name returns the name of a pair, or nothing if it is none of the modes: the
// nearest name would promise what does not hold.
func (p Pair) Name() string {
	for _, m := range modes {
		if m.pair == p {
			return m.name
		}
	}
	return ""
}

// Valid reports whether there are such a mode and such a policy.
func (p Pair) Valid() bool {
	return slices.Contains([]SandboxMode{ModeReadOnly, ModeWorkspaceWrite, ModeFullAccess}, p.Sandbox) &&
		slices.Contains([]ApprovalPolicy{PolicyUntrusted, PolicyOnRequest, PolicyNever}, p.Approval)
}
