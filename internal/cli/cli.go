// Package cli wires pluck's commands together.
package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"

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

// skippedError reports that some of a command's work was skipped because of
// the user's own edits, while the rest succeeded; it exits with code 3.
type skippedError struct{ msg string }

func (e *skippedError) Error() string { return e.msg }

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
	root.AddCommand(newInitCmd(), newInstallCmd(), newListCmd(), newRemoveCmd(), newUpdateCmd())

	err := root.Execute()
	if err == nil {
		return exitOK
	}
	_, _ = fmt.Fprintln(stderr, "pluck:", err)
	var ue *userError
	if errors.As(err, &ue) {
		return exitUser
	}
	var se *skippedError
	if errors.As(err, &se) {
		return exitConflict
	}
	var ce *plan.ConflictError
	if errors.As(err, &ce) {
		if ce.OnlyEdits() {
			return exitConflict
		}
		return exitUser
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

// printPlan lists a plan's changes, one per line, in path order.
func printPlan(out io.Writer, pl plan.Plan) {
	paths := make([]string, len(pl.Writes))
	for i, f := range pl.Writes {
		paths[i] = f.Path
	}
	slices.Sort(paths)
	for _, p := range paths {
		_, _ = fmt.Fprintf(out, "  write %s\n", p)
	}
	for _, p := range pl.Deletes {
		_, _ = fmt.Fprintf(out, "  delete %s\n", p)
	}
}
