package ide

import "os"

// lstat is split out so tests can stub it. It also documents that we don't
// follow symlinks here — adapter Detect() should not be tricked into treating
// an empty symlink as a real install.
func lstat(path string) (os.FileInfo, error) { return os.Lstat(path) }
