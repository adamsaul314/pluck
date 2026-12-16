// Package lockfile reads and writes pluck.lock, the committed record of what
// pluck manages in a repo.
package lockfile

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"gopkg.in/yaml.v3"

	"github.com/adamsaul314/pluck/internal/mcpconfig"
)

// FileName is the lockfile's name at the repo root.
const FileName = "pluck.lock"

// SchemaVersion is the only lockfile schema this build understands.
const SchemaVersion = 1

// Lock is the full contents of pluck.lock.
type Lock struct {
	Version     int                `yaml:"version"`
	Marketplace string             `yaml:"marketplace"`
	Harnesses   []string           `yaml:"harnesses"`
	Packages    map[string]Package `yaml:"packages"`
	// CreatedConfigs lists shared config files (such as .mcp.json) that
	// pluck created, and so may delete once they hold nothing.
	CreatedConfigs []string `yaml:"created_configs,omitempty"`
}

// Package records one installed package.
type Package struct {
	Version string            `yaml:"version"`
	SHA     string            `yaml:"sha"`
	Files   map[string]string `yaml:"files"`
	// MCP records the config entries the package owns: config file → server
	// name → hash of the server's canonical JSON.
	MCP map[string]map[string]string `yaml:"mcp,omitempty"`
	// Commands names the package's slash commands, so pluck can tell,
	// without the package itself, which skill folders are commands.
	Commands []string `yaml:"commands,omitempty"`
}

// Without returns the record with the given files and config entries
// (config file, server name) taken out.
func (p Package) Without(paths []string, entries [][2]string) Package {
	out := p
	out.Files = maps.Clone(p.Files)
	for _, path := range paths {
		delete(out.Files, path)
	}
	if p.MCP != nil {
		out.MCP = map[string]map[string]string{}
		for file, servers := range p.MCP {
			out.MCP[file] = maps.Clone(servers)
		}
		for _, e := range entries {
			delete(out.MCP[e[0]], e[1])
			if len(out.MCP[e[0]]) == 0 {
				delete(out.MCP, e[0])
			}
		}
		if len(out.MCP) == 0 {
			out.MCP = nil
		}
	}
	return out
}

// Status is how an installed package's files on disk compare with the
// hashes recorded for them.
type Status string

// The possible statuses. A deleted file outranks an edited one.
const (
	StatusOK       Status = "ok"
	StatusModified Status = "modified"
	StatusMissing  Status = "missing"
)

// Status checks the package's files, at paths relative to repoDir, against
// their recorded hashes.
func (p Package) Status(repoDir string) (Status, error) {
	edited, missing, err := p.check(repoDir)
	if err != nil {
		return "", err
	}
	editedEntries, missingEntries, err := p.checkEntries(repoDir)
	switch {
	case err != nil:
		return "", err
	case len(missing) > 0 || missingEntries:
		return StatusMissing, nil
	case len(edited) > 0 || editedEntries:
		return StatusModified, nil
	default:
		return StatusOK, nil
	}
}

// checkEntries compares the config entries the package owns with what the
// config files hold now. Only the entry's content counts, not its layout.
func (p Package) checkEntries(repoDir string) (edited, missing bool, err error) {
	for file, entries := range p.MCP {
		servers, err := mcpconfig.ReadFile(repoDir, file)
		if err != nil {
			return false, false, err
		}
		for name, digest := range entries {
			value, ok := servers[name]
			switch {
			case !ok:
				missing = true
			case Digest(value) != digest:
				edited = true
			}
		}
	}
	return edited, missing, nil
}

// EditedFiles returns, sorted, the package's files under repoDir whose
// contents no longer match their recorded hashes. Deleted files are not
// included.
func (p Package) EditedFiles(repoDir string) ([]string, error) {
	edited, _, err := p.check(repoDir)
	return edited, err
}

func (p Package) check(repoDir string) (edited, missing []string, err error) {
	for _, path := range slices.Sorted(maps.Keys(p.Files)) {
		data, err := os.ReadFile(filepath.Join(repoDir, filepath.FromSlash(path)))
		if errors.Is(err, fs.ErrNotExist) {
			missing = append(missing, path)
			continue
		} else if err != nil {
			return nil, nil, err
		}
		if Digest(data) != p.Files[path] {
			edited = append(edited, path)
		}
	}
	return edited, missing, nil
}

// Digest returns the content hash pluck records for a file.
func Digest(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// New returns an empty lock for a freshly initialised repo.
func New(marketplace string, harnesses []string) Lock {
	return Lock{
		Version:     SchemaVersion,
		Marketplace: marketplace,
		Harnesses:   harnesses,
		Packages:    map[string]Package{},
	}
}

// Encode renders the lock deterministically: yaml.v3 sorts map keys.
func (l Lock) Encode() ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(4)
	if err := enc.Encode(l); err != nil {
		return nil, fmt.Errorf("encoding %s: %w", FileName, err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("encoding %s: %w", FileName, err)
	}
	return buf.Bytes(), nil
}

// Write saves the lock to path atomically: it writes a temporary file next
// to it and renames it into place, so a crash leaves either the old lock or
// the new one, never a partial file.
func Write(path string, l Lock) error {
	data, err := l.Encode()
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+FileName+".*.tmp")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Read loads the lock at path.
func Read(path string) (Lock, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Lock{}, err
	}
	var l Lock
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&l); err != nil {
		return Lock{}, fmt.Errorf("%s is not valid: %w", FileName, err)
	}
	if l.Version != SchemaVersion {
		return Lock{}, fmt.Errorf("%s has schema version %d; this pluck understands version %d", FileName, l.Version, SchemaVersion)
	}
	if l.Packages == nil {
		l.Packages = map[string]Package{}
	}
	return l, nil
}
