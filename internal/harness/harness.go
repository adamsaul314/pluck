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
	"github.com/adamsaul314/pluck/internal/mcpconfig"
	"github.com/adamsaul314/pluck/internal/plugin"
)

// Rendered is what a harness needs for a package: whole files pluck owns,
// and entries to merge into config files it shares with the user.
type Rendered struct {
	Files   []files.File
	Entries []mcpconfig.Entry
	// Commands names the package's commands, for the lockfile.
	Commands []string
}

// Name identifies a harness.
type Name string

// The harnesses pluck renders for.
const (
	Claude   Name = "claude"
	Copilot  Name = "copilot"
	OpenCode Name = "opencode"
)

// adapter is one harness's translation: how it renders a package, and which
// repo paths and config files it uses (so pluck can tell, without
// re-rendering, what a harness still needs).
type adapter struct {
	render func(*plugin.Package) (Rendered, error)
	// claims reports whether a repo path could be one of its files, given
	// the package's command names.
	claims  func(path string, commands []string) bool
	configs []string // config files it adds entries to
}

// adapters holds each harness's adapter. Copilot CLI reads agents and skills
// from Claude's .claude/ folders and .mcp.json (verified in ticket #2), so
// it renders exactly the same files.
var adapters = map[Name]adapter{
	Claude:   claudeAdapter,
	Copilot:  claudeAdapter,
	OpenCode: openCodeAdapter,
}

// Claims reports whether harness h uses the repo file at path for a package
// with the given command names: some file it renders could live there.
func Claims(h Name, path string, commands []string) bool {
	return adapters[h].claims(path, commands)
}

// skillFolder returns the skill name of a path in .claude/skills/<name>/.
func skillFolder(path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, ".claude/skills/")
	if !ok {
		return "", false
	}
	name, _, _ := strings.Cut(rest, "/")
	return name, true
}

// ClaimsConfig reports whether harness h adds entries to config file.
func ClaimsConfig(h Name, file string) bool {
	return slices.Contains(adapters[h].configs, file)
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
		if _, ok := adapters[Name(n)]; !ok {
			return nil, fmt.Errorf("unknown harness %q: supported harnesses are %s", n, List())
		}
		hs[i] = Name(n)
	}
	return hs, nil
}

// Render renders a package for one harness, at paths relative to the repo
// root.
func Render(h Name, pkg *plugin.Package) (Rendered, error) {
	a, ok := adapters[h]
	if !ok {
		return Rendered{}, fmt.Errorf("unknown harness %q: supported harnesses are %s", h, List())
	}
	return a.render(pkg)
}

// RenderAll renders a package for every harness in hs and merges the result:
// a file or entry several harnesses share appears once. Two harnesses
// rendering different contents for the same file or entry is an error.
func RenderAll(hs []Name, pkg *plugin.Package) (Rendered, error) {
	var out Rendered
	seenFiles := map[string]files.File{}
	seenEntries := map[[2]string][]byte{}
	for _, h := range hs {
		r, err := Render(h, pkg)
		if err != nil {
			return Rendered{}, err
		}
		out.Commands = r.Commands
		for _, f := range r.Files {
			prev, ok := seenFiles[f.Path]
			if !ok {
				seenFiles[f.Path] = f
				out.Files = append(out.Files, f)
				continue
			}
			if !bytes.Equal(prev.Data, f.Data) || prev.Executable != f.Executable {
				return Rendered{}, fmt.Errorf("harnesses disagree about the contents of %s", f.Path)
			}
		}
		for _, e := range r.Entries {
			key := [2]string{e.File, e.Name}
			prev, ok := seenEntries[key]
			if !ok {
				seenEntries[key] = e.Value
				out.Entries = append(out.Entries, e)
				continue
			}
			if !bytes.Equal(prev, e.Value) {
				return Rendered{}, fmt.Errorf("harnesses disagree about server %s in %s", e.Name, e.File)
			}
		}
	}
	return out, nil
}

// sharedSkills places each skill folder, verbatim, in .claude/skills/,
// which every harness reads.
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

// commandNames lists a package's command names (nil if it has none).
func commandNames(pkg *plugin.Package) []string {
	var names []string
	for _, c := range pkg.Commands {
		names = append(names, c.Name)
	}
	return names
}

// mcpEntries renders each of a package's MCP servers with an adapter's
// translate function, as entries in that adapter's config file.
func mcpEntries[T any](pkg *plugin.Package, file string, translate func(plugin.MCPServer) T) ([]mcpconfig.Entry, error) {
	var entries []mcpconfig.Entry
	for _, s := range pkg.MCPServers {
		value, err := mcpconfig.Canonical(translate(s))
		if err != nil {
			return nil, err
		}
		entries = append(entries, mcpconfig.Entry{File: file, Name: s.Name, Value: value})
	}
	return entries, nil
}

// mapTools translates an agent's neutral tool words through an adapter's
// table, keeping first-seen order and dropping duplicates. A word missing
// from the table is an error rather than a silently dropped tool.
func mapTools(h Name, a plugin.Agent, table map[string][]string) ([]string, error) {
	var out []string
	for _, word := range a.Tools {
		mapped, ok := table[word]
		if !ok {
			return nil, fmt.Errorf("agent %s: the %s adapter has no mapping for tool %q", a.Name, h, word)
		}
		for _, m := range mapped {
			if !slices.Contains(out, m) {
				out = append(out, m)
			}
		}
	}
	return out, nil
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
