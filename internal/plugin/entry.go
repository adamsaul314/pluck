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
	front, body, err := splitFrontmatter(f.Data)
	if err != nil {
		return "", nil, fmt.Errorf("%s: %w", f.Path, err)
	}
	if err := decodeStrict(front, fm, dir, allowed); err != nil {
		return "", nil, fmt.Errorf("%s: %w", f.Path, err)
	}
	return stem, body, nil
}

// requireDescription fails if an entry has no description.
func requireDescription(path, description string) error {
	if strings.TrimSpace(description) == "" {
		return fmt.Errorf("%s: description is required", path)
	}
	return nil
}
