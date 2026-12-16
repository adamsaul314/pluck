package cli

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/adamsaul314/pluck/internal/apply"
	"github.com/adamsaul314/pluck/internal/harness"
	"github.com/adamsaul314/pluck/internal/lockfile"
	"github.com/adamsaul314/pluck/internal/marketplace"
	"github.com/adamsaul314/pluck/internal/plan"
	"github.com/adamsaul314/pluck/internal/plugin"
)

func newUpdateCmd() *cobra.Command {
	var dryRun, force bool
	cmd := &cobra.Command{
		Use:   "update [<package>[@<version>]]",
		Short: "Move installed packages to their latest version, or one package to a given version",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return update(cmd.OutOrStdout(), args, dryRun, force)
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print what would change without changing anything")
	cmd.Flags().BoolVar(&force, "force", false, "overwrite files you have edited")
	return cmd
}

func update(out io.Writer, args []string, dryRun, force bool) error {
	lock, err := readLock()
	if err != nil {
		return err
	}
	var requests []marketplace.Request
	if len(args) == 0 {
		for _, name := range slices.Sorted(maps.Keys(lock.Packages)) {
			requests = append(requests, marketplace.Request{Package: name})
		}
	} else {
		req, err := marketplace.ParseRequest(args[0])
		if err != nil {
			return userErrorf("%v", err)
		}
		requests = append(requests, req)
	}
	repoDir, err := os.Getwd()
	if err != nil {
		return err
	}
	mp, err := marketplace.Fetch(lock.Marketplace, repoDir)
	if err != nil {
		return err
	}

	next := lock
	next.Packages = maps.Clone(lock.Packages)
	var combined plan.Plan
	var report, skipped []string
	for _, req := range requests {
		name := req.Package
		installed, ok := lock.Packages[name]
		if !ok {
			return userErrorf("%s is not installed; use `pluck install %s`", name, name)
		}
		locked := marketplace.Release{Package: name, Version: installed.Version, SHA: installed.SHA}
		if err := mp.VerifyLocked(locked); errors.Is(err, marketplace.ErrTagMoved) {
			return userErrorf("%v", err)
		}
		rel, err := mp.Resolve(req)
		if marketplace.IsUserError(err) {
			return userErrorf("%v", err)
		} else if err != nil {
			return err
		}
		if rel.Version == installed.Version && rel.SHA == installed.SHA {
			report = append(report, fmt.Sprintf("%s %s (up to date)", name, installed.Version))
			continue
		}
		pkgFiles, err := mp.ReadPackage(rel)
		if err != nil {
			return err
		}
		pkg, err := plugin.Load(name, pkgFiles)
		if err != nil {
			return userErrorf("%s@%s is not a valid package: %v", name, rel.Version, err)
		}
		pl, err := plan.Install(lock, name, repoDir, harness.Claude(pkg), force)
		var conflict *plan.ConflictError
		if errors.As(err, &conflict) && conflict.OnlyEdits() {
			skipped = append(skipped, fmt.Sprintf("%s skipped, %v", name, err))
			continue
		} else if err != nil {
			return err
		}
		if dryRun {
			_, _ = fmt.Fprintf(out, "would update %s %s → %s:\n", name, installed.Version, rel.Version)
			printPlan(out, pl)
			continue
		}
		hashes := map[string]string{}
		for _, f := range pl.Writes {
			hashes[f.Path] = lockfile.Digest(f.Data)
		}
		next.Packages[name] = lockfile.Package{Version: rel.Version, SHA: rel.SHA, Files: hashes}
		combined.Writes = append(combined.Writes, pl.Writes...)
		combined.Deletes = append(combined.Deletes, pl.Deletes...)
		report = append(report, fmt.Sprintf("%s %s → %s", name, installed.Version, rel.Version))
	}
	if dryRun {
		for _, line := range report {
			_, _ = fmt.Fprintln(out, line)
		}
		return nil
	}
	if err := apply.Apply(repoDir, combined, next); err != nil {
		return err
	}
	for _, line := range report {
		_, _ = fmt.Fprintln(out, line)
	}
	if len(skipped) > 0 {
		return &skippedError{msg: strings.Join(skipped, "\n")}
	}
	return nil
}
