// Package gitroot locates the root of a Git working tree without invoking the
// git binary. Both normal repositories (.git directory) and linked worktrees
// or submodules (.git file) are supported.
package gitroot

import (
	"os"
	"path/filepath"
)

// Find walks up from start, which may be a file or directory, until it finds
// a .git entry. It returns the absolute path of the repository root and true
// when found.
func Find(start string) (string, bool, error) {
	abs, err := filepath.Abs(start)
	if err != nil {
		return "", false, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", false, err
	}
	dir := abs
	if !info.IsDir() {
		dir = filepath.Dir(abs)
	}
	for {
		candidate := filepath.Join(dir, ".git")
		if _, err := os.Lstat(candidate); err == nil {
			return dir, true, nil
		} else if !os.IsNotExist(err) {
			return "", false, err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false, nil
		}
		dir = parent
	}
}

// Info describes the discovered repository.
type Info struct {
	Root string
	// File is the path of the .git marker (directory or file).
	File string
}

// Discover is like Find but returns additional information about the marker.
func Discover(start string) (Info, bool, error) {
	root, ok, err := Find(start)
	if err != nil || !ok {
		return Info{}, ok, err
	}
	return Info{Root: root, File: filepath.Join(root, ".git")}, true, nil
}
