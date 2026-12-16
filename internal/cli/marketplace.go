package cli

import (
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/adamsaul314/pluck/internal/lockfile"
)

func newMarketplaceCmd() *cobra.Command {
	cmd := commandGroup("marketplace", "Show or change where this repo's packages come from")
	cmd.AddCommand(newMarketplaceShowCmd(), newMarketplaceSetCmd())
	return cmd
}

func newMarketplaceShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Print the marketplace this repo installs from",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return marketplaceShow(cmd.OutOrStdout())
		},
	}
}

func newMarketplaceSetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "set <git-url|path>",
		Short: "Change the marketplace (only while no packages are installed)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return marketplaceSet(cmd.OutOrStdout(), args[0])
		},
	}
}

func marketplaceShow(out io.Writer) error {
	lock, err := readLock()
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintln(out, lock.Marketplace)
	return nil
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
		names := strings.Join(slices.Sorted(maps.Keys(lock.Packages)), ", ")
		return userErrorf("packages are installed from %s: %s; remove them with `pluck remove` before changing the marketplace, then install them again", lock.Marketplace, names)
	}
	if strings.TrimSpace(source) == "" {
		return userErrorf("give the git URL or local path of your marketplace repo")
	}
	repoDir, err := os.Getwd()
	if err != nil {
		return err
	}
	if !filepath.IsAbs(source) && !strings.Contains(source, "://") && !strings.Contains(source, "@") {
		if filepath.Clean(filepath.Join(repoDir, source)) == filepath.Clean(repoDir) {
			return userErrorf("the marketplace can't be this repo itself; give the path of your marketplace repo")
		}
	}
	if _, _, err := fetchMarketplace(source); err != nil {
		return err
	}
	lock.Marketplace = source
	if err := lockfile.Write(lockfile.FileName, lock); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "marketplace set to %s\n", source)
	return nil
}
