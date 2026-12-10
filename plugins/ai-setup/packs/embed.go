// Package packs embeds the official pack and check manifests, so their
// version is the binary's version by construction. Fixtures and recipe
// templates stay on disk.
package packs

import "embed"

// Official holds <pack>/pack.json and <pack>/checks/<check>/check.json.
//
//go:embed */pack.json */checks/*/check.json
var Official embed.FS
