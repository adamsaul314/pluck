// Package plan works out what a command will change on disk and finds every
// conflict before anything is written.
package plan

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/adamsaul314/pluck/internal/files"
	"github.com/adamsaul314/pluck/internal/lockfile"
)

// Plan is the set of changes a command will make. Paths are slash-separated
// and relative to the repo root.
type Plan struct {
	Writes  []files.File
	Deletes []string
}

// Conflict is one path a command can't safely change.
type Conflict struct {
	Path   string
	Reason string
	// Edited marks a conflict caused only by the user's own edits to a file
	// pluck manages; --force overrides it.
	Edited bool
}

// ConflictError lists every conflict found while planning. Nothing has been
// written when it is returned.
type ConflictError struct {
	Conflicts []Conflict
}

func (e *ConflictError) Error() string {
	lines := make([]string, len(e.Conflicts))
	for i, c := range e.Conflicts {
		lines[i] = c.Path + ": " + c.Reason
	}
	return fmt.Sprintf("nothing was changed because of these conflicts:\n  %s", strings.Join(lines, "\n  "))
}

// Install plans writing package name's rendered files into the repo at repoDir.
func Install(lock lockfile.Lock, name, repoDir string, rendered []files.File) (Plan, error) {
	owner := map[string]string{}
	for pkgName, pkg := range lock.Packages {
		for path := range pkg.Files {
			owner[path] = pkgName
		}
	}
	var conflicts []Conflict
	for _, f := range rendered {
		if o, ok := owner[f.Path]; ok {
			if o != name {
				conflicts = append(conflicts, Conflict{Path: f.Path, Reason: "already installed by " + o + "; remove it first"})
			}
			continue
		}
		_, err := os.Lstat(filepath.Join(repoDir, filepath.FromSlash(f.Path)))
		if err == nil {
			conflicts = append(conflicts, Conflict{Path: f.Path, Reason: "exists and is not managed by pluck; rename or delete it first"})
		} else if !errors.Is(err, fs.ErrNotExist) {
			return Plan{}, err
		}
	}
	if len(conflicts) > 0 {
		return Plan{}, &ConflictError{Conflicts: conflicts}
	}
	return Plan{Writes: rendered}, nil
}

// Remove plans deleting every file the lockfile records for package name in
// the repo at repoDir. Files the user has edited are conflicts unless force
// is set.
func Remove(lock lockfile.Lock, name, repoDir string, force bool) (Plan, error) {
	pkg := lock.Packages[name]
	paths := slices.Sorted(maps.Keys(pkg.Files))
	if !force {
		var conflicts []Conflict
		for _, path := range paths {
			data, err := os.ReadFile(filepath.Join(repoDir, filepath.FromSlash(path)))
			if errors.Is(err, fs.ErrNotExist) {
				continue
			} else if err != nil {
				return Plan{}, err
			}
			if lockfile.Digest(data) != pkg.Files[path] {
				conflicts = append(conflicts, Conflict{
					Path:   path,
					Reason: "edited since pluck installed it; re-run with --force to discard your edits",
					Edited: true,
				})
			}
		}
		if len(conflicts) > 0 {
			return Plan{}, &ConflictError{Conflicts: conflicts}
		}
	}
	return Plan{Deletes: paths}, nil
}
