package plugin

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// skillFile is the file every Agent Skills folder must contain.
const skillFile = "SKILL.md"

type skillFrontmatter struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	// DisableModelInvocation is only checked, never used: the skill is
	// copied verbatim, so the value must already be a literal true or false
	// every harness reads the same way.
	DisableModelInvocation yaml.Node `yaml:"disable-model-invocation"`
}

// checkSkillFolder validates a skill folder against the Agent Skills spec,
// limited to the frontmatter fields every harness honours, by reading its
// SKILL.md. The skill itself is still copied verbatim.
func (s Skill) checkSkillFolder() error {
	dir := "skills/" + s.Name
	if err := requireValidName(dir, s.Name, "rename the folder"); err != nil {
		return err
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
	var fm skillFrontmatter
	if _, err := parseFrontmatter(path, data, &fm, "skills", "name, description, disable-model-invocation"); err != nil {
		return err
	}
	if err := requireSameName(path, fm.Name, "folder name", s.Name); err != nil {
		return err
	}
	if dmi := fm.DisableModelInvocation; dmi.Kind != 0 &&
		(dmi.Kind != yaml.ScalarNode || dmi.Tag != "!!bool" || (dmi.Value != "true" && dmi.Value != "false")) {
		return fmt.Errorf("%s: disable-model-invocation must be true or false, not %q", path, dmi.Value)
	}
	return requireDescription(path, fm.Description)
}
