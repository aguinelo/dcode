// Package textfile reads the text files that people keep for dcode.
package textfile

import (
	"errors"
	"fmt"
	"io/fs"
	"unicode/utf8"
)

// Read returns the text of a file of at most limit bytes, or "" if there is no
// such file. One that is there and cannot be used is an error. For a project,
// files has to be of an os.Root, which refuses a link that leads out of it.
func Read(files fs.FS, name string, limit int64) (string, error) {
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
	if info.Size() > limit {
		return "", fmt.Errorf("it has %d bytes, and the limit is %d", info.Size(), limit)
	}
	data, err := fs.ReadFile(files, name)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(data) {
		return "", errors.New("it is not UTF-8 text")
	}
	return string(data), nil
}
