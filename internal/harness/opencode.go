package harness

import (
	"path"
	"slices"
	"strings"

	"github.com/adamsaul314/pluck/internal/files"
	"github.com/adamsaul314/pluck/internal/mcpconfig"
	"github.com/adamsaul314/pluck/internal/plugin"
)

// openCodeAdapter renders .opencode/ files, skills in the shared
// .claude/skills/ folder, and opencode.json (or opencode.jsonc) entries.
// Commands get their own .opencode/commands/ file, so a .claude/skills/
// folder named after a command isn't OpenCode's.
var openCodeAdapter = adapter{
	render: renderOpenCode,
	claims: func(path string, commands []string) bool {
		if strings.HasPrefix(path, ".opencode/") {
			return true
		}
		skill, ok := skillFolder(path)
		return ok && !slices.Contains(commands, skill)
	},
	configs: []string{mcpconfig.OpenCodeFile, mcpconfig.OpenCodeJSONCFile},
}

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
	entries, err := mcpEntries(pkg, mcpconfig.OpenCodeFile, openCodeMCPServer)
	if err != nil {
		return Rendered{}, err
	}
	return Rendered{Files: out, Entries: entries, Commands: commandNames(pkg)}, nil
}

// openCodeMCPEntry is a server in opencode.json's mcp.servers, in the shape
// `opencode mcp add` itself writes (verified in ticket #2).
type openCodeMCPEntry struct {
	Type        string            `json:"type"`
	Command     []string          `json:"command,omitempty"`
	Environment map[string]string `json:"environment,omitempty"`
	URL         string            `json:"url,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
}

// openCodeEnv rewrites ${VAR} as OpenCode's {env:VAR}.
func openCodeEnv(s string) string {
	return plugin.EnvPlaceholder.ReplaceAllString(s, "{env:$1}")
}

func openCodeEnvMap(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = openCodeEnv(v)
	}
	return out
}

// openCodeMCPServer translates a server: stdio becomes "local" with the
// command and its arguments as one array, http becomes "remote".
func openCodeMCPServer(s plugin.MCPServer) openCodeMCPEntry {
	if s.Type == "stdio" {
		command := []string{openCodeEnv(s.Command)}
		for _, arg := range s.Args {
			command = append(command, openCodeEnv(arg))
		}
		return openCodeMCPEntry{Type: "local", Command: command, Environment: openCodeEnvMap(s.Env)}
	}
	return openCodeMCPEntry{Type: "remote", URL: openCodeEnv(s.URL), Headers: openCodeEnvMap(s.Headers)}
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
