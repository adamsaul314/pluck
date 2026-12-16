package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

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

func install(out io.Writer, request string, dryRun bool) error {
	name, version, pinned := strings.Cut(request, "@")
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
		if _, err := mp.Locked(name, installed.Version, installed.SHA); err != nil {
			return marketplaceError(err)
		}
		return userErrorf("%s is already installed at %s; use `pluck update %s` to change version", name, installed.Version, name)
	}
	var rel marketplace.Release
	if pinned {
		rel, err = mp.Version(name, version)
	} else {
		rel, err = mp.Latest(name)
	}
	if err != nil {
		return marketplaceError(err)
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

// marketplaceError turns the marketplace's "you asked for something that
// isn't there" errors into user errors (exit 2).
func marketplaceError(err error) error {
	for _, target := range []error{
		marketplace.ErrUnknownPackage,
		marketplace.ErrNoRelease,
		marketplace.ErrNoVersion,
		marketplace.ErrTagMoved,
	} {
		if errors.Is(err, target) {
			return userErrorf("%v", err)
		}
	}
	return err
}
