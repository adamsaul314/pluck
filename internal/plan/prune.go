package plan

import (
	"maps"
	"slices"

	"github.com/adamsaul314/pluck/internal/lockfile"
	"github.com/adamsaul314/pluck/internal/mcpconfig"
)

// Prune plans deleting the files and config entries of package name that
// are no longer needed: a file stays if keepPath says so, an entry stays if
// keepConfig says its config file does. It needs no package contents, only
// the lockfile. Things the user edited are conflicts unless force is set.
func Prune(lock lockfile.Lock, name, repoDir string, keepPath, keepConfig func(string) bool, force bool) (Plan, error) {
	pkg := lock.Packages[name]
	var p Plan
	for _, path := range slices.Sorted(maps.Keys(pkg.Files)) {
		if !keepPath(path) {
			p.Deletes = append(p.Deletes, path)
		}
	}
	for _, file := range slices.Sorted(maps.Keys(pkg.MCP)) {
		if keepConfig(file) {
			continue
		}
		for _, entry := range slices.Sorted(maps.Keys(pkg.MCP[file])) {
			p.Entries = append(p.Entries, EntryChange{File: file, Name: entry})
		}
	}
	if force {
		return p, nil
	}
	var conflicts []Conflict
	edited, err := pkg.EditedFiles(repoDir)
	if err != nil {
		return Plan{}, err
	}
	for _, path := range edited {
		if slices.Contains(p.Deletes, path) {
			conflicts = append(conflicts, Conflict{Path: path, Reason: "edited since pluck installed it; re-run with --force to delete it anyway", Edited: true})
		}
	}
	for _, e := range p.Entries {
		servers, err := mcpconfig.ReadFile(repoDir, e.File)
		if err != nil {
			return Plan{}, err
		}
		if value, ok := servers[e.Name]; ok && lockfile.Digest(value) != pkg.MCP[e.File][e.Name] {
			conflicts = append(conflicts, Conflict{Path: e.File + " server " + e.Name, Reason: "edited since pluck installed it; re-run with --force to remove it anyway", Edited: true})
		}
	}
	if len(conflicts) > 0 {
		return Plan{}, &ConflictError{Conflicts: conflicts}
	}
	return p, nil
}

// Without is the lockfile record for a package once this (pruning) plan has
// taken its deletes and entry removals away.
func (p Plan) Without(pkg lockfile.Package) lockfile.Package {
	out := pkg
	out.Files = maps.Clone(pkg.Files)
	for _, path := range p.Deletes {
		delete(out.Files, path)
	}
	if pkg.MCP != nil {
		out.MCP = map[string]map[string]string{}
		for file, entries := range pkg.MCP {
			out.MCP[file] = maps.Clone(entries)
		}
		for _, e := range p.Entries {
			if e.Value == nil {
				delete(out.MCP[e.File], e.Name)
				if len(out.MCP[e.File]) == 0 {
					delete(out.MCP, e.File)
				}
			}
		}
		if len(out.MCP) == 0 {
			out.MCP = nil
		}
	}
	return out
}
