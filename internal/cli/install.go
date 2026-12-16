package cli

import (
	"errors"
	"fmt"
	"io"
	"os"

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
		Use:   "install <package>[@<version>]",
		Short: "Install a package from the marketplace for every declared harness",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return install(cmd.OutOrStdout(), args[0], dryRun)
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print what would change without changing anything")
	return cmd
}

func install(out io.Writer, arg string, dryRun bool) error {
	req, err := marketplace.ParseRequest(arg)
	if err != nil {
		return userErrorf("%v", err)
	}
	name := req.Package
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
	if installed, ok := lock.Packages[name]; ok {
		locked := marketplace.Release{Package: name, Version: installed.Version, SHA: installed.SHA}
		if err := mp.VerifyLocked(locked); errors.Is(err, marketplace.ErrTagMoved) {
			return userErrorf("%v", err)
		}
		return userErrorf("%s is already installed at %s; use `pluck update %s` to change version", name, installed.Version, name)
	}
	rel, err := mp.Resolve(req)
	if marketplace.IsUserError(err) {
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

	pl, err := plan.Install(lock, name, repoDir, harness.Claude(pkg), false)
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
