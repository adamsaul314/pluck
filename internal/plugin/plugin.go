// Package plugin loads a package from the marketplace into pluck's neutral,
// harness-independent model.
package plugin

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/adamsaul314/pluck/internal/files"
)

// ManifestFile is the name of a package's manifest.
const ManifestFile = "pluck.yaml"

// Package is a loaded package.
type Package struct {
	Name        string
	Description string
	Skills      []Skill
	Agents      []Agent
	Commands    []Command
	MCPServers  []MCPServer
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

// ignored reports whether a package file is never installed and never
// rejected: documentation at the package's root, and placeholder or system
// files anywhere.
func ignored(path string) bool {
	switch base := path[strings.LastIndex(path, "/")+1:]; base {
	case ".gitkeep", ".DS_Store":
		return true
	}
	if strings.Contains(path, "/") {
		return false
	}
	upper := strings.ToUpper(path)
	for _, doc := range []string{"README", "LICENSE", "CHANGELOG"} {
		if strings.HasPrefix(upper, doc) {
			return true
		}
	}
	return false
}

// Load builds the named package from its files, given relative to its folder
// plugins/<name>/ in the marketplace.
func Load(name string, pkgFiles []files.File) (*Package, error) {
	var pkg Package
	hasManifest := false
	skills := map[string]*Skill{}
	for _, f := range pkgFiles {
		if ignored(f.Path) {
			continue
		}
		switch {
		case f.Path == ManifestFile:
			var m manifest
			if err := decodeStrict(f.Data, &m, ManifestFile, "name, description"); err != nil {
				return nil, fmt.Errorf("%s: %w", ManifestFile, err)
			}
			switch {
			case m.Name == "":
				return nil, fmt.Errorf("%s: name is required (the package folder name, %q)", ManifestFile, name)
			case m.Name != name:
				return nil, fmt.Errorf("%s: name %q must match the package folder %q", ManifestFile, m.Name, name)
			}
			if err := requireDescription(ManifestFile, m.Description); err != nil {
				return nil, err
			}
			pkg.Name, pkg.Description = m.Name, m.Description
			hasManifest = true
		case f.Path == MCPFile:
			servers, err := loadMCP(f.Data)
			if err != nil {
				return nil, err
			}
			pkg.MCPServers = servers
		case strings.HasPrefix(f.Path, "agents/"):
			agent, err := loadAgent(f)
			if err != nil {
				return nil, err
			}
			pkg.Agents = append(pkg.Agents, agent)
		case strings.HasPrefix(f.Path, "commands/"):
			cmd, err := loadCommand(f)
			if err != nil {
				return nil, err
			}
			pkg.Commands = append(pkg.Commands, cmd)
		case strings.HasPrefix(f.Path, "skills/"):
			skillName, rest, ok := strings.Cut(strings.TrimPrefix(f.Path, "skills/"), "/")
			if !ok {
				return nil, fmt.Errorf("%s: skills must be folders (skills/<name>/SKILL.md), not loose files", f.Path)
			}
			s, found := skills[skillName]
			if !found {
				s = &Skill{Name: skillName}
				skills[skillName] = s
			}
			s.Files = append(s.Files, files.File{Path: rest, Data: f.Data, Executable: f.Executable})
		default:
			return nil, fmt.Errorf("%s: pluck can't install this; packages contain only pluck.yaml, agents/, skills/, commands/ and mcp.json", f.Path)
		}
	}
	if !hasManifest {
		return nil, fmt.Errorf("plugins/%s/%s not found", name, ManifestFile)
	}
	if len(skills) == 0 && len(pkg.Agents) == 0 && len(pkg.Commands) == 0 && len(pkg.MCPServers) == 0 {
		return nil, fmt.Errorf("package %s has nothing to install: no skills, agents, commands or MCP servers", name)
	}
	for _, c := range pkg.Commands {
		if _, clash := skills[c.Name]; clash {
			return nil, fmt.Errorf("command %q and skill %q share a name; harnesses that run commands as skills would install both in the same place, so rename one", c.Name, c.Name)
		}
	}
	for _, skillName := range slices.Sorted(maps.Keys(skills)) {
		s := skills[skillName]
		if err := s.checkSkillFolder(); err != nil {
			return nil, err
		}
		pkg.Skills = append(pkg.Skills, *s)
	}
	sort.Slice(pkg.Agents, func(i, j int) bool { return pkg.Agents[i].Name < pkg.Agents[j].Name })
	sort.Slice(pkg.Commands, func(i, j int) bool { return pkg.Commands[i].Name < pkg.Commands[j].Name })
	return &pkg, nil
}
