package cli

import (
	"errors"
	"os"
	"path/filepath"
	"slices"

	"github.com/spf13/cobra"

	"github.com/adamsaul314/pluck/internal/lockfile"
)

func newRemoveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "remove <package>",
		Short: "Remove an installed package's files and its lockfile entry",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return remove(args[0])
		},
	}
}

func remove(name string) error {
	lock, err := readLock()
	if err != nil {
		return err
	}
	pkg, ok := lock.Packages[name]
	if !ok {
		return userErrorf("%s is not installed; `pluck list` shows what is", name)
	}
	paths := make([]string, 0, len(pkg.Files))
	for path := range pkg.Files {
		paths = append(paths, filepath.FromSlash(path))
	}
	slices.Sort(paths)
	for _, path := range paths {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	for _, path := range paths {
		pruneEmptyDirs(filepath.Dir(path))
	}
	delete(lock.Packages, name)
	return lockfile.Write(lockfile.FileName, lock)
}

// pruneEmptyDirs removes dir and its parents, up to the repo root, for as
// long as they are empty.
func pruneEmptyDirs(dir string) {
	for dir != "." && dir != string(filepath.Separator) {
		if err := os.Remove(dir); err != nil {
			// Not empty (or already gone): stop climbing.
			if !errors.Is(err, os.ErrNotExist) {
				return
			}
		}
		dir = filepath.Dir(dir)
	}
}
