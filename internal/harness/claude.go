package harness

import (
	"path"

	"github.com/adamsaul314/pluck/internal/files"
	"github.com/adamsaul314/pluck/internal/plugin"
)

// renderClaude renders a package for Claude Code (and Copilot CLI, which
// reads the same files).
func renderClaude(pkg *plugin.Package) ([]files.File, error) {
	out := sharedSkills(pkg)
	for _, a := range pkg.Agents {
		data, err := claudeAgent(a)
		if err != nil {
			return nil, err
		}
		out = append(out, files.File{Path: path.Join(".claude/agents", a.Name+".md"), Data: data})
	}
	for _, c := range pkg.Commands {
		data, err := claudeCommand(c)
		if err != nil {
			return nil, err
		}
		out = append(out, files.File{Path: path.Join(".claude/skills", c.Name, "SKILL.md"), Data: data})
	}
	return out, nil
}

// claudeTools maps each neutral tool word to Claude Code tool names.
var claudeTools = map[string][]string{
	"read":   {"Read"},
	"search": {"Grep", "Glob"},
	"edit":   {"Edit", "Write"},
	"shell":  {"Bash"},
	"web":    {"WebFetch", "WebSearch"},
}

type claudeAgentFrontmatter struct {
	Name        string   `yaml:"name"`
	Description string   `yaml:"description"`
	Tools       []string `yaml:"tools,omitempty,flow"`
}

func claudeAgent(a plugin.Agent) ([]byte, error) {
	tools, err := mapTools(Claude, a, claudeTools)
	if err != nil {
		return nil, err
	}
	return withFrontmatter(claudeAgentFrontmatter{Name: a.Name, Description: a.Description, Tools: tools}, a.Prompt)
}

type claudeCommandFrontmatter struct {
	Name                   string `yaml:"name"`
	Description            string `yaml:"description"`
	DisableModelInvocation bool   `yaml:"disable-model-invocation"`
}

// claudeCommand renders a command as a skill only the user can invoke (as
// /<name>); Copilot CLI reads it the same way (ticket #2).
func claudeCommand(c plugin.Command) ([]byte, error) {
	return withFrontmatter(claudeCommandFrontmatter{
		Name:                   c.Name,
		Description:            c.Description,
		DisableModelInvocation: true,
	}, c.Prompt)
}
