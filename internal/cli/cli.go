// Package cli wires pluck's commands together.
package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"

	"github.com/spf13/cobra"

	"github.com/adamsaul314/pluck/internal/lockfile"
	"github.com/adamsaul314/pluck/internal/marketplace"
	"github.com/adamsaul314/pluck/internal/mcpconfig"
	"github.com/adamsaul314/pluck/internal/plan"
)

// Exit codes, as documented in the spec.
const (
	exitOK         = 0
	exitUnexpected = 1
	exitUser       = 2
	exitConflict   = 3
)

// exitError is an error that knows the exit code it should produce.
type exitError struct {
	msg  string
	code int
}

func (e *exitError) Error() string { return e.msg }

// ExitCode is the process exit code for this error.
func (e *exitError) ExitCode() int { return e.code }

// userErrorf reports a mistake the user can fix (bad arguments, bad state):
// exit code 2.
func userErrorf(format string, a ...any) error {
	return &exitError{msg: fmt.Sprintf(format, a...), code: exitUser}
}

// conflictExitCode is 3 when the only conflicts are the user's own edits
// (--force overrides them) and 2 otherwise.
func conflictExitCode(ce *plan.ConflictError) int {
	if ce.OnlyEdits() {
		return exitConflict
	}
	return exitUser
}

// Version is pluck's version, set at release time with
// -ldflags "-X github.com/adamsaul314/pluck/internal/cli.Version=1.2.3".
var Version = "dev"

// Run executes pluck with the given arguments and returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	root := &cobra.Command{
		Use:           "pluck",
		Short:         "Install versioned agents, skills, commands and MCP servers into a repo",
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       Version,
	}
	root.SetVersionTemplate("pluck {{.Version}}\n")
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.AddCommand(newInitCmd(), newInstallCmd(), newListCmd(), newRemoveCmd(), newUpdateCmd(), newHarnessCmd(), newMarketplaceCmd())

	err := root.Execute()
	if err == nil {
		return exitOK
	}
	_, _ = fmt.Fprintln(stderr, "pluck:", err)
	var ee *exitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	var ce *plan.ConflictError
	if errors.As(err, &ce) {
		return conflictExitCode(ce)
	}
	if errors.Is(err, mcpconfig.ErrInvalid) {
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
	for _, e := range pl.Entries {
		verb := "set"
		if e.Value == nil {
			verb = "remove"
		}
		_, _ = fmt.Fprintf(out, "  %s server %s in %s\n", verb, e.Name, e.File)
	}
}

// fetchMarketplace brings the marketplace at source up to date in the
// per-machine cache, resolving a relative path against the repo root (the
// current directory).
func fetchMarketplace(source string) (*marketplace.Marketplace, string, error) {
	repoDir, err := os.Getwd()
	if err != nil {
		return nil, "", err
	}
	mp, err := marketplace.Fetch(source, repoDir)
	return mp, repoDir, err
}

// commandGroup is a command that only holds subcommands: run bare it shows
// help, and an unknown subcommand is a user error rather than silent help.
func commandGroup(use, short string) *cobra.Command {
	return &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return userErrorf("unknown command %q for %q; see `%s --help`", args[0], cmd.CommandPath(), cmd.CommandPath())
			}
			return cmd.Help()
		},
	}
}
