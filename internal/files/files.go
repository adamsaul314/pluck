// Package files defines the file value passed between pluck's modules: read
// from the marketplace, loaded into a package, rendered for a harness.
package files

// File is a file's path, contents and executable bit.
type File struct {
	// Path is slash-separated and relative to whatever the holder is
	// rooted at (a package folder, a skill folder, the consumer repo).
	Path       string
	Data       []byte
	Executable bool
}
