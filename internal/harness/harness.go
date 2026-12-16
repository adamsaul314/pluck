// Package harness renders a neutral package into the files each harness
// reads. Rendering is pure: no disk, no git.
package harness

import (
	"path"

	"github.com/adamsaul314/pluck/internal/plugin"
)

// File is a rendered file, at a slash-separated path relative to the repo root.
type File struct {
	Path       string
	Data       []byte
	Executable bool
}

// Claude renders a package for Claude Code.
func Claude(pkg *plugin.Package) []File {
	var out []File
	for _, s := range pkg.Skills {
		for _, f := range s.Files {
			out = append(out, File{
				Path:       path.Join(".claude/skills", s.Name, f.Path),
				Data:       f.Data,
				Executable: f.Executable,
			})
		}
	}
	return out
}
