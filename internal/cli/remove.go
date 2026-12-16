package cli

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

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
	paths := slices.Sorted(maps.Keys(pkg.Files))
	for _, path := range paths {
		if err := os.Remove(filepath.FromSlash(path)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	for _, path := range paths {
		pruneEmptyDirs(path)
	}
	delete(lock.Packages, name)
	return lockfile.Write(lockfile.FileName, lock)
}

// harnessDirDepth is how many leading path elements belong to the harness's
// own folders (.claude/skills, .opencode/agents, ...). pluck never removes
// those, only folders below them that held an item.
const harnessDirDepth = 2

// pruneEmptyDirs removes the now-empty folders between a deleted file and its
// harness folder: for .claude/skills/review/scripts/check.sh that is
// scripts/ and then review/, but never .claude/skills/ or .claude/.
func pruneEmptyDirs(file string) {
	parts := strings.Split(file, "/")
	for n := len(parts) - 1; n > harnessDirDepth; n-- {
		dir := filepath.FromSlash(strings.Join(parts[:n], "/"))
		if err := os.Remove(dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return // not empty: everything above it is in use too
		}
	}
}
