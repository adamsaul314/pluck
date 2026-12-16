package plugin

import (
	"fmt"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/adamsaul314/pluck/internal/files"
)

// Agent is a named sub-agent: neutral frontmatter plus a system prompt.
type Agent struct {
	Name        string
	Description string
	// Tools are neutral tool words; nil means the harness's default (all
	// tools). It is never empty: an empty list is rejected when loading.
	Tools []string
	// Prompt is the file body after the frontmatter, kept verbatim.
	Prompt []byte
}

type agentFrontmatter struct {
	Name        string    `yaml:"name"`
	Description string    `yaml:"description"`
	Tools       yaml.Node `yaml:"tools"`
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
	if err := decodeStrict(front, &fm, "agents", "name, description, tools"); err != nil {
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
	tools, err := agentTools(fm.Tools)
	if err != nil {
		return Agent{}, fmt.Errorf("%s: %w", f.Path, err)
	}
	return Agent{Name: fm.Name, Description: fm.Description, Tools: tools, Prompt: body}, nil
}

// agentTools reads the tools field: absent means all tools (nil); otherwise
// it must be a non-empty list of neutral tool words.
func agentTools(node yaml.Node) ([]string, error) {
	const emptyHint = "tools must list at least one tool, or be left out to allow all tools"
	switch {
	case node.Kind == 0:
		return nil, nil
	case node.Kind == yaml.ScalarNode && node.Tag == "!!null":
		return nil, fmt.Errorf("%s", emptyHint)
	case node.Kind != yaml.SequenceNode:
		return nil, fmt.Errorf("tools must be a list, e.g. tools: [read, search]")
	}
	var tools []string
	if err := node.Decode(&tools); err != nil {
		return nil, fmt.Errorf("tools must be a list of words, e.g. tools: [read, search]")
	}
	if len(tools) == 0 {
		return nil, fmt.Errorf("%s", emptyHint)
	}
	for _, tool := range tools {
		if !slices.Contains(ToolWords, tool) {
			return nil, fmt.Errorf("unknown tool %q: tools must be from %s", tool, strings.Join(ToolWords, ", "))
		}
	}
	return tools, nil
}
