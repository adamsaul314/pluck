package cli

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/adamsaul314/pluck/internal/harness"
	"github.com/adamsaul314/pluck/internal/lockfile"
)

func newInitCmd() *cobra.Command {
	var harnesses []string
	var marketplace string
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Declare this repo's harnesses and marketplace",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			if len(harnesses) == 0 {
				return userErrorf("--harness is required: list the harnesses this repo uses, e.g. --harness claude")
			}
			for _, h := range harnesses {
				if !slices.Contains(harness.Names, harness.Name(h)) {
					return userErrorf("unknown harness %q: supported harnesses are %s", h, harnessList())
				}
			}
			if marketplace == "" {
				return userErrorf("--marketplace is required: give the git URL or local path of your marketplace repo")
			}
			if _, err := os.Stat(lockfile.FileName); err == nil {
				return userErrorf("%s already exists; this repo is already initialised", lockfile.FileName)
			} else if !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			slices.Sort(harnesses)
			harnesses = slices.Compact(harnesses)
			return lockfile.Write(lockfile.FileName, lockfile.New(marketplace, harnesses))
		},
	}
	cmd.Flags().StringSliceVar(&harnesses, "harness", nil, "comma-separated harnesses this repo targets ("+harnessList()+")")
	cmd.Flags().StringVar(&marketplace, "marketplace", "", "git URL or local path of the marketplace repo")
	return cmd
}

// harnessList is the supported harness names, comma-separated.
func harnessList() string {
	names := make([]string, len(harness.Names))
	for i, h := range harness.Names {
		names[i] = string(h)
	}
	return strings.Join(names, ", ")
}
