package cli

import (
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
)

func newHarnessCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "harness",
		Short: "Change which harnesses this repo targets",
	}
	cmd.AddCommand(newHarnessAddCmd(), newHarnessRemoveCmd())
	return cmd
}

func newHarnessRemoveCmd() *cobra.Command {
	var dryRun, force bool
	cmd := &cobra.Command{
		Use:   "remove <harness>",
		Short: "Stop targeting a harness, deleting what only it used",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return harnessRemove(cmd.OutOrStdout(), args[0], dryRun, force)
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print what would change without changing anything")
	cmd.Flags().BoolVar(&force, "force", false, "delete files and entries even if you have edited them")
	return cmd
}

// harnessRemove drops h from the declared harnesses and deletes the files
// and config entries no remaining harness uses. It works offline: what each
// harness uses is known from paths, not by re-rendering.
func harnessRemove(out io.Writer, h string, dryRun, force bool) error {
	lock, err := readLock()
	if err != nil {
		return err
	}
	if !slices.Contains(lock.Harnesses, h) {
		return userErrorf("harness %s is not declared; declared harnesses: %s", h, strings.Join(lock.Harnesses, ", "))
	}
	if len(lock.Harnesses) == 1 {
		return userErrorf("%s is the only harness left; a repo needs at least one", h)
	}
	remaining, err := harness.Parse(slices.DeleteFunc(slices.Clone(lock.Harnesses), func(x string) bool { return x == h }))
	if err != nil {
		return userErrorf("%s: %v", lockfile.FileName, err)
	}
	keepPath := func(path string) bool {
		return slices.ContainsFunc(remaining, func(r harness.Name) bool { return harness.Claims(r, path) })
	}
	keepConfig := func(file string) bool {
		return slices.ContainsFunc(remaining, func(r harness.Name) bool { return harness.ClaimsConfig(r, file) })
	}
	repoDir, err := os.Getwd()
	if err != nil {
		return err
	}
	next := lock
	next.Packages = maps.Clone(lock.Packages)
	next.Harnesses = make([]string, len(remaining))
	for i, r := range remaining {
		next.Harnesses[i] = string(r)
	}
	var combined plan.Plan
	for _, name := range slices.Sorted(maps.Keys(lock.Packages)) {
		pl, err := plan.Prune(lock, name, repoDir, keepPath, keepConfig, force)
		if err != nil {
			return err
		}
		next.Packages[name] = pl.Without(lock.Packages[name])
		combined.Merge(pl)
	}
	if dryRun {
		_, _ = fmt.Fprintf(out, "would remove harness %s:\n", h)
		printPlan(out, combined)
		return nil
	}
	if err := apply.Apply(repoDir, combined, next); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "removed harness %s\n", h)
	return nil
}

func newHarnessAddCmd() *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "add <harness>",
		Short: "Target another harness, rendering every installed package for it",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return harnessAdd(cmd.OutOrStdout(), args[0], dryRun)
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print what would change without changing anything")
	return cmd
}

// harnessAdd renders every installed package, at its locked release, for
// the declared harnesses plus h, and records h. Nothing is written unless
// every package can be rendered and planned.
func harnessAdd(out io.Writer, h string, dryRun bool) error {
	lock, err := readLock()
	if err != nil {
		return err
	}
	if _, err := harness.Parse([]string{h}); err != nil {
		return userErrorf("%v", err)
	}
	if slices.Contains(lock.Harnesses, h) {
		return userErrorf("harness %s is already declared", h)
	}
	repoDir, err := os.Getwd()
	if err != nil {
		return err
	}
	mp, err := marketplace.Fetch(lock.Marketplace, repoDir)
	if err != nil {
		return err
	}
	harnesses := append(slices.Clone(lock.Harnesses), h)
	slices.Sort(harnesses)

	next := lock
	next.Packages = maps.Clone(lock.Packages)
	next.Harnesses = harnesses
	var combined plan.Plan
	for _, name := range slices.Sorted(maps.Keys(lock.Packages)) {
		installed := lock.Packages[name]
		locked := marketplace.Release{Package: name, Version: installed.Version, SHA: installed.SHA}
		if err := mp.VerifyLocked(locked); marketplace.IsUserError(err) {
			return userErrorf("can't render %s at its locked release: %v", name, err)
		} else if err != nil {
			return err
		}
		req := marketplace.Request{Package: name, Version: installed.Version}
		rel, rendered, err := fetchRelease(mp, req, harnesses)
		if err != nil {
			return err
		}
		pl, err := plan.Sync(next, name, repoDir, rendered.Files, rendered.Entries, plan.Options{})
		if err != nil {
			return err
		}
		next.Packages[name] = pl.Entry(rel.Version, rel.SHA)
		combined.Merge(pl)
	}
	if dryRun {
		_, _ = fmt.Fprintf(out, "would add harness %s:\n", h)
		printPlan(out, combined)
		return nil
	}
	if err := apply.Apply(repoDir, combined, next); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "added harness %s\n", h)
	return nil
}
