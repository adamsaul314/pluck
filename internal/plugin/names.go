package plugin

import "regexp"

// ToolWords is the neutral tool vocabulary an agent's tools list may use.
var ToolWords = []string{"read", "search", "edit", "shell", "web"}

// nameRule is the Agent Skills naming rule, which pluck applies to every
// name: lowercase letters, digits and single hyphens, at most 64 characters.
var nameRule = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// ValidName reports whether name follows pluck's naming rule.
func ValidName(name string) bool {
	return len(name) <= 64 && nameRule.MatchString(name)
}
