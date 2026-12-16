package marketplace

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/mod/semver"
)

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

// Request is what the user asked to install: a package, optionally pinned to
// an exact version.
type Request struct {
	Package string
	// Version is empty unless the request named one.
	Version string
}

// Errors that mean the user asked for something the marketplace doesn't
// have, or asked in a malformed way. IsUserError recognises them all.
var (
	ErrBadRequest     = errors.New("bad request")
	ErrUnknownPackage = errors.New("not in the marketplace")
	ErrNoRelease      = errors.New("no releases")
	ErrNoVersion      = errors.New("version not found")
	ErrTagMoved       = errors.New("has moved")
)

// IsUserError reports whether err is one the user can fix by changing what
// they asked for (as opposed to a git or network failure).
func IsUserError(err error) bool {
	for _, target := range []error{ErrBadRequest, ErrUnknownPackage, ErrNoRelease, ErrNoVersion, ErrTagMoved} {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}

// packageName is the name rule from the Agent Skills spec, which pluck uses
// for every name: lowercase letters, digits and single hyphens, 1-64 chars.
var packageName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// ParseRequest parses "<package>" or "<package>@<version>".
func ParseRequest(s string) (Request, error) {
	name, version, pinned := strings.Cut(s, "@")
	if len(name) > 64 || !packageName.MatchString(name) {
		return Request{}, fmt.Errorf("invalid package name %q: %w; names use lowercase letters, digits and hyphens", name, ErrBadRequest)
	}
	if !pinned {
		return Request{Package: name}, nil
	}
	switch {
	case version == "":
		return Request{}, fmt.Errorf("missing version after \"@\": %w; write %s@<version>, e.g. %s@1.0.0", ErrBadRequest, name, name)
	case strings.HasPrefix(version, "v") && isSemver(version[1:]):
		return Request{}, fmt.Errorf("%w: write the version without the leading \"v\": %s@%s", ErrBadRequest, name, version[1:])
	case !isSemver(version):
		return Request{}, fmt.Errorf("invalid version %q: %w; use a full version like 1.2.0", version, ErrBadRequest)
	}
	return Request{Package: name, Version: version}, nil
}

// Resolve finds the release a request asks for: the exact version if one was
// named, otherwise the highest stable release.
func (m *Marketplace) Resolve(r Request) (Release, error) {
	stable, pre, err := m.releases(r.Package)
	if err != nil {
		return Release{}, err
	}
	if r.Version == "" {
		if len(stable) == 0 {
			return Release{}, fmt.Errorf("%s has %w: tag one like %s, or install a prerelease by name (prereleases: %s)",
				r.Package, ErrNoRelease, tagFor(r.Package, "1.0.0"), strings.Join(pre, ", "))
		}
		return m.release(r.Package, stable[0])
	}
	if !slices.Contains(stable, r.Version) && !slices.Contains(pre, r.Version) {
		return Release{}, fmt.Errorf("%s has no version %s: %w (available: %s)",
			r.Package, r.Version, ErrNoVersion, strings.Join(slices.Concat(stable, pre), ", "))
	}
	return m.release(r.Package, r.Version)
}

// VerifyLocked checks that a release recorded in pluck.lock still exists and
// that its tag still points at the recorded commit.
func (m *Marketplace) VerifyLocked(locked Release) error {
	current, err := m.Resolve(Request{Package: locked.Package, Version: locked.Version})
	if err != nil {
		return err
	}
	if current.SHA != locked.SHA {
		return fmt.Errorf("tag %s %w: pluck.lock records %s but it now points at %s. "+
			"Someone re-tagged this release; check the change with the marketplace's maintainer. "+
			"To accept the new contents, run `pluck remove %s` and install it again",
			current.Tag, ErrTagMoved, locked.SHA, current.SHA, locked.Package)
	}
	return nil
}

// releases lists pkg's versions (without the leading "v"), highest first:
// stable releases and prereleases separately. Tags that aren't a full
// MAJOR.MINOR.PATCH[-pre] semver are not releases. A package with no
// <pkg>-v* tags at all is ErrUnknownPackage.
func (m *Marketplace) releases(pkg string) (stable, pre []string, err error) {
	out, err := git(m.dir, "tag", "--list", "--", tagFor(pkg, "*"))
	if err != nil {
		return nil, nil, err
	}
	tags := strings.Fields(string(out))
	if len(tags) == 0 {
		return nil, nil, fmt.Errorf("%s is %w: no %s tags found", pkg, ErrUnknownPackage, tagFor(pkg, "<version>"))
	}
	for _, tag := range tags {
		v := strings.TrimPrefix(tag, tagFor(pkg, ""))
		switch {
		case !isSemver(v):
			continue
		case semver.Prerelease("v"+v) != "":
			pre = append(pre, v)
		default:
			stable = append(stable, v)
		}
	}
	byVersionDesc := func(a, b string) int { return semver.Compare("v"+b, "v"+a) }
	slices.SortFunc(stable, byVersionDesc)
	slices.SortFunc(pre, byVersionDesc)
	return stable, pre, nil
}

func (m *Marketplace) release(pkg, version string) (Release, error) {
	tag := tagFor(pkg, version)
	sha, err := m.commit(tag)
	if err != nil {
		return Release{}, err
	}
	return Release{Package: pkg, Tag: tag, Version: version, SHA: sha}, nil
}

// tagFor is the release tag convention: <package>-v<version>.
func tagFor(pkg, version string) string {
	return pkg + "-v" + version
}

// isSemver reports whether v (without a leading "v") is a full
// MAJOR.MINOR.PATCH semver, optionally with a prerelease, and no build
// metadata.
func isSemver(v string) bool {
	return semver.Canonical("v"+v) == "v"+v
}
