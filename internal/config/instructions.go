package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/aguinelo/dcode/internal/behavior"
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
		text, err := readInstructions(files, name)
		if err != nil {
			return nil, unusable(filepath.Join(folder, name), err)
		}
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

func readInstructions(files fs.FS, name string) (string, error) {
	info, err := fs.Stat(files, name)
	if err != nil {
		if link, lerr := fs.Lstat(files, name); lerr == nil && link.Mode()&fs.ModeSymlink != 0 {
			return "", errors.New("it is a link to a file that is missing or outside the project")
		}
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	if !info.Mode().IsRegular() { // opening a pipe would wait forever
		return "", errors.New("it is not a file")
	}
	if info.Size() > maxInstructionBytes {
		return "", fmt.Errorf("it has %d bytes, and the limit is %d", info.Size(), maxInstructionBytes)
	}
	data, err := fs.ReadFile(files, name)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(data) {
		return "", errors.New("it is not UTF-8 text")
	}
	return strings.TrimSpace(string(data)), nil
}

func unusable(path string, err error) error {
	return fmt.Errorf("read the instructions in %s: %w. Repair it, or set %s=false to go on without any instructions, and start dcode again",
		path, err, variables[BehaviorInstructions])
}
