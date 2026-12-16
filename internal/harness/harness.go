// Package harness renders a neutral package into the files each harness
// reads. Rendering is pure: no disk, no git.
package harness

import (
	"bytes"
	"fmt"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/adamsaul314/pluck/internal/files"
	"github.com/adamsaul314/pluck/internal/plugin"
)

// Name identifies a harness.
type Name string

// The harnesses pluck renders for.
const (
	Claude   Name = "claude"
	Copilot  Name = "copilot"
	OpenCode Name = "opencode"
)

// renderers holds each harness's adapter. Copilot CLI reads agents and
// skills from Claude's .claude/ folders (verified in ticket #2), so it
// renders exactly the same files.
var renderers = map[Name]func(*plugin.Package) ([]files.File, error){
	Claude:   renderClaude,
	Copilot:  renderClaude,
	OpenCode: renderOpenCode,
}

// Names lists every harness, in the order help text shows them.
var Names = []Name{Claude, Copilot, OpenCode}

// List is the harness names, comma-separated, for messages and help.
func List() string {
	names := make([]string, len(Names))
	for i, h := range Names {
		names[i] = string(h)
	}
	return strings.Join(names, ", ")
}

// Parse checks harness names (as written in pluck.lock or on the command
// line) and returns them as Names.
func Parse(names []string) ([]Name, error) {
	hs := make([]Name, len(names))
	for i, n := range names {
		if _, ok := renderers[Name(n)]; !ok {
			return nil, fmt.Errorf("unknown harness %q: supported harnesses are %s", n, List())
		}
		hs[i] = Name(n)
	}
	return hs, nil
}

// Render renders a package for one harness, at paths relative to the repo
// root.
func Render(h Name, pkg *plugin.Package) ([]files.File, error) {
	render, ok := renderers[h]
	if !ok {
		return nil, fmt.Errorf("unknown harness %q: supported harnesses are %s", h, List())
	}
	return render(pkg)
}

// RenderAll renders a package for every harness in hs and merges the result:
// a path several harnesses share appears once. Two harnesses rendering
// different contents at the same path is an error.
func RenderAll(hs []Name, pkg *plugin.Package) ([]files.File, error) {
	var out []files.File
	seen := map[string]files.File{}
	for _, h := range hs {
		rendered, err := Render(h, pkg)
		if err != nil {
			return nil, err
		}
		for _, f := range rendered {
			prev, ok := seen[f.Path]
			if !ok {
				seen[f.Path] = f
				out = append(out, f)
				continue
			}
			if !bytes.Equal(prev.Data, f.Data) || prev.Executable != f.Executable {
				return nil, fmt.Errorf("harnesses disagree about the contents of %s", f.Path)
			}
		}
	}
	return out, nil
}

// sharedSkills places each skill folder, verbatim, in .claude/skills/,
// which all three harnesses read.
func sharedSkills(pkg *plugin.Package) []files.File {
	var out []files.File
	for _, s := range pkg.Skills {
		for _, f := range s.Files {
			out = append(out, files.File{
				Path:       path.Join(".claude/skills", s.Name, f.Path),
				Data:       f.Data,
				Executable: f.Executable,
			})
		}
	}
	return out
}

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

// claudeCommand renders a command as a skill only the user can invoke (as
// /<name>); Copilot CLI reads it the same way (ticket #2).
func claudeCommand(c plugin.Command) ([]byte, error) {
	return withFrontmatter(claudeCommandFrontmatter{
		Name:                   c.Name,
		Description:            c.Description,
		DisableModelInvocation: true,
	}, c.Prompt)
}

type claudeCommandFrontmatter struct {
	Name                   string `yaml:"name"`
	Description            string `yaml:"description"`
	DisableModelInvocation bool   `yaml:"disable-model-invocation"`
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
	fm := claudeAgentFrontmatter{Name: a.Name, Description: a.Description}
	for _, word := range a.Tools {
		mapped, ok := claudeTools[word]
		if !ok {
			return nil, fmt.Errorf("agent %s: the Claude adapter has no mapping for tool %q", a.Name, word)
		}
		for _, tool := range mapped {
			if !slices.Contains(fm.Tools, tool) {
				fm.Tools = append(fm.Tools, tool)
			}
		}
	}
	return withFrontmatter(fm, a.Prompt)
}

// withFrontmatter renders a "---" YAML block followed by body.
func withFrontmatter(fm any, body []byte) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("---\n")
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(fm); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	buf.WriteString("---\n")
	buf.Write(body)
	return buf.Bytes(), nil
}
