// Package packs loads pack and check manifests and decides which packs apply
// to a repository.
package packs

import (
	"io/fs"
	"path"

	official "github.com/lileiva/ai-flow/plugins/ai-setup/packs"
)

// Pack is a validated pack manifest with its checks.
type Pack struct {
	Name string
}

// LoadEmbedded returns the official packs compiled into the binary.
func LoadEmbedded() ([]Pack, error) {
	// fs.Glob fails only on a malformed pattern, and this one is constant.
	manifests, _ := fs.Glob(official.Official, "*/pack.json")
	packs := make([]Pack, 0, len(manifests))
	for _, m := range manifests {
		packs = append(packs, Pack{Name: path.Dir(m)})
	}
	return packs, nil
}
