// Package plugin loads a package from the marketplace into pluck's neutral,
// harness-independent model.
package plugin

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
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
	Agents      []Agent
}

// Agent is a named sub-agent: neutral frontmatter plus a system prompt.
type Agent struct {
	Name        string
	Description string
	// Tools are neutral tool words; nil means the harness's default (all
	// tools).
	Tools []string
	// Prompt is the file body after the frontmatter, kept verbatim.
	Prompt []byte
}

// ToolWords is the neutral tool vocabulary an agent's tools list may use.
var ToolWords = []string{"read", "search", "edit", "shell", "web"}

// nameRule is the Agent Skills naming rule, which pluck applies to every
// name: lowercase letters, digits and single hyphens, at most 64 characters.
var nameRule = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// ValidName reports whether name follows pluck's naming rule.
func ValidName(name string) bool {
	return len(name) <= 64 && nameRule.MatchString(name)
}

type agentFrontmatter struct {
	Name        string   `yaml:"name"`
	Description string   `yaml:"description"`
	Tools       []string `yaml:"tools"`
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
		case strings.HasPrefix(f.Path, "agents/"):
			agent, err := loadAgent(f)
			if err != nil {
				return nil, err
			}
			pkg.Agents = append(pkg.Agents, agent)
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
	if len(skills) == 0 && len(pkg.Agents) == 0 {
		return nil, fmt.Errorf("package %s has nothing to install: no skills or agents", name)
	}
	for _, s := range skills {
		pkg.Skills = append(pkg.Skills, *s)
	}
	sort.Slice(pkg.Skills, func(i, j int) bool { return pkg.Skills[i].Name < pkg.Skills[j].Name })
	sort.Slice(pkg.Agents, func(i, j int) bool { return pkg.Agents[i].Name < pkg.Agents[j].Name })
	return &pkg, nil
}

func loadAgent(f files.File) (Agent, error) {
	stem, ok := strings.CutSuffix(strings.TrimPrefix(f.Path, "agents/"), ".md")
	if !ok || strings.Contains(stem, "/") {
		return Agent{}, fmt.Errorf("%s: agents must be .md files directly inside agents/", f.Path)
	}
	front, body, err := splitFrontmatter(f.Data)
	if err != nil {
		return Agent{}, fmt.Errorf("%s: %w", f.Path, err)
	}
	var fm agentFrontmatter
	dec := yaml.NewDecoder(bytes.NewReader(front))
	dec.KnownFields(true)
	if err := dec.Decode(&fm); err != nil {
		return Agent{}, fmt.Errorf("%s: %w", f.Path, err)
	}
	switch {
	case !ValidName(fm.Name):
		return Agent{}, fmt.Errorf("%s: invalid name %q: use lowercase letters, digits and single hyphens", f.Path, fm.Name)
	case fm.Name != stem:
		return Agent{}, fmt.Errorf("%s: name %q must match the file name %q", f.Path, fm.Name, stem)
	case strings.TrimSpace(fm.Description) == "":
		return Agent{}, fmt.Errorf("%s: description is required", f.Path)
	}
	for _, tool := range fm.Tools {
		if !slices.Contains(ToolWords, tool) {
			return Agent{}, fmt.Errorf("%s: unknown tool %q: tools must be from %s", f.Path, tool, strings.Join(ToolWords, ", "))
		}
	}
	return Agent{Name: fm.Name, Description: fm.Description, Tools: fm.Tools, Prompt: body}, nil
}

// splitFrontmatter splits a Markdown file that starts with a "---" YAML
// frontmatter block into the YAML and the body after the closing "---".
func splitFrontmatter(data []byte) (front, body []byte, err error) {
	rest, ok := bytes.CutPrefix(data, []byte("---\n"))
	if !ok {
		return nil, nil, fmt.Errorf("must start with a --- frontmatter block")
	}
	front, body, ok = bytes.Cut(rest, []byte("\n---\n"))
	if !ok {
		return nil, nil, fmt.Errorf("frontmatter block is not closed with ---")
	}
	return append(front, '\n'), body, nil
}
