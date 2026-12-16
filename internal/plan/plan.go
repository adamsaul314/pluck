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
	"github.com/adamsaul314/pluck/internal/mcpconfig"
)

// Plan is the set of changes a command will make. Paths are slash-separated
// and relative to the repo root.
type Plan struct {
	Writes  []files.File
	Deletes []string
	Entries []EntryChange
	// Kept and KeptEntries are the package's files and entries that stay as
	// pluck installed them: nothing to write, so the user's edits to them
	// are left alone, but they still belong in the lockfile entry.
	Kept        []files.File
	KeptEntries []EntryChange
}

// Conflict is one path a command can't safely change.
type Conflict struct {
	Path   string
	Reason string
	// Edited marks a conflict caused only by the user's own edits to a file
	// pluck manages, as opposed to a file or name pluck doesn't own.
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

// OnlyEdits reports whether every conflict is the user's own edit to a file
// pluck manages.
func (e *ConflictError) OnlyEdits() bool {
	for _, c := range e.Conflicts {
		if !c.Edited {
			return false
		}
	}
	return true
}

// itemDepth is how many leading path elements name an installed item's
// folder, e.g. .claude/skills/<name>.
const itemDepth = 3

// Options adjust how a plan treats the user's edits.
type Options struct {
	// Force overwrites or deletes files the user has edited instead of
	// reporting them as conflicts.
	Force bool
}

// Sync plans making the repo at repoDir hold exactly package name's rendered
// files: new and changed files are written, and files the package owned but
// no longer renders are deleted. The user's edits to the package's files are
// conflicts unless opts.Force is set.
func Sync(lock lockfile.Lock, name, repoDir string, rendered []files.File, entries []mcpconfig.Entry, opts Options) (Plan, error) {
	owner := map[string]string{}
	for pkgName, pkg := range lock.Packages {
		for path := range pkg.Files {
			owner[path] = pkgName
		}
	}
	edited := map[string]bool{}
	if pkg, ok := lock.Packages[name]; ok && !opts.Force {
		paths, err := pkg.EditedFiles(repoDir)
		if err != nil {
			return Plan{}, err
		}
		for _, p := range paths {
			edited[p] = true
		}
	}

	recorded := lock.Packages[name].Files
	var conflicts []Conflict
	var writes, kept []files.File
	itemDirs := map[string]bool{}
	for _, f := range rendered {
		if parts := strings.Split(f.Path, "/"); len(parts) > itemDepth {
			itemDirs[strings.Join(parts[:itemDepth], "/")] = true
		}
		installedBy, owned := owner[f.Path]
		if owned && installedBy == name && !opts.Force && recorded[f.Path] == lockfile.Digest(f.Data) {
			// Unchanged from what pluck installed: leave the file (and any
			// edits to it) alone, unless it's gone and needs putting back.
			present, err := exists(repoDir, f.Path)
			if err != nil {
				return Plan{}, err
			}
			if present {
				kept = append(kept, f)
				continue
			}
		}
		writes = append(writes, f)
		switch {
		case owned && installedBy != name:
			conflicts = append(conflicts, Conflict{Path: f.Path, Reason: "already installed by " + installedBy + "; remove it first"})
		case owned && edited[f.Path]:
			conflicts = append(conflicts, Conflict{Path: f.Path, Reason: "edited since pluck installed it; re-run with --force to overwrite your edits", Edited: true})
		case !owned:
			found, err := exists(repoDir, f.Path)
			if err != nil {
				return Plan{}, err
			}
			if found {
				conflicts = append(conflicts, Conflict{Path: f.Path, Reason: "exists and is not managed by pluck; rename or delete it first"})
			}
		}
	}
	rendering := map[string]bool{}
	for _, f := range rendered {
		rendering[f.Path] = true
	}
	var deletes []string
	for _, path := range slices.Sorted(maps.Keys(lock.Packages[name].Files)) {
		if rendering[path] {
			continue
		}
		if edited[path] {
			conflicts = append(conflicts, Conflict{Path: path, Reason: "edited since pluck installed it, and the new version drops it; re-run with --force to delete it anyway", Edited: true})
		}
		deletes = append(deletes, path)
	}
	for _, dir := range slices.Sorted(maps.Keys(itemDirs)) {
		foreign, err := hasUnownedFiles(repoDir, dir, owner)
		if err != nil {
			return Plan{}, err
		}
		if foreign {
			conflicts = append(conflicts, Conflict{Path: dir, Reason: "folder holds files not managed by pluck; rename or delete it first"})
		}
	}
	located := make([]mcpconfig.Entry, len(entries))
	for i, e := range entries {
		file, err := mcpconfig.Locate(repoDir, e.File)
		if err != nil {
			return Plan{}, err
		}
		e.File = file
		located[i] = e
	}
	entryChanges, keptEntries, entryConflicts, err := planEntries(lock, name, repoDir, located, opts.Force, "re-run with --force to overwrite your edits")
	if err != nil {
		return Plan{}, err
	}
	conflicts = append(conflicts, entryConflicts...)
	if len(conflicts) > 0 {
		return Plan{}, &ConflictError{Conflicts: conflicts}
	}
	return Plan{Writes: writes, Deletes: deletes, Entries: entryChanges, Kept: kept, KeptEntries: keptEntries}, nil
}

// Merge combines another package's plan into p, for commands that apply
// several packages at once.
func (p *Plan) Merge(other Plan) {
	p.Writes = append(p.Writes, other.Writes...)
	p.Deletes = append(p.Deletes, other.Deletes...)
	p.Entries = append(p.Entries, other.Entries...)
	p.Kept = append(p.Kept, other.Kept...)
	p.KeptEntries = append(p.KeptEntries, other.KeptEntries...)
}

// Entry is the lockfile record for a package once this plan is applied;
// commands are the package's command names (see lockfile.Package.Commands).
func (p Plan) Entry(version, sha string, commands []string) lockfile.Package {
	hashes := make(map[string]string, len(p.Writes)+len(p.Kept))
	for _, f := range slices.Concat(p.Writes, p.Kept) {
		hashes[f.Path] = lockfile.Digest(f.Data)
	}
	entry := lockfile.Package{Version: version, SHA: sha, Files: hashes, Commands: commands}
	for _, e := range slices.Concat(p.Entries, p.KeptEntries) {
		if e.Value == nil {
			continue
		}
		if entry.MCP == nil {
			entry.MCP = map[string]map[string]string{}
		}
		if entry.MCP[e.File] == nil {
			entry.MCP[e.File] = map[string]string{}
		}
		entry.MCP[e.File][e.Name] = lockfile.Digest(e.Value)
	}
	return entry
}

// Remove plans deleting every file the lockfile records for package name in
// the repo at repoDir. Files the user has edited are conflicts unless force
// is set.
func Remove(lock lockfile.Lock, name, repoDir string, force bool) (Plan, error) {
	pkg := lock.Packages[name]
	entries, _, entryConflicts, err := planEntries(lock, name, repoDir, nil, force, "re-run with --force to discard your edits")
	if err != nil {
		return Plan{}, err
	}
	if !force {
		edited, err := pkg.EditedFiles(repoDir)
		if err != nil {
			return Plan{}, err
		}
		conflicts := make([]Conflict, len(edited))
		for i, path := range edited {
			conflicts[i] = Conflict{Path: path, Reason: "edited since pluck installed it; re-run with --force to discard your edits", Edited: true}
		}
		if conflicts = append(conflicts, entryConflicts...); len(conflicts) > 0 {
			return Plan{}, &ConflictError{Conflicts: conflicts}
		}
	}
	return Plan{Deletes: slices.Sorted(maps.Keys(pkg.Files)), Entries: entries}, nil
}

func exists(repoDir, rel string) (bool, error) {
	_, err := os.Lstat(filepath.Join(repoDir, filepath.FromSlash(rel)))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// hasUnownedFiles reports whether the folder dir holds any file the lockfile
// doesn't record.
func hasUnownedFiles(repoDir, dir string, owner map[string]string) (bool, error) {
	root := filepath.Join(repoDir, filepath.FromSlash(dir))
	if _, err := os.Lstat(root); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	found := false
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(repoDir, path)
		if err != nil {
			return err
		}
		if _, ok := owner[filepath.ToSlash(rel)]; !ok {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found, err
}
