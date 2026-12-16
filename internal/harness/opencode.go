package harness

import (
	"fmt"
	"path"
	"slices"

	"github.com/adamsaul314/pluck/internal/files"
	"github.com/adamsaul314/pluck/internal/plugin"
)

// renderOpenCode renders a package for OpenCode. Skills go in the shared
// .claude/skills/ folder, which OpenCode also reads (verified in ticket #2);
// agents and commands get OpenCode's own files.
func renderOpenCode(pkg *plugin.Package) ([]files.File, error) {
	out := sharedSkills(pkg)
	for _, a := range pkg.Agents {
		data, err := openCodeAgent(a)
		if err != nil {
			return nil, err
		}
		out = append(out, files.File{Path: path.Join(".opencode/agents", a.Name+".md"), Data: data})
	}
	for _, c := range pkg.Commands {
		data, err := withFrontmatter(openCodeCommandFrontmatter{Description: c.Description}, c.Prompt)
		if err != nil {
			return nil, err
		}
		out = append(out, files.File{Path: path.Join(".opencode/commands", c.Name+".md"), Data: data})
	}
	return out, nil
}

// openCodeActions maps each neutral tool word to OpenCode V2 permission
// actions (https://opencode.ai/docs/permissions/).
var openCodeActions = map[string][]string{
	"read":   {"read"},
	"search": {"grep", "glob"},
	"edit":   {"edit"},
	"shell":  {"shell"},
	"web":    {"webfetch", "websearch"},
}

type openCodeAgentFrontmatter struct {
	Description string               `yaml:"description"`
	Mode        string               `yaml:"mode"`
	Permissions []openCodePermission `yaml:"permissions,omitempty"`
}

type openCodePermission struct {
	Action   string `yaml:"action"`
	Resource string `yaml:"resource"`
	Effect   string `yaml:"effect"`
}

type openCodeCommandFrontmatter struct {
	Description string `yaml:"description"`
}

// openCodeAgent renders an agent as an OpenCode subagent. OpenCode names it
// after the file. A tools list becomes permission rules that deny every
// action and then allow the listed ones (the last matching rule wins).
func openCodeAgent(a plugin.Agent) ([]byte, error) {
	fm := openCodeAgentFrontmatter{Description: a.Description, Mode: "subagent"}
	if a.Tools != nil {
		fm.Permissions = []openCodePermission{{Action: "*", Resource: "*", Effect: "deny"}}
		var allowed []string
		for _, word := range a.Tools {
			actions, ok := openCodeActions[word]
			if !ok {
				return nil, fmt.Errorf("agent %s: the OpenCode adapter has no mapping for tool %q", a.Name, word)
			}
			for _, action := range actions {
				if !slices.Contains(allowed, action) {
					allowed = append(allowed, action)
					fm.Permissions = append(fm.Permissions, openCodePermission{Action: action, Resource: "*", Effect: "allow"})
				}
			}
		}
	}
	return withFrontmatter(fm, a.Prompt)
}
