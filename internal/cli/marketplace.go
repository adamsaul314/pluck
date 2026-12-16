package cli

import (
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/adamsaul314/pluck/internal/lockfile"
	"github.com/adamsaul314/pluck/internal/marketplace"
)

func newMarketplaceCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "marketplace",
		Short: "Show or change where this repo's packages come from",
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "show",
		Short: "Print the marketplace this repo installs from",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return marketplaceShow(cmd.OutOrStdout())
		},
	}, &cobra.Command{
		Use:   "set <git-url|path>",
		Short: "Change the marketplace (only while no packages are installed)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return marketplaceSet(cmd.OutOrStdout(), args[0])
		},
	})
	return cmd
}

// marketplaceSet records a new marketplace once it has been fetched
// successfully. Installed packages are locked to commits in the current
// marketplace, so it refuses while any are installed.
func marketplaceSet(out io.Writer, source string) error {
	lock, err := readLock()
	if err != nil {
		return err
	}
	if len(lock.Packages) > 0 {
		names := slices.Sorted(maps.Keys(lock.Packages))
		return userErrorf("packages are installed from %s: %s. They're locked to commits there, so remove them first "+
			"(`pluck remove <package>`), change the marketplace, then install them again", lock.Marketplace, strings.Join(names, ", "))
	}
	repoDir, err := os.Getwd()
	if err != nil {
		return err
	}
	if _, err := marketplace.Fetch(source, repoDir); err != nil {
		return err
	}
	lock.Marketplace = source
	if err := lockfile.Write(lockfile.FileName, lock); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "marketplace set to %s\n", source)
	return nil
}

func marketplaceShow(out io.Writer) error {
	lock, err := readLock()
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintln(out, lock.Marketplace)
	return nil
}
