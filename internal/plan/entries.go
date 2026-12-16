package plan

import (
	"maps"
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
// editedHint finishes an "edited since pluck installed it" conflict with
// what the user can do about it.
func planEntries(lock lockfile.Lock, name, repoDir string, desired []mcpconfig.Entry, force bool, editedHint string) (changes, kept []EntryChange, conflicts []Conflict, err error) {
	owner := map[[2]string]string{}
	for pkgName, pkg := range lock.Packages {
		for file, entries := range pkg.MCP {
			for entry := range entries {
				owner[[2]string{file, entry}] = pkgName
			}
		}
	}
	ownHashes := lock.Packages[name].MCP
	configs := map[string]map[string][]byte{}
	serversIn := func(file string) (map[string][]byte, error) {
		if servers, ok := configs[file]; ok {
			return servers, nil
		}
		servers, err := mcpconfig.ReadFile(repoDir, file)
		configs[file] = servers
		return servers, err
	}
	// edited reports whether an entry this package owns was changed by hand.
	edited := func(file, entry string) (bool, error) {
		if force {
			return false, nil
		}
		servers, err := serversIn(file)
		if err != nil {
			return false, err
		}
		value, present := servers[entry]
		return present && lockfile.Digest(value) != ownHashes[file][entry], nil
	}

	wanted := map[[2]string]bool{}
	for _, e := range desired {
		key := [2]string{e.File, e.Name}
		wanted[key] = true
		label := e.File + " server " + e.Name
		installedBy, owned := owner[key]
		if owned && installedBy == name && !force && ownHashes[e.File][e.Name] == lockfile.Digest(e.Value) {
			servers, err := serversIn(e.File)
			if err != nil {
				return nil, nil, nil, err
			}
			if _, present := servers[e.Name]; present {
				kept = append(kept, EntryChange{File: e.File, Name: e.Name, Value: e.Value})
				continue
			}
		}
		switch {
		case owned && installedBy != name:
			conflicts = append(conflicts, Conflict{Path: label, Reason: "already installed by " + installedBy + "; remove it first"})
			continue
		case owned:
			changed, err := edited(e.File, e.Name)
			if err != nil {
				return nil, nil, nil, err
			}
			if changed {
				conflicts = append(conflicts, Conflict{Path: label, Reason: "edited since pluck installed it; " + editedHint, Edited: true})
				continue
			}
		default:
			servers, err := serversIn(e.File)
			if err != nil {
				return nil, nil, nil, err
			}
			if _, taken := servers[e.Name]; taken {
				conflicts = append(conflicts, Conflict{Path: label, Reason: "a server with this name exists and is not managed by pluck; rename or remove it first"})
				continue
			}
		}
		changes = append(changes, EntryChange{File: e.File, Name: e.Name, Value: e.Value})
	}
	for _, file := range slices.Sorted(maps.Keys(ownHashes)) {
		for _, entry := range slices.Sorted(maps.Keys(ownHashes[file])) {
			if wanted[[2]string{file, entry}] {
				continue
			}
			changed, err := edited(file, entry)
			if err != nil {
				return nil, nil, nil, err
			}
			if changed {
				conflicts = append(conflicts, Conflict{Path: file + " server " + entry, Reason: "edited since pluck installed it; " + editedHint, Edited: true})
				continue
			}
			changes = append(changes, EntryChange{File: file, Name: entry})
		}
	}
	return changes, kept, conflicts, nil
}
