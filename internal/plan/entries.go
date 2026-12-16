package plan

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/adamsaul314/pluck/internal/lockfile"
	"github.com/adamsaul314/pluck/internal/mcpconfig"
)

// EntryChange sets (Value non-nil) or removes (Value nil) one server in a
// config file pluck shares with the user.
type EntryChange struct {
	File  string
	Name  string
	Value []byte
}

// planEntries works out how package name's config entries change from what
// the lock records to desired, and every conflict that blocks it.
func planEntries(lock lockfile.Lock, name, repoDir string, desired []mcpconfig.Entry, force bool) ([]EntryChange, []Conflict, error) {
	owner := map[[2]string]string{}
	for pkgName, pkg := range lock.Packages {
		for file, entries := range pkg.MCP {
			for entry := range entries {
				owner[[2]string{file, entry}] = pkgName
			}
		}
	}
	mine := lock.Packages[name].MCP
	configs := map[string]map[string][]byte{}
	current := func(file string) (map[string][]byte, error) {
		if servers, ok := configs[file]; ok {
			return servers, nil
		}
		servers, err := readConfig(repoDir, file)
		configs[file] = servers
		return servers, err
	}
	// edited reports whether an entry this package owns was changed by hand.
	edited := func(file, entry string) (bool, error) {
		if force {
			return false, nil
		}
		servers, err := current(file)
		if err != nil {
			return false, err
		}
		value, present := servers[entry]
		return present && lockfile.Digest(value) != mine[file][entry], nil
	}

	var changes []EntryChange
	var conflicts []Conflict
	wanted := map[[2]string]bool{}
	for _, e := range desired {
		key := [2]string{e.File, e.Name}
		wanted[key] = true
		label := e.File + " server " + e.Name
		installedBy, owned := owner[key]
		switch {
		case owned && installedBy != name:
			conflicts = append(conflicts, Conflict{Path: label, Reason: "already installed by " + installedBy + "; remove it first"})
			continue
		case owned:
			changed, err := edited(e.File, e.Name)
			if err != nil {
				return nil, nil, err
			}
			if changed {
				conflicts = append(conflicts, Conflict{Path: label, Reason: "edited since pluck installed it; re-run with --force to overwrite your edits", Edited: true})
				continue
			}
		default:
			servers, err := current(e.File)
			if err != nil {
				return nil, nil, err
			}
			if _, taken := servers[e.Name]; taken {
				conflicts = append(conflicts, Conflict{Path: label, Reason: "a server with this name exists and is not managed by pluck; rename or remove it first"})
				continue
			}
		}
		changes = append(changes, EntryChange{File: e.File, Name: e.Name, Value: e.Value})
	}
	for _, file := range slices.Sorted(maps.Keys(mine)) {
		for _, entry := range slices.Sorted(maps.Keys(mine[file])) {
			if wanted[[2]string{file, entry}] {
				continue
			}
			changed, err := edited(file, entry)
			if err != nil {
				return nil, nil, err
			}
			if changed {
				conflicts = append(conflicts, Conflict{Path: file + " server " + entry, Reason: "edited since pluck installed it; re-run with --force to remove it anyway", Edited: true})
				continue
			}
			changes = append(changes, EntryChange{File: file, Name: entry})
		}
	}
	return changes, conflicts, nil
}

// readConfig returns the servers currently in a config file (none if the
// file doesn't exist).
func readConfig(repoDir, file string) (map[string][]byte, error) {
	data, err := os.ReadFile(filepath.Join(repoDir, filepath.FromSlash(file)))
	if errors.Is(err, fs.ErrNotExist) {
		return mcpconfig.Read(file, nil)
	} else if err != nil {
		return nil, err
	}
	return mcpconfig.Read(file, data)
}
