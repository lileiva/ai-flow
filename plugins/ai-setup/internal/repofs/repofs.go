// Package repofs gives checks read access to the audited repository.
package repofs

import (
	"io/fs"
	"os"
)

// Open returns the repository rooted at root as a file system.
func Open(root string) fs.FS {
	return os.DirFS(root)
}
