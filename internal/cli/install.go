package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/mod/semver"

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
	tag, version, err := latestRelease(mp, name)
	if err != nil {
		return err
	}
	sha, err := mp.Commit(tag)
	if err != nil {
		return err
	}
	files, err := mp.ReadDir(sha, "plugins/"+name)
	if err != nil {
		return err
	}
	pkg, err := plugin.Load(files)
	if err != nil {
		return userErrorf("package %s@%s is invalid: %v", name, version, err)
	}

	hashes := map[string]string{}
	for _, f := range harness.Claude(pkg) {
		if err := writeFile(f); err != nil {
			return err
		}
		sum := sha256.Sum256(f.Data)
		hashes[f.Path] = "sha256:" + hex.EncodeToString(sum[:])
	}
	lock.Packages[name] = lockfile.Package{Version: version, SHA: sha, Files: hashes}
	return lockfile.Write(lockfile.FileName, lock)
}

// latestRelease finds the release tag to install for a package.
func latestRelease(mp *marketplace.Marketplace, name string) (tag, version string, err error) {
	tags, err := mp.Tags()
	if err != nil {
		return "", "", err
	}
	prefix := name + "-v"
	best := ""
	for _, t := range tags {
		v, ok := strings.CutPrefix(t, prefix)
		sv := "v" + v
		if !ok || !semver.IsValid(sv) || semver.Prerelease(sv) != "" {
			continue
		}
		if best == "" || semver.Compare(sv, best) > 0 {
			best, tag, version = sv, t, v
		}
	}
	if tag == "" {
		return "", "", userErrorf("package %q has no releases in the marketplace (expected tags like %s1.0.0)", name, prefix)
	}
	return tag, version, nil
}

func writeFile(f harness.File) error {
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
