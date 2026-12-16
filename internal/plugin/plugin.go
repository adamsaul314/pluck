// Package plugin loads a package from the marketplace into pluck's neutral,
// harness-independent model.
package plugin

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/adamsaul314/pluck/internal/files"
)

// ManifestFile is the name of a package's manifest.
const ManifestFile = "pluck.yaml"

// Package is a loaded package.
type Package struct {
	Name        string
	Description string
	Skills      []Skill
}

// Skill is an Agent Skills folder: SKILL.md plus any supporting files.
type Skill struct {
	Name string
	// Files are relative to the skill folder and include SKILL.md.
	Files []files.File
}

type manifest struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

// Load builds the named package from its files, given relative to its folder
// plugins/<name>/ in the marketplace.
func Load(name string, pkgFiles []files.File) (*Package, error) {
	var pkg Package
	hasManifest := false
	skills := map[string]*Skill{}
	for _, f := range pkgFiles {
		switch {
		case f.Path == ManifestFile:
			var m manifest
			dec := yaml.NewDecoder(bytes.NewReader(f.Data))
			dec.KnownFields(true)
			if err := dec.Decode(&m); err != nil {
				return nil, fmt.Errorf("%s: %w", ManifestFile, err)
			}
			pkg.Name, pkg.Description = m.Name, m.Description
			hasManifest = true
		case strings.HasPrefix(f.Path, "skills/"):
			name, rest, ok := strings.Cut(strings.TrimPrefix(f.Path, "skills/"), "/")
			if !ok {
				continue
			}
			s, found := skills[name]
			if !found {
				s = &Skill{Name: name}
				skills[name] = s
			}
			s.Files = append(s.Files, files.File{Path: rest, Data: f.Data, Executable: f.Executable})
		}
	}
	if !hasManifest {
		return nil, fmt.Errorf("plugins/%s/%s not found", name, ManifestFile)
	}
	if len(skills) == 0 {
		return nil, fmt.Errorf("package %s has no skills", name)
	}
	for _, s := range skills {
		pkg.Skills = append(pkg.Skills, *s)
	}
	sort.Slice(pkg.Skills, func(i, j int) bool { return pkg.Skills[i].Name < pkg.Skills[j].Name })
	return &pkg, nil
}
