package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/adamsaul314/pluck/internal/apply"
	"github.com/adamsaul314/pluck/internal/plan"
)

func newRemoveCmd() *cobra.Command {
	var dryRun, force bool
	cmd := &cobra.Command{
		Use:   "remove <package>",
		Short: "Remove an installed package's files and its lockfile entry",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return remove(cmd.OutOrStdout(), args[0], dryRun, force)
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print what would change without changing anything")
	cmd.Flags().BoolVar(&force, "force", false, "delete files even if you have edited them")
	return cmd
}

func remove(out io.Writer, name string, dryRun, force bool) error {
	lock, err := readLock()
	if err != nil {
		return err
	}
	pkg, ok := lock.Packages[name]
	if !ok {
		return userErrorf("%s is not installed; `pluck list` shows what is", name)
	}
	repoDir, err := os.Getwd()
	if err != nil {
		return err
	}
	pl, err := plan.Remove(lock, name, repoDir, force)
	if err != nil {
		return err
	}
	if dryRun {
		_, _ = fmt.Fprintf(out, "would remove %s %s:\n", name, pkg.Version)
		printPlan(out, pl)
		return nil
	}
	delete(lock.Packages, name)
	return apply.Apply(repoDir, pl, lock)
}
