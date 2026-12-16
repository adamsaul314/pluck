// Package cli wires pluck's commands together.
package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"

	"github.com/spf13/cobra"

	"github.com/adamsaul314/pluck/internal/lockfile"
	"github.com/adamsaul314/pluck/internal/plan"
)

// Exit codes, as documented in the spec.
const (
	exitOK         = 0
	exitUnexpected = 1
	exitUser       = 2
	exitConflict   = 3
)

// userError is a mistake the user can fix (bad arguments, bad state); it
// exits with code 2.
type userError struct{ msg string }

func (e *userError) Error() string { return e.msg }

func userErrorf(format string, a ...any) error {
	return &userError{msg: fmt.Sprintf(format, a...)}
}

// Run executes pluck with the given arguments and returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	root := &cobra.Command{
		Use:           "pluck",
		Short:         "Install versioned agents, skills, commands and MCP servers into a repo",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.AddCommand(newInitCmd(), newInstallCmd(), newListCmd(), newRemoveCmd())

	err := root.Execute()
	if err == nil {
		return exitOK
	}
	_, _ = fmt.Fprintln(stderr, "pluck:", err)
	var ue *userError
	if errors.As(err, &ue) {
		return exitUser
	}
	var ce *plan.ConflictError
	if errors.As(err, &ce) {
		for _, c := range ce.Conflicts {
			if !c.Edited {
				return exitUser
			}
		}
		return exitConflict
	}
	return exitUnexpected
}

// readLock loads pluck.lock from the current directory.
func readLock() (lockfile.Lock, error) {
	lock, err := lockfile.Read(lockfile.FileName)
	if errors.Is(err, fs.ErrNotExist) {
		return lockfile.Lock{}, userErrorf("no %s here: run `pluck init` first", lockfile.FileName)
	}
	return lock, err
}
