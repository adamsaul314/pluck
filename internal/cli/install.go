package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/spf13/cobra"

	"github.com/adamsaul314/pluck/internal/apply"
	"github.com/adamsaul314/pluck/internal/harness"
	"github.com/adamsaul314/pluck/internal/lockfile"
	"github.com/adamsaul314/pluck/internal/marketplace"
	"github.com/adamsaul314/pluck/internal/plan"
	"github.com/adamsaul314/pluck/internal/plugin"
)

func newInstallCmd() *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "install <package>",
		Short: "Install a package from the marketplace for every declared harness",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return install(cmd.OutOrStdout(), args[0], dryRun)
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print what would change without changing anything")
	return cmd
}

func install(out io.Writer, name string, dryRun bool) error {
	lock, err := readLock()
	if err != nil {
		return err
	}
	repoDir, err := os.Getwd()
	if err != nil {
		return err
	}
	mp, err := marketplace.Fetch(lock.Marketplace, repoDir)
	if err != nil {
		return err
	}
	rel, err := mp.Latest(name)
	if errors.Is(err, marketplace.ErrNoRelease) {
		return userErrorf("%v", err)
	} else if err != nil {
		return err
	}
	pkgFiles, err := mp.ReadPackage(rel)
	if err != nil {
		return err
	}
	pkg, err := plugin.Load(name, pkgFiles)
	if err != nil {
		return userErrorf("%s@%s is not a valid package: %v", name, rel.Version, err)
	}

	pl, err := plan.Install(lock, name, repoDir, harness.Claude(pkg))
	if err != nil {
		return err
	}
	if dryRun {
		_, _ = fmt.Fprintf(out, "would install %s %s:\n", name, rel.Version)
		printPlan(out, pl)
		return nil
	}
	hashes := map[string]string{}
	for _, f := range pl.Writes {
		hashes[f.Path] = lockfile.Digest(f.Data)
	}
	lock.Packages[name] = lockfile.Package{Version: rel.Version, SHA: rel.SHA, Files: hashes}
	return apply.Apply(repoDir, pl, lock)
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
