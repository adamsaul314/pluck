// Package harness renders a neutral package into the files each harness
// reads. Rendering is pure: no disk, no git.
package harness

import (
	"path"

	"github.com/adamsaul314/pluck/internal/files"
	"github.com/adamsaul314/pluck/internal/plugin"
)

// Claude renders a package for Claude Code, at paths relative to the repo root.
func Claude(pkg *plugin.Package) []files.File {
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
