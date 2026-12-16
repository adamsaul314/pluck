package harness

import (
	"path"
	"slices"

	"github.com/adamsaul314/pluck/internal/files"
	"github.com/adamsaul314/pluck/internal/plugin"
)

// renderOpenCode renders a package for OpenCode. Skills go in the shared
// .claude/skills/ folder, which OpenCode also reads (verified in ticket #2);
// agents and commands get OpenCode's own files.
func renderOpenCode(pkg *plugin.Package) (Rendered, error) {
	out := sharedSkills(pkg)
	for _, a := range pkg.Agents {
		data, err := openCodeAgent(a)
		if err != nil {
			return Rendered{}, err
		}
		out = append(out, files.File{Path: path.Join(".opencode/agents", a.Name+".md"), Data: data})
	}
	for _, c := range pkg.Commands {
		data, err := openCodeCommand(c)
		if err != nil {
			return Rendered{}, err
		}
		out = append(out, files.File{Path: path.Join(".opencode/commands", c.Name+".md"), Data: data})
	}
	return Rendered{Files: out}, nil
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

// OpenCode permission vocabulary.
const (
	openCodeSubagent = "subagent"
	openCodeAny      = "*"
	openCodeAllow    = "allow"
	openCodeDeny     = "deny"
	openCodeAsk      = "ask"
)

// openCodeEnvRules restore OpenCode's default protection for secrets after
// an agent is allowed to read: the last matching rule wins, so a bare
// "read *: allow" would otherwise let it read .env files without asking.
// This mirrors OpenCode's own explore agent.
var openCodeEnvRules = []openCodePermission{
	{Action: "read", Resource: "*.env", Effect: openCodeAsk},
	{Action: "read", Resource: "*.env.*", Effect: openCodeAsk},
	{Action: "read", Resource: "*.env.example", Effect: openCodeAllow},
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

// openCodeAgent renders an agent as an OpenCode subagent; OpenCode names it
// after the file. A tools list becomes permission rules that deny every
// action and then allow the listed ones (the last matching rule wins).
func openCodeAgent(a plugin.Agent) ([]byte, error) {
	fm := openCodeAgentFrontmatter{Description: a.Description, Mode: openCodeSubagent}
	if a.Tools != nil {
		actions, err := mapTools(OpenCode, a, openCodeActions)
		if err != nil {
			return nil, err
		}
		fm.Permissions = []openCodePermission{{Action: openCodeAny, Resource: openCodeAny, Effect: openCodeDeny}}
		for _, action := range actions {
			fm.Permissions = append(fm.Permissions, openCodePermission{Action: action, Resource: openCodeAny, Effect: openCodeAllow})
		}
		if slices.Contains(actions, "read") {
			fm.Permissions = append(fm.Permissions, openCodeEnvRules...)
		}
	}
	return withFrontmatter(fm, a.Prompt)
}

type openCodeCommandFrontmatter struct {
	Description string `yaml:"description"`
}

func openCodeCommand(c plugin.Command) ([]byte, error) {
	return withFrontmatter(openCodeCommandFrontmatter{Description: c.Description}, c.Prompt)
}
