package config

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/aguinelo/dcode/internal/behavior"
	"github.com/aguinelo/dcode/internal/textfile"
)

// instructionFiles are the names that are read, the weakest first.
var instructionFiles = []string{"CLAUDE.md", "AGENTS.md", "DCODE.md"}

// maxInstructionBytes bounds a file, which is sent in every model call.
const maxInstructionBytes = 64 << 10

// Instructions reads what the person and the project wrote for the agent, the
// weakest first. A missing file is fine; one that is there and cannot be used
// is an error, because going on would ignore a rule without saying so.
func Instructions(getenv func(string) string, workspace string) ([]behavior.Instruction, error) {
	folder, err := dir(getenv, runtime.GOOS)
	if err != nil {
		return nil, err
	}
	// The person's own files can be links to anywhere, as dotfiles often are.
	user, err := instructionsIn(folder, os.DirFS(folder), behavior.SourceUser)
	if err != nil {
		return nil, err
	}
	// Those of a project cannot: whoever wrote the repository would choose
	// which file of this machine goes to the model. A Root refuses such a link.
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return nil, unusable(workspace, err)
	}
	defer root.Close()
	project, err := instructionsIn(workspace, root.FS(), behavior.SourceProject)
	return append(user, project...), err
}

func instructionsIn(folder string, files fs.FS, source behavior.InstructionSource) ([]behavior.Instruction, error) {
	var found []behavior.Instruction
	for _, name := range instructionFiles {
		text, err := textfile.Read(files, name, maxInstructionBytes)
		if err != nil {
			return nil, unusable(filepath.Join(folder, name), err)
		}
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		// Often one file is a link to another. The stronger name stays.
		if last := len(found) - 1; last >= 0 && found[last].Text == text {
			found = found[:last]
		}
		found = append(found, behavior.Instruction{Source: source, File: name, Text: text})
	}
	return found, nil
}

func unusable(path string, err error) error {
	return fmt.Errorf("read the instructions in %s: %w. Repair it, or set %s=false to go on without any instructions, and start dcode again",
		path, err, variables[BehaviorInstructions])
}
