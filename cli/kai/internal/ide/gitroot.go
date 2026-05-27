package ide

import (
	"os"
	"path/filepath"
)

// gitRoot walks up from cwd until it finds a directory containing a `.git`
// entry (file or directory — `.git` can be a file in worktrees). Returns
// ErrNoProject when no such ancestor exists or cwd cannot be determined.
//
// We intentionally do not shell out to `git rev-parse` here: this runs once
// per kai install and we want it cheap, dependency-free, and consistent across
// platforms (including the Windows path-separator case).
func gitRoot() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", ErrNoProject
	}
	dir := cwd
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", ErrNoProject
		}
		dir = parent
	}
}
