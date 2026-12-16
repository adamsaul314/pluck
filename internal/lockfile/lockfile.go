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
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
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
}

// Package records one installed package.
type Package struct {
	Version string            `yaml:"version"`
	SHA     string            `yaml:"sha"`
	Files   map[string]string `yaml:"files"`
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
	status := StatusOK
	for path, digest := range p.Files {
		data, err := os.ReadFile(filepath.Join(repoDir, filepath.FromSlash(path)))
		if errors.Is(err, fs.ErrNotExist) {
			return StatusMissing, nil
		} else if err != nil {
			return "", err
		}
		if Digest(data) != digest {
			status = StatusModified
		}
	}
	return status, nil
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

// Write saves the lock to path.
func Write(path string, l Lock) error {
	data, err := l.Encode()
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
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
