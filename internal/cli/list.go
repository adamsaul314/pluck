package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/adamsaul314/pluck/internal/lockfile"
)

func newListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List installed packages with their version and status",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return list(cmd.OutOrStdout())
		},
	}
}

func list(out io.Writer) error {
	lock, err := readLock()
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "PACKAGE\tVERSION\tSTATUS")
	names := make([]string, 0, len(lock.Packages))
	for name := range lock.Packages {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		pkg := lock.Packages[name]
		status, err := packageStatus(pkg)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\n", name, pkg.Version, status)
	}
	return tw.Flush()
}

// packageStatus compares a package's files on disk with their recorded
// hashes: "missing" if any file is gone, else "modified" if any differs,
// else "ok".
func packageStatus(pkg lockfile.Package) (string, error) {
	modified := false
	for path, digest := range pkg.Files {
		data, err := os.ReadFile(filepath.FromSlash(path))
		if errors.Is(err, fs.ErrNotExist) {
			return "missing", nil
		} else if err != nil {
			return "", err
		}
		if lockfile.Digest(data) != digest {
			modified = true
		}
	}
	if modified {
		return "modified", nil
	}
	return "ok", nil
}
