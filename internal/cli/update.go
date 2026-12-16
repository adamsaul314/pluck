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
	"github.com/adamsaul314/pluck/internal/lockfile"
	"github.com/adamsaul314/pluck/internal/marketplace"
	"github.com/adamsaul314/pluck/internal/plan"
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

// skip records a package update left out because of conflicts.
type skip struct {
	name     string
	conflict *plan.ConflictError
}

func update(out io.Writer, args []string, dryRun, force bool) error {
	lock, err := readLock()
	if err != nil {
		return err
	}
	requests, err := updateRequests(lock, args)
	if err != nil {
		return err
	}
	if len(requests) == 0 {
		_, _ = fmt.Fprintln(out, "no packages installed")
		return nil
	}
	repoDir, err := os.Getwd()
	if err != nil {
		return err
	}
	mp, err := marketplace.Fetch(lock.Marketplace, repoDir)
	if err != nil {
		return err
	}

	// Each package is planned against the lock as it will be after the
	// packages before it, so two packages can never claim the same file.
	next := lock
	next.Packages = maps.Clone(lock.Packages)
	var combined plan.Plan
	var report []string
	var skips []skip
	for _, req := range requests {
		name := req.Package
		installed := lock.Packages[name]
		if err := verifyLocked(mp, name, installed); err != nil {
			return err
		}
		rel, rendered, err := fetchRelease(mp, req, lock.Harnesses)
		if err != nil {
			return err
		}
		if rel.Version == installed.Version && rel.SHA == installed.SHA {
			report = append(report, fmt.Sprintf("%s %s (up to date)", name, installed.Version))
			continue
		}
		pl, err := plan.Sync(next, name, repoDir, rendered, plan.Options{Force: force})
		var conflict *plan.ConflictError
		if errors.As(err, &conflict) {
			skips = append(skips, skip{name: name, conflict: conflict})
			continue
		} else if err != nil {
			return err
		}
		change := fmt.Sprintf("%s %s → %s", name, installed.Version, rel.Version)
		if dryRun {
			_, _ = fmt.Fprintf(out, "would update %s:\n", change)
			printPlan(out, pl)
			continue
		}
		next.Packages[name] = pl.Entry(rel.Version, rel.SHA)
		combined.Writes = append(combined.Writes, pl.Writes...)
		combined.Deletes = append(combined.Deletes, pl.Deletes...)
		combined.Entries = append(combined.Entries, pl.Entries...)
		report = append(report, change)
	}
	if !dryRun {
		if err := apply.Apply(repoDir, combined, next); err != nil {
			return err
		}
	}
	for _, line := range report {
		_, _ = fmt.Fprintln(out, line)
	}
	return skipsError(skips)
}

// updateRequests turns update's arguments into one request per package:
// every installed package (in name order) when there is no argument.
func updateRequests(lock lockfile.Lock, args []string) ([]marketplace.Request, error) {
	if len(args) == 0 {
		var requests []marketplace.Request
		for _, name := range slices.Sorted(maps.Keys(lock.Packages)) {
			requests = append(requests, marketplace.Request{Package: name})
		}
		return requests, nil
	}
	req, err := marketplace.ParseRequest(args[0])
	if err != nil {
		return nil, userErrorf("%v", err)
	}
	if _, ok := lock.Packages[req.Package]; !ok {
		return nil, userErrorf("%s is not installed; use `pluck install %s`", req.Package, req.Package)
	}
	return []marketplace.Request{req}, nil
}

// skipsError describes the skipped packages. Its exit code is 3 if every
// skip was caused only by the user's edits, else 2.
func skipsError(skips []skip) error {
	if len(skips) == 0 {
		return nil
	}
	code := exitConflict
	var b strings.Builder
	for i, s := range skips {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "%s skipped, nothing changed for it:", s.name)
		for _, c := range s.conflict.Conflicts {
			fmt.Fprintf(&b, "\n  %s: %s", c.Path, c.Reason)
		}
		if conflictExitCode(s.conflict) != exitConflict {
			code = exitUser
		}
	}
	return &exitError{msg: b.String(), code: code}
}
