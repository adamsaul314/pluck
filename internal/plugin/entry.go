package plugin

import (
	"fmt"
	"strings"

	"github.com/adamsaul314/pluck/internal/files"
)

// parseEntry reads a Markdown entry that must sit directly in dir/ (agents
// or commands): it returns the file name without ".md" and the body after
// the frontmatter, and decodes the frontmatter strictly into fm, allowing
// only the listed fields. Errors are prefixed with the file's path.
func parseEntry(f files.File, dir string, fm any, allowed string) (stem string, body []byte, err error) {
	stem, ok := strings.CutSuffix(strings.TrimPrefix(f.Path, dir+"/"), ".md")
	if !ok || strings.Contains(stem, "/") {
		return "", nil, fmt.Errorf("%s: %s must be .md files directly inside %s/", f.Path, dir, dir)
	}
	body, err = parseFrontmatter(f.Path, f.Data, fm, dir, allowed)
	return stem, body, err
}

// parseFrontmatter splits a Markdown file's frontmatter from its body and
// decodes it strictly into fm, allowing only the listed fields of kind
// (agents, commands, skills). Errors are prefixed with path.
func parseFrontmatter(path string, data []byte, fm any, kind, allowed string) ([]byte, error) {
	front, body, err := splitFrontmatter(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := decodeStrict(front, fm, kind, allowed); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return body, nil
}

// requireDescription fails if an entry has no description.
func requireDescription(path, description string) error {
	if strings.TrimSpace(description) == "" {
		return fmt.Errorf("%s: description is required", path)
	}
	return nil
}
