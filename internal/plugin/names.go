package plugin

import (
	"fmt"
	"regexp"
)

// ToolWords is the neutral tool vocabulary an agent's tools list may use.
var ToolWords = []string{"read", "search", "edit", "shell", "web"}

// nameRule is the Agent Skills naming rule, which pluck applies to every
// name: lowercase letters, digits and single hyphens, at most 64 characters.
var nameRule = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// ValidName reports whether name follows pluck's naming rule.
func ValidName(name string) bool {
	return len(name) <= 64 && nameRule.MatchString(name)
}

// requireValidName fails if name breaks the naming rule; where says which
// file or item it belongs to, and fix how to correct it.
func requireValidName(where, name, fix string) error {
	if ValidName(name) {
		return nil
	}
	return fmt.Errorf("%s: invalid name %q: use lowercase letters, digits and single hyphens, at most 64 characters; %s", where, name, fix)
}

// requireSameName fails unless a declared name equals the name implied by
// where the item lives (its file or folder).
func requireSameName(path, declared, what, implied string) error {
	if declared == implied {
		return nil
	}
	return fmt.Errorf("%s: name %q must match the %s %q", path, declared, what, implied)
}
