// Package marketplace fetches a marketplace git repository into a per-machine
// cache and reads released packages from it. It is the only package that
// talks to git.
package marketplace

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/adamsaul314/pluck/internal/files"
)

// Marketplace is a fetched local mirror of a marketplace repository.
type Marketplace struct {
	dir string
}

// Release is one released version of a package.
type Release struct {
	Package string
	// Tag is the git tag, e.g. code-review-v1.2.0.
	Tag string
	// Version is the semver without the leading "v", e.g. 1.2.0.
	Version string
	// SHA is the commit the tag points at.
	SHA string
}

// ErrNoRelease means a package has no release tags in the marketplace.
var ErrNoRelease = errors.New("no releases")

// Fetch mirrors the marketplace at source into the user's cache and brings it
// up to date. A source that names an existing local directory is resolved
// relative to baseDir; anything else is passed to git as a URL.
func Fetch(source, baseDir string) (*Marketplace, error) {
	url := source
	if !filepath.IsAbs(source) {
		if _, err := os.Stat(filepath.Join(baseDir, source)); err == nil {
			url = filepath.Join(baseDir, source)
		}
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, fmt.Errorf("locating cache directory: %w", err)
	}
	sum := sha256.Sum256([]byte(url))
	dir := filepath.Join(cache, "pluck", "marketplaces", hex.EncodeToString(sum[:8]))

	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
			return nil, err
		}
		if _, err := git("", "clone", "--quiet", "--mirror", url, dir); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	} else if _, err := git(dir, "fetch", "--quiet", "--prune", "--prune-tags", "--force", "origin"); err != nil {
		return nil, err
	}
	return &Marketplace{dir: dir}, nil
}

// Latest returns the package's highest release. Releases are tags named
// <package>-v<MAJOR.MINOR.PATCH>; prereleases, short versions and
// build-metadata tags are ignored.
func (m *Marketplace) Latest(pkg string) (Release, error) {
	out, err := git(m.dir, "tag", "--list", pkg+"-v*")
	if err != nil {
		return Release{}, err
	}
	best := Release{Package: pkg}
	for _, tag := range strings.Fields(string(out)) {
		v := "v" + strings.TrimPrefix(tag, pkg+"-v")
		if semver.Canonical(v) != v || semver.Prerelease(v) != "" {
			continue
		}
		if best.Tag == "" || semver.Compare(v, "v"+best.Version) > 0 {
			best.Tag, best.Version = tag, v[1:]
		}
	}
	if best.Tag == "" {
		return Release{}, fmt.Errorf("package %q: %w (expected tags like %s-v1.0.0)", pkg, ErrNoRelease, pkg)
	}
	best.SHA, err = m.commit(best.Tag)
	if err != nil {
		return Release{}, err
	}
	return best, nil
}

// ReadPackage returns every file in the release's package folder, with
// paths relative to that folder.
func (m *Marketplace) ReadPackage(r Release) ([]files.File, error) {
	return m.readDir(r.SHA, "plugins/"+r.Package)
}

// commit resolves a tag to the commit SHA it points at.
func (m *Marketplace) commit(tag string) (string, error) {
	out, err := git(m.dir, "rev-parse", "--verify", "--quiet", "refs/tags/"+tag+"^{commit}")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// readDir returns every file under dir (slash-separated, relative to the repo
// root) at the given commit, with paths relative to dir.
func (m *Marketplace) readDir(sha, dir string) ([]files.File, error) {
	prefix := strings.TrimSuffix(dir, "/") + "/"
	listing, err := git(m.dir, "ls-tree", "-r", "-z", "--full-tree", sha, "--", prefix)
	if err != nil {
		return nil, err
	}
	var out []files.File
	for _, entry := range strings.Split(strings.TrimSuffix(string(listing), "\x00"), "\x00") {
		if entry == "" {
			continue
		}
		// "<mode> <type> <object>\t<path>"
		meta, path, ok := strings.Cut(entry, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 {
			return nil, fmt.Errorf("unexpected git ls-tree output %q", entry)
		}
		if fields[1] != "blob" {
			continue
		}
		data, err := git(m.dir, "cat-file", "blob", fields[2])
		if err != nil {
			return nil, err
		}
		mode, err := strconv.ParseUint(fields[0], 8, 32)
		if err != nil {
			return nil, fmt.Errorf("unexpected git file mode %q", fields[0])
		}
		out = append(out, files.File{
			Path:       strings.TrimPrefix(path, prefix),
			Data:       data,
			Executable: mode&0o111 != 0,
		})
	}
	return out, nil
}

// git runs git in dir and returns its stdout. On failure the error carries
// git's stderr so the user can see what went wrong.
func git(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git %s failed: %w\n%s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}
