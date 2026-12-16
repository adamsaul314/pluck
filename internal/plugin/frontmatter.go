package plugin

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"

	"gopkg.in/yaml.v3"
)

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// splitFrontmatter splits a Markdown file that starts with a "---" YAML
// frontmatter block into the YAML and the body after the closing "---".
// It accepts a byte-order mark, Windows line endings (normalised to "\n")
// and a closing "---" on the file's last line.
func splitFrontmatter(data []byte) (front, body []byte, err error) {
	data = bytes.TrimPrefix(data, utf8BOM)
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	rest, ok := bytes.CutPrefix(data, []byte("---\n"))
	if !ok {
		return nil, nil, errors.New("must start with a --- frontmatter block")
	}
	for offset := 0; ; {
		line, after, more := bytes.Cut(rest[offset:], []byte("\n"))
		if string(line) == "---" {
			return rest[:offset], after, nil
		}
		if !more {
			return nil, nil, errors.New("frontmatter block is not closed with ---")
		}
		offset += len(line) + 1
	}
}

var unknownField = regexp.MustCompile(`field (\S+) not found in type`)

// decodeStrict decodes YAML into v, rejecting fields v doesn't have. Errors
// name the offending field and the allowed ones rather than Go types.
func decodeStrict(data []byte, v any, what, allowed string) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	err := dec.Decode(v)
	if err == nil || errors.Is(err, io.EOF) {
		return nil
	}
	if m := unknownField.FindStringSubmatch(err.Error()); m != nil {
		return fmt.Errorf("unknown field %q: %s allow only %s", m[1], what, allowed)
	}
	return err
}
