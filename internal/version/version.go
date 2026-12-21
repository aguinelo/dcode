// Package version holds the build identity of the dcode binary.
package version

// Version is set at link time by the Makefile. The default marks a binary that
// was built without it, such as one from a plain "go build".
var Version = "0.0.0-dev"
