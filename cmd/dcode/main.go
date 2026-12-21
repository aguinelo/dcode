// Command dcode is an agentic coding harness.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/aguinelo/dcode/internal/version"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes the command line and returns the process exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "--version" {
		args = args[1:]
	}
	if len(args) > 0 {
		fmt.Fprintf(stderr, "dcode: unknown argument %q\nusage: dcode [--version]\n", args[0])
		return 2
	}

	fmt.Fprintf(stdout, "dcode %s\n", version.Version)
	return 0
}
