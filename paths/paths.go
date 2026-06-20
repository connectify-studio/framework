// Package paths resolves the on-disk layout for a connector under
// ~/.connectify/{name}/ and ensures the relevant directories exist.
package paths

import (
	"os"
	"path/filepath"
)

// Paths holds the resolved file/directory locations for a single connector.
type Paths struct {
	// Root is ~/.connectify/{name}.
	Root string
	// Credentials is the credentials.json file inside Root.
	Credentials string
	// State is the state.json file inside Root.
	State string
	// Logs is the logs/ directory inside Root.
	Logs string
}

// For resolves the paths for the connector named name (e.g. "namecheap").
//
// The base directory is $HOME/.connectify, overridable via $CONNECTIFY_HOME
// (primarily for tests and sandboxed runs).
func For(name string) (Paths, error) {
	base := os.Getenv("CONNECTIFY_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Paths{}, err
		}
		base = filepath.Join(home, ".connectify")
	}
	root := filepath.Join(base, name)
	return Paths{
		Root:        root,
		Credentials: filepath.Join(root, "credentials.json"),
		State:       filepath.Join(root, "state.json"),
		Logs:        filepath.Join(root, "logs"),
	}, nil
}

// EnsureDirs creates Root and Logs with 0700 permissions if they do not exist.
// Credentials and state files are sensitive, so the tree is owner-only.
func (p Paths) EnsureDirs() error {
	for _, dir := range []string{p.Root, p.Logs} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	return nil
}
