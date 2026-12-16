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
		if err := verifyLocked(mp, name, installed); err != nil {
			return err
		}
		return userErrorf("%s is already installed at %s; use `pluck update %s` to change version", name, installed.Version, name)
	}
	rel, rendered, err := fetchRelease(mp, req, lock.Harnesses)
	if err != nil {
		return err
	}
	pl, err := plan.Sync(lock, name, repoDir, rendered.Files, rendered.Entries, plan.Options{})
	if err != nil {
		return err
	}
	if dryRun {
		_, _ = fmt.Fprintf(out, "would install %s %s:\n", name, rel.Version)
		printPlan(out, pl)
		return nil
	}
	lock.Packages[name] = pl.Entry(rel.Version, rel.SHA, rendered.Commands)
	return apply.Apply(repoDir, pl, lock)
}

// fetchRelease resolves a request in the marketplace, loads the package and
// renders it for the given harnesses.
func fetchRelease(mp *marketplace.Marketplace, req marketplace.Request, harnesses []string) (marketplace.Release, harness.Rendered, error) {
	rel, err := mp.Resolve(req)
	if marketplace.IsUserError(err) {
		return marketplace.Release{}, harness.Rendered{}, userErrorf("%v", err)
	} else if err != nil {
		return marketplace.Release{}, harness.Rendered{}, err
	}
	pkgFiles, err := mp.ReadPackage(rel)
	if err != nil {
		return marketplace.Release{}, harness.Rendered{}, err
	}
	pkg, err := plugin.Load(rel.Package, pkgFiles)
	if err != nil {
		return marketplace.Release{}, harness.Rendered{}, userErrorf("%s@%s is not a valid package: %v", rel.Package, rel.Version, err)
	}
	declared, err := harness.Parse(harnesses)
	if err != nil {
		return marketplace.Release{}, harness.Rendered{}, userErrorf("%s: %v", lockfile.FileName, err)
	}
	rendered, err := harness.RenderAll(declared, pkg)
	if err != nil {
		return marketplace.Release{}, harness.Rendered{}, err
	}
	return rel, rendered, nil
}

// requireLocked fails unless the release pluck.lock records for a package
// is still in the marketplace at the same commit: for commands that must
// render exactly that release.
func requireLocked(mp *marketplace.Marketplace, name string, installed lockfile.Package) error {
	locked := marketplace.Release{Package: name, Version: installed.Version, SHA: installed.SHA}
	if err := mp.VerifyLocked(locked); marketplace.IsUserError(err) {
		return userErrorf("can't render %s at its locked release: %v", name, err)
	} else if err != nil {
		return err
	}
	return nil
}

// verifyLocked fails if the release pluck.lock records for a package has had
// its tag moved to another commit. A tag that no longer exists is not an
// error here: the caller is either moving away from it or only reporting.
func verifyLocked(mp *marketplace.Marketplace, name string, installed lockfile.Package) error {
	locked := marketplace.Release{Package: name, Version: installed.Version, SHA: installed.SHA}
	if err := mp.VerifyLocked(locked); errors.Is(err, marketplace.ErrTagMoved) {
		return userErrorf("%v", err)
	}
	return nil
}
