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
	"slices"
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

// ErrUnknownPackage means the marketplace has no tags at all for a package.
var ErrUnknownPackage = errors.New("not in the marketplace")

// ErrTagMoved means a release tag now points at a different commit than the
// one pluck.lock recorded.
var ErrTagMoved = errors.New("has moved")

// ErrNoVersion means a package exists but the requested version doesn't.
var ErrNoVersion = errors.New("version not found")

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
// <package>-v<MAJOR.MINOR.PATCH>; prereleases are only installed when named
// exactly, and short versions and build-metadata tags are never releases.
func (m *Marketplace) Latest(pkg string) (Release, error) {
	versions, err := m.releases(pkg)
	if err != nil {
		return Release{}, err
	}
	if len(versions) == 0 || semver.Prerelease("v"+versions[0]) != "" {
		return Release{}, fmt.Errorf("%s has %w: tag one like %s-v1.0.0, or name a prerelease exactly", pkg, ErrNoRelease, pkg)
	}
	return m.Version(pkg, versions[0])
}

// Version returns the release of pkg tagged exactly <pkg>-v<version>.
func (m *Marketplace) Version(pkg, version string) (Release, error) {
	versions, err := m.releases(pkg)
	if err != nil {
		return Release{}, err
	}
	if !slices.Contains(versions, version) {
		if len(versions) == 0 {
			return Release{}, fmt.Errorf("%s has %w: tag one like %s-v1.0.0", pkg, ErrNoRelease, pkg)
		}
		return Release{}, fmt.Errorf("%s has no version %s: %w (available: %s)", pkg, version, ErrNoVersion, strings.Join(versions, ", "))
	}
	tag := pkg + "-v" + version
	sha, err := m.commit(tag)
	if err != nil {
		return Release{}, err
	}
	return Release{Package: pkg, Tag: tag, Version: version, SHA: sha}, nil
}

// Locked returns the release pluck.lock recorded for pkg at version, failing
// with ErrTagMoved if the tag no longer points at the recorded commit sha.
func (m *Marketplace) Locked(pkg, version, sha string) (Release, error) {
	rel, err := m.Version(pkg, version)
	if err != nil {
		return Release{}, err
	}
	if rel.SHA != sha {
		return Release{}, fmt.Errorf("tag %s %w: pluck.lock records %s but it now points at %s; "+
			"someone re-tagged this release, so check the change with the marketplace's maintainer before trusting it",
			rel.Tag, ErrTagMoved, sha, rel.SHA)
	}
	return rel, nil
}

// releases lists pkg's released versions (without the leading "v"): stable
// releases highest first, then prereleases highest first. A package with no
// <pkg>-v* tags at all is ErrUnknownPackage.
func (m *Marketplace) releases(pkg string) ([]string, error) {
	out, err := git(m.dir, "tag", "--list", pkg+"-v*")
	if err != nil {
		return nil, err
	}
	if len(strings.Fields(string(out))) == 0 {
		return nil, fmt.Errorf("%s is %w: no %s-v<version> tags found", pkg, ErrUnknownPackage, pkg)
	}
	var stable, pre []string
	for _, tag := range strings.Fields(string(out)) {
		v := "v" + strings.TrimPrefix(tag, pkg+"-v")
		switch {
		case semver.Canonical(v) != v:
			continue
		case semver.Prerelease(v) != "":
			pre = append(pre, v)
		default:
			stable = append(stable, v)
		}
	}
	var versions []string
	for _, group := range [][]string{stable, pre} {
		slices.SortFunc(group, func(a, b string) int { return semver.Compare(b, a) })
		for _, v := range group {
			versions = append(versions, v[1:])
		}
	}
	return versions, nil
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
