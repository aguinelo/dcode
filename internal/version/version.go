// Package version holds the build identity of the dcode binary.
package version

import "fmt"

// Version is set at link time by the Makefile. The default marks a binary that
// was built without it, such as one from a plain "go build".
var Version = "0.0.0-dev"

// Commit and Date are set only by scripts/dist.sh, for a release.
var Commit, Date string

// Full says which build this is, and when it is not a release.
func Full() string { return describe(Version, Commit, Date) }

func describe(version, commit, date string) string {
	if commit == "" {
		return version + " (local build)"
	}
	return fmt.Sprintf("%s (%s, %s)", version, commit, date)
}
