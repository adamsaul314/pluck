package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/adamsaul314/pluck/internal/files"
	"github.com/adamsaul314/pluck/internal/harness"
	"github.com/adamsaul314/pluck/internal/lockfile"
	"github.com/adamsaul314/pluck/internal/marketplace"
	"github.com/adamsaul314/pluck/internal/plugin"
)

func newInstallCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "install <package>",
		Short: "Install a package from the marketplace for every declared harness",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return install(args[0])
		},
	}
}

func install(name string) error {
	lock, err := readLock()
	if err != nil {
		return err
	}
	repoDir, err := os.Getwd()
	if err != nil {
		return err
	}
	mp, err := marketplace.Fetch(lock.Marketplace, repoDir)
	if err != nil {
		return err
	}
	rel, err := mp.Latest(name)
	if errors.Is(err, marketplace.ErrNoRelease) {
		return userErrorf("%v", err)
	} else if err != nil {
		return err
	}
	pkgFiles, err := mp.ReadPackage(rel)
	if err != nil {
		return err
	}
	pkg, err := plugin.Load(name, pkgFiles)
	if err != nil {
		return userErrorf("%s@%s is not a valid package: %v", name, rel.Version, err)
	}

	hashes := map[string]string{}
	for _, f := range harness.Claude(pkg) {
		if err := writeFile(f); err != nil {
			return err
		}
		sum := sha256.Sum256(f.Data)
		hashes[f.Path] = "sha256:" + hex.EncodeToString(sum[:])
	}
	lock.Packages[name] = lockfile.Package{Version: rel.Version, SHA: rel.SHA, Files: hashes}
	return lockfile.Write(lockfile.FileName, lock)
}

func writeFile(f files.File) error {
	path := filepath.FromSlash(f.Path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	mode := fs.FileMode(0o644)
	if f.Executable {
		mode = 0o755
	}
	return os.WriteFile(path, f.Data, mode)
}

// readLock loads pluck.lock from the current directory.
func readLock() (lockfile.Lock, error) {
	lock, err := lockfile.Read(lockfile.FileName)
	if errors.Is(err, fs.ErrNotExist) {
		return lockfile.Lock{}, userErrorf("no %s here: run `pluck init` first", lockfile.FileName)
	}
	return lock, err
}
