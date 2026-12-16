package plugin

import (
	"bytes"
	"fmt"
	"regexp"

	"github.com/adamsaul314/pluck/internal/files"
)

// Command is a slash command: a prompt the user runs as /<name>, which may
// use $ARGUMENTS for whatever they type after it.
type Command struct {
	// Name comes from the file name.
	Name        string
	Description string
	// Prompt is the file body after the frontmatter, kept verbatim.
	Prompt []byte
}

type commandFrontmatter struct {
	Description string `yaml:"description"`
}

func loadCommand(f files.File) (Command, error) {
	var fm commandFrontmatter
	name, body, err := parseEntry(f, "commands", &fm, "description")
	if err != nil {
		return Command{}, err
	}
	if !ValidName(name) {
		return Command{}, fmt.Errorf("%s: invalid name %q: rename the file using lowercase letters, digits and single hyphens", f.Path, name)
	}
	if err := requireDescription(f.Path, fm.Description); err != nil {
		return Command{}, err
	}
	if err := checkPortablePrompt(body); err != nil {
		return Command{}, fmt.Errorf("%s: %w", f.Path, err)
	}
	return Command{Name: name, Description: fm.Description, Prompt: body}, nil
}

// Prompt features that don't work the same in every harness.
var (
	positionalArg = regexp.MustCompile(`\$ARGUMENTS\[\d+\]|\$\d+`)
	// !`cmd` at the start of a line or after whitespace, or a ```! block.
	shellCommand = regexp.MustCompile("(?m)(?:^|\\s)!`[^`]*`|^```!")
	// @path at the start of a line or after whitespace; it must look like a
	// path (contain . or /), so @mentions like @alice are fine.
	fileReference = regexp.MustCompile(`(?m)(?:^|\s)(@[\w-]*[./][\w./-]*)`)
)

// checkPortablePrompt rejects command prompt features outside the subset
// every harness supports: only $ARGUMENTS is allowed.
func checkPortablePrompt(body []byte) error {
	if m := positionalArg.Find(body); m != nil {
		return fmt.Errorf("%q isn't portable: positional arguments mean different things in Claude Code and OpenCode; use $ARGUMENTS for everything the user types", m)
	}
	if m := shellCommand.Find(body); m != nil {
		m = bytes.TrimSpace(m)
		return fmt.Errorf("%q runs shell commands when the command expands, which not every harness supports; ask the agent to run it instead", m)
	}
	if m := fileReference.FindSubmatch(body); m != nil {
		return fmt.Errorf("%q: file references aren't expanded in every harness; name the file in plain text and let the agent read it", m[1])
	}
	return nil
}
