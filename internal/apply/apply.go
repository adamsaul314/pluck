// Package apply carries out a plan: it writes files with in-memory rollback
// and saves pluck.lock only once every file change has succeeded.
package apply

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/adamsaul314/pluck/internal/files"
	"github.com/adamsaul314/pluck/internal/lockfile"
	"github.com/adamsaul314/pluck/internal/plan"
)

// Apply makes the plan's changes in repoDir and then writes lock. If anything
// fails, every change already made is undone and pluck.lock is untouched.
func Apply(repoDir string, p plan.Plan, lock lockfile.Lock) error {
	var j journal
	if err := j.apply(repoDir, p, lock); err != nil {
		return errors.Join(err, j.rollback())
	}
	return nil
}

func (j *journal) apply(repoDir string, p plan.Plan, lock lockfile.Lock) error {
	for _, f := range p.Writes {
		if err := j.write(filepath.Join(repoDir, filepath.FromSlash(f.Path)), f); err != nil {
			return err
		}
	}
	for _, path := range p.Deletes {
		if err := j.delete(repoDir, path); err != nil {
			return err
		}
	}
	return lockfile.Write(filepath.Join(repoDir, lockfile.FileName), lock)
}

// journal remembers how to undo each change made so far.
type journal struct {
	undo []func() error
}

func (j *journal) write(path string, f files.File) error {
	if err := j.mkdirAll(filepath.Dir(path)); err != nil {
		return err
	}
	existed, err := j.snapshot(path)
	if err != nil {
		return err
	}
	if !existed {
		j.undo = append(j.undo, func() error { return removeIfExists(path) })
	}
	mode := fs.FileMode(0o644)
	if f.Executable {
		mode = 0o755
	}
	return os.WriteFile(path, f.Data, mode)
}

// harnessDirDepth is how many leading path elements belong to the harness's
// own folders (.claude/skills, .opencode/agents, ...). pluck never removes
// those, only folders below them that held an item.
const harnessDirDepth = 2

// delete removes a file (tolerating one already gone), then the now-empty
// folders between it and its harness folder: for
// .claude/skills/review/scripts/check.sh that is scripts/ and then review/,
// but never .claude/skills/ or .claude/.
func (j *journal) delete(repoDir, rel string) error {
	path := filepath.Join(repoDir, filepath.FromSlash(rel))
	existed, err := j.snapshot(path)
	if err != nil {
		return err
	}
	if existed {
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	return j.pruneEmptyDirs(repoDir, rel)
}

func (j *journal) pruneEmptyDirs(repoDir, rel string) error {
	parts := strings.Split(rel, "/")
	for n := len(parts) - 1; n > harnessDirDepth; n-- {
		dir := filepath.Join(repoDir, filepath.FromSlash(strings.Join(parts[:n], "/")))
		entries, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return err
		}
		if len(entries) > 0 {
			return nil // still in use, and so is everything above it
		}
		if err := os.Remove(dir); err != nil {
			return err
		}
		j.undo = append(j.undo, func() error { return os.MkdirAll(dir, 0o755) })
	}
	return nil
}

// snapshot journals how to restore path's current contents and mode, and
// reports whether it existed.
func (j *journal) snapshot(path string) (bool, error) {
	prev, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	mode := info.Mode().Perm()
	j.undo = append(j.undo, func() error { return os.WriteFile(path, prev, mode) })
	return true, nil
}

// mkdirAll creates dir and any missing parents, journalling each one created.
func (j *journal) mkdirAll(dir string) error {
	var missing []string
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(d); err == nil {
			break
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		missing = append(missing, d)
		if filepath.Dir(d) == d {
			break
		}
	}
	for i := len(missing) - 1; i >= 0; i-- {
		d := missing[i]
		if err := os.Mkdir(d, 0o755); err != nil {
			return err
		}
		j.undo = append(j.undo, func() error { return removeIfExists(d) })
	}
	return nil
}

// rollback undoes every journalled change, newest first.
func (j *journal) rollback() error {
	var errs []error
	for i := len(j.undo) - 1; i >= 0; i-- {
		if err := j.undo[i](); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func removeIfExists(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
