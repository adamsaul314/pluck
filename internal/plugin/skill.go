package plugin

import "fmt"

// skillFile is the file every Agent Skills folder must contain.
const skillFile = "SKILL.md"

type skillFrontmatter struct {
	Name                   string `yaml:"name"`
	Description            string `yaml:"description"`
	DisableModelInvocation *bool  `yaml:"disable-model-invocation"`
}

// validate checks a skill folder against the Agent Skills spec, limited to
// the frontmatter fields every harness honours. The skill is still copied
// verbatim; only its SKILL.md frontmatter is read.
func (s Skill) validate() error {
	dir := "skills/" + s.Name
	if !ValidName(s.Name) {
		return fmt.Errorf("%s: invalid name %q: rename the folder using lowercase letters, digits and single hyphens", dir, s.Name)
	}
	var data []byte
	for _, f := range s.Files {
		if f.Path == skillFile {
			data = f.Data
		}
	}
	if data == nil {
		return fmt.Errorf("%s: missing %s", dir, skillFile)
	}
	path := dir + "/" + skillFile
	front, _, err := splitFrontmatter(data)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	var fm skillFrontmatter
	if err := decodeStrict(front, &fm, "skills", "name, description, disable-model-invocation"); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if fm.Name != s.Name {
		return fmt.Errorf("%s: name %q must match the folder name %q", path, fm.Name, s.Name)
	}
	return requireDescription(path, fm.Description)
}
