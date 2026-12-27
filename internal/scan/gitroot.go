package scan

import (
	"os"
	"path/filepath"
)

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

type Info struct {
	Root string

	File string
}

func Discover(start string) (Info, bool, error) {
	root, ok, err := Find(start)
	if err != nil || !ok {
		return Info{}, ok, err
	}
	return Info{Root: root, File: filepath.Join(root, ".git")}, true, nil
}
